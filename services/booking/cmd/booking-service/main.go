package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	_ "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/docs/booking"
	cdcadapter "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/adapters/cdc"
	httpclientadapter "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/adapters/httpclient"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/adapters/rabbitmq"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/maintenance"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/migrate"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/outbox"
	transport "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/transport/http"
	gatewayauth "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/auth"
	sharedcdc "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/cdc"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/clock"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/config"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/db"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/health"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/swagger"
	"github.com/go-chi/chi/v5"
	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/log/global"
	"go.opentelemetry.io/otel/propagation"
)

// @title Booking Service API
// @version 1.0
// @description Booking workflow service.
// @BasePath /
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if os.Getenv("RUN_MIGRATIONS_ONLY") == "true" {
		logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
		databaseURL := os.Getenv("DATABASE_URL")
		if databaseURL == "" {
			logger.Error("DATABASE_URL is required")
			os.Exit(1)
		}
		if err := migrate.Run(databaseURL); err != nil {
			logger.Error("migration failed", "error", err)
			os.Exit(1)
		}
		logger.Info("migrations applied")
		return
	}

	cfg, err := config.LoadBooking()
	if err != nil {
		slog.Error("config error", "error", err)
		os.Exit(1)
	}

	lp, err := NewLoggerProvider(ctx, cfg.OtelEndpoint)
	if err != nil {
		slog.Error("otel logger provider", "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := lp.Shutdown(ctx); err != nil {
			slog.Error("logger provider shutdown", "error", err)
		}
	}()

	global.SetLoggerProvider(lp)
	handler := otelslog.NewHandler("booking-service")
	slog.SetDefault(slog.New(handler))

	mp, err := NewMeterProvider(ctx, cfg.OtelEndpoint)
	if err != nil {
		slog.Error("meter provider", "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := mp.Shutdown(ctx); err != nil {
			slog.Error("meter provider shutdown", "error", err)
		}
	}()
	otel.SetMeterProvider(mp)

	if err := runtime.Start(runtime.WithMinimumReadMemStatsInterval(15 * time.Second)); err != nil {
		slog.Error("runtime instrumentation", "error", err)
		os.Exit(1)
	}

	tp, err := NewTracerProvider(ctx, cfg.OtelEndpoint)
	if err != nil {
		slog.Error("tracer provider", "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := tp.Shutdown(ctx); err != nil {
			slog.Error("tracer provider shutdown", "error", err)
		}
	}()
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	pool, err := db.Connect(connectCtx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("database connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	router := chi.NewRouter()
	router.Use(bookingHTTPMiddleware())
	router.Use(transport.RouteAttrMiddleware)
	router.Use(maintenance.Middleware)
	swagger.Register(router)

	metrics, err := app.NewMetrics()
	if err != nil {
		slog.Error("init metrics", "error", err)
		os.Exit(1)
	}

	repo := postgres.NewRepository(pool)

	if err := app.RegisterOutboxPendingGauge(otel.Meter(app.MeterName), repo.CountPending); err != nil {
		slog.Error("register outbox pending gauge", "error", err)
		os.Exit(1)
	}
	if err := app.RegisterOutboxDeadGauge(otel.Meter(app.MeterName), repo.CountDead); err != nil {
		slog.Error("register outbox dead gauge", "error", err)
		os.Exit(1)
	}
	if err := app.RegisterSagaActiveGauge(otel.Meter(app.MeterName), repo.CountActiveSagas); err != nil {
		slog.Error("register saga active gauge", "error", err)
		os.Exit(1)
	}

	rabbitPort, err := strconv.Atoi(cfg.RabbitMQPort)
	if err != nil {
		slog.Error("invalid RABBITMQ_PORT", "value", cfg.RabbitMQPort, "error", err)
		os.Exit(1)
	}
	rabbitURI := amqp.URI{
		Scheme:   "amqp",
		Host:     cfg.RabbitMQHost,
		Port:     rabbitPort,
		Username: cfg.RabbitMQUser,
		Password: cfg.RabbitMQPassword,
		Vhost:    cfg.RabbitMQVhost,
	}
	rabbitConn, err := rabbitmq.Dial(rabbitURI.String(), slog.Default())
	if err != nil {
		slog.Error("rabbitmq connect", "error", err)
		os.Exit(1)
	}
	defer func() { _ = rabbitConn.Close() }()

	outboxPublisher := rabbitmq.NewPublisher(rabbitConn)
	outboxDone := outbox.StartPublisher(ctx, repo, outboxPublisher, metrics, 5*time.Second, 10)

	guestScoreClient := httpclientadapter.NewGuestScoreClient(cfg.GuestScoreServiceURL, 1500*time.Millisecond)
	service := app.NewService(repo, repo, postgres.NewReplicaRoomReader(pool), guestScoreClient, clock.System(), metrics)
	bearer, err := gatewayauth.NewBearerAuthenticator(ctx, gatewayauth.Config{
		IssuerURL:                     cfg.OIDCIssuerURL,
		Audience:                      cfg.OIDCAudience,
		BackchannelInsecureSkipVerify: cfg.OIDCBackchannelInsecureSkipVerify,
	}, slog.Default())
	if err != nil {
		slog.Error("init bearer auth", "error", err)
		os.Exit(1)
	}

	replyConsumer := rabbitmq.NewConsumer(rabbitConn, service, contract.MaxRetries, slog.Default())
	consumerDone := make(chan struct{})
	go func() {
		defer close(consumerDone)
		// Restart the consumer if its channel drops (e.g. broker reconnect): the
		// reconnecting Connection re-dials on the next Channel() call.
		const maxBackoff = 30 * time.Second
		backoff := time.Second
		for {
			err := replyConsumer.Start(ctx)
			if ctx.Err() != nil {
				return
			}
			slog.Error("booking reply consumer stopped; restarting", "error", err, "backoff", backoff)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff *= 2; backoff > maxBackoff {
				backoff = maxBackoff
			}
		}
	}()

	var projectorDone []<-chan struct{}
	if len(cfg.KafkaBrokers) > 0 {
		roomConsumer, err := sharedcdc.NewConsumer(sharedcdc.Config{
			Brokers:  cfg.KafkaBrokers,
			Topic:    cfg.KafkaRoomTopic,
			GroupID:  cfg.KafkaRoomGroup,
			ClientID: cfg.KafkaClientID,
		}, cdcadapter.NewRoomProjector(repo, slog.Default()), slog.Default())
		if err != nil {
			slog.Error("init room replica consumer", "error", err)
			os.Exit(1)
		}
		guestConsumer, err := sharedcdc.NewConsumer(sharedcdc.Config{
			Brokers:  cfg.KafkaBrokers,
			Topic:    cfg.KafkaGuestTopic,
			GroupID:  cfg.KafkaGuestGroup,
			ClientID: cfg.KafkaClientID,
		}, cdcadapter.NewGuestProjector(repo, slog.Default()), slog.Default())
		if err != nil {
			slog.Error("init guest replica consumer", "error", err)
			os.Exit(1)
		}
		projectorDone = append(projectorDone,
			startCDCConsumer(ctx, "room", roomConsumer),
			startCDCConsumer(ctx, "guest", guestConsumer),
		)
	} else {
		slog.Info("cdc replica projectors disabled", "reason", "KAFKA_BROKERS not set")
	}

	transport.RegisterAuthenticatedRoutes(router, transport.NewHandler(service), bearer.Middleware)

	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	managementSrv := &http.Server{
		Addr:              cfg.ManagementAddr(),
		Handler:           newPostgresManagementHandler(pool),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		slog.Info("booking-service listening", "addr", cfg.Addr())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()
	go func() {
		slog.Info("booking-service management listening", "addr", cfg.ManagementAddr())
		if err := managementSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("management server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	slog.Info("booking-service shutting down")
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown error", "error", err)
	}
	if err := managementSrv.Shutdown(shutdownCtx); err != nil {
		slog.Error("management shutdown error", "error", err)
	}
	<-outboxDone
	<-consumerDone
	for _, done := range projectorDone {
		<-done
	}
}

type postgresPinger interface {
	Ping(context.Context) error
}

func newPostgresManagementHandler(pinger postgresPinger) http.Handler {
	return health.NewHandler(health.CheckFunc(pinger.Ping))
}

func startCDCConsumer(ctx context.Context, replica string, consumer *sharedcdc.Consumer) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		const maxBackoff = 30 * time.Second
		backoff := time.Second
		for {
			err := consumer.Run(ctx)
			if ctx.Err() != nil {
				return
			}
			slog.Error(replica+" replica consumer stopped; restarting", "error", err, "backoff", backoff)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff *= 2; backoff > maxBackoff {
				backoff = maxBackoff
			}
		}
	}()
	return done
}

func isTraceable(r *http.Request) bool {
	return !strings.HasPrefix(r.URL.Path, "/swagger")
}

func bookingHTTPMiddleware(opts ...otelhttp.Option) func(http.Handler) http.Handler {
	options := append([]otelhttp.Option{
		otelhttp.WithFilter(isTraceable),
		otelhttp.WithSpanNameFormatter(httpServerSpanName),
	}, opts...)
	return otelhttp.NewMiddleware("booking-service", options...)
}

func httpServerSpanName(operation string, r *http.Request) string {
	if r.Pattern == "" || r.Pattern == "/*" {
		return operation
	}
	return r.Method + " " + r.Pattern
}
