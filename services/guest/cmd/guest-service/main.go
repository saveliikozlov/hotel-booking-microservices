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

	_ "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/docs/guest"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/adapters/rabbitmq"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/app/metrics"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/maintenance"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/migrate"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/observability"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/observability/correlation"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/outbox"
	transport "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/transport/http"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/config"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/health"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/swagger"

	"github.com/go-chi/chi/v5"
	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// @title Guest Service API
// @version 1.0
// @description Guest profile service.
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

	shutdownOtel, err := observability.Setup(ctx, "guest-service")
	if err != nil {
		slog.New(slog.NewJSONHandler(os.Stdout, nil)).Error("observability setup failed", "error", err)
		os.Exit(1)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdownOtel(shutdownCtx)
	}()

	cfg, err := config.LoadGuest()
	if err != nil {
		slog.ErrorContext(ctx, "config error", "error", err)
		os.Exit(1)
	}

	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	pool, err := observability.ConnectPool(connectCtx, cfg.DatabaseURL)
	if err != nil {
		slog.ErrorContext(ctx, "database connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	guestMetrics, err := metrics.New(observability.MeterName)
	if err != nil {
		slog.ErrorContext(ctx, "metrics init", "error", err)
		os.Exit(1)
	}

	router := chi.NewRouter()
	router.Use(otelhttp.NewMiddleware("guest-service", otelhttp.WithFilter(isTraceable)))
	router.Use(correlation.Middleware)
	router.Use(observability.RouteAttrMiddleware)
	router.Use(maintenance.Middleware)

	swagger.Register(router)

	repo := postgres.NewRepository(pool)
	service := app.NewService(repo, guestMetrics)

	if err := metrics.RegisterOutboxGauges(observability.MeterName, repo.CountPending, repo.CountDead); err != nil {
		slog.ErrorContext(ctx, "register outbox gauges", "error", err)
		os.Exit(1)
	}

	rabbitPort, err := strconv.Atoi(cfg.RabbitMQPort)
	if err != nil {
		slog.ErrorContext(ctx, "invalid RABBITMQ_PORT", "value", cfg.RabbitMQPort, "error", err)
		os.Exit(1)
	}
	rabbitConn, err := rabbitmq.Dial(amqp.URI{
		Scheme:   "amqp",
		Host:     cfg.RabbitMQHost,
		Port:     rabbitPort,
		Username: cfg.RabbitMQUser,
		Password: cfg.RabbitMQPassword,
		Vhost:    cfg.RabbitMQVhost,
	}.String(), slog.Default())
	if err != nil {
		slog.ErrorContext(ctx, "rabbitmq connect", "error", err)
		os.Exit(1)
	}
	defer func() { _ = rabbitConn.Close() }()

	outboxDone := outbox.StartPublisher(ctx, repo, rabbitmq.NewPublisher(rabbitConn), 5*time.Second, 10)
	sagaConsumer := rabbitmq.NewConsumer(rabbitConn, app.NewSagaHandler(repo), contract.MaxRetries, slog.Default())
	consumerDone := make(chan struct{})
	go func() {
		defer close(consumerDone)
		// Restart on channel drop so a broker reconnect resumes consuming
		// instead of leaving the saga command path dead until pod restart.
		const maxBackoff = 30 * time.Second
		backoff := time.Second
		for {
			err := sagaConsumer.Start(ctx)
			if ctx.Err() != nil {
				return
			}
			slog.ErrorContext(ctx, "guest saga consumer stopped; restarting", "error", err, "backoff", backoff)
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

	transport.RegisterRoutes(router, transport.NewHandler(service))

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
		slog.InfoContext(ctx, "guest-service listening", "addr", cfg.Addr())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.ErrorContext(ctx, "server error", "error", err)
			os.Exit(1)
		}
	}()
	go func() {
		slog.InfoContext(ctx, "guest-service management listening", "addr", cfg.ManagementAddr())
		if err := managementSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.ErrorContext(ctx, "management server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	slog.InfoContext(context.Background(), "guest-service shutting down")
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.ErrorContext(shutdownCtx, "shutdown error", "error", err)
	}
	if err := managementSrv.Shutdown(shutdownCtx); err != nil {
		slog.ErrorContext(shutdownCtx, "management shutdown error", "error", err)
	}
	<-outboxDone
	<-consumerDone
}

type postgresPinger interface {
	Ping(context.Context) error
}

func newPostgresManagementHandler(pinger postgresPinger) http.Handler {
	return health.NewHandler(health.CheckFunc(pinger.Ping))
}

func isTraceable(r *http.Request) bool {
	return !strings.HasPrefix(r.URL.Path, "/swagger")
}
