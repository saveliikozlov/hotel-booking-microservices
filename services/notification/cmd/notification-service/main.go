package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/notification/internal/adapters/postgres"
	notificationrabbit "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/notification/internal/adapters/rabbitmq"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/notification/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/notification/internal/migrate"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/notification/internal/outbox"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/config"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/db"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/health"

	"github.com/go-chi/chi/v5"
	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/log/global"
	"go.opentelemetry.io/otel/propagation"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	if os.Getenv("RUN_MIGRATIONS_ONLY") == "true" {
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

	cfg, err := config.LoadNotification()
	if err != nil {
		logger.Error("config error", "error", err)
		os.Exit(1)
	}

	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))
	if cfg.OtelEndpoint != "" {
		lp, err := NewLoggerProvider(ctx, cfg.OtelEndpoint)
		if err != nil {
			logger.Error("logger provider", "error", err)
			os.Exit(1)
		}
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := lp.Shutdown(shutdownCtx); err != nil {
				logger.Error("logger provider shutdown", "error", err)
			}
		}()
		global.SetLoggerProvider(lp)
		logger = slog.New(otelslog.NewHandler(serviceName))
		slog.SetDefault(logger)

		mp, err := NewMeterProvider(ctx, cfg.OtelEndpoint)
		if err != nil {
			logger.Error("meter provider", "error", err)
			os.Exit(1)
		}
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := mp.Shutdown(shutdownCtx); err != nil {
				logger.Error("meter provider shutdown", "error", err)
			}
		}()
		otel.SetMeterProvider(mp)

		tp, err := NewTracerProvider(ctx, cfg.OtelEndpoint)
		if err != nil {
			logger.Error("tracer provider", "error", err)
			os.Exit(1)
		}
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := tp.Shutdown(shutdownCtx); err != nil {
				logger.Error("tracer provider shutdown", "error", err)
			}
		}()
		otel.SetTracerProvider(tp)
	}
	connectCtx, cancelConnect := context.WithTimeout(ctx, 10*time.Second)
	pool, err := db.Connect(connectCtx, cfg.DatabaseURL)
	cancelConnect()
	if err != nil {
		logger.Error("database connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	rabbitURI, err := amqpURIFromConfig(cfg)
	if err != nil {
		logger.Error("rabbitmq config error", "error", err)
		os.Exit(1)
	}
	rabbitConn, err := amqp.Dial(rabbitURI.String())
	if err != nil {
		logger.Error("rabbitmq connect", "error", err)
		os.Exit(1)
	}
	defer func() { _ = rabbitConn.Close() }()

	metrics, err := notificationrabbit.NewMetrics(otel.Meter(serviceName))
	if err != nil {
		logger.Error("notification metrics", "error", err)
		os.Exit(1)
	}

	repo := postgres.NewRepository(pool)
	handler := app.NewHandler(repo, logger)
	consumer := notificationrabbit.NewConsumer(rabbitConn, handler, cfg.NotificationMaxRetries, logger, metrics)
	outboxDone := outbox.StartPublisher(ctx, repo, notificationrabbit.NewPublisher(rabbitConn), 5*time.Second, 10)
	consumerDone := make(chan struct{})
	go func() {
		defer close(consumerDone)
		if err := consumer.Start(ctx); err != nil {
			logger.Error("notification consumer error", "error", err)
			os.Exit(1)
		}
	}()

	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           newRouter(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		logger.Info("notification-service listening", "addr", cfg.Addr())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("notification-service shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown error", "error", err)
	}
	<-outboxDone
	<-consumerDone
}

func newRouter() http.Handler {
	r := chi.NewRouter()
	health.RegisterLiveness(r)
	return r
}

func amqpURIFromConfig(cfg config.NotificationConfig) (amqp.URI, error) {
	rabbitPort, err := strconv.Atoi(cfg.RabbitMQPort)
	if err != nil {
		return amqp.URI{}, err
	}
	return amqp.URI{
		Scheme:   "amqp",
		Host:     cfg.RabbitMQHost,
		Port:     rabbitPort,
		Username: cfg.RabbitMQUser,
		Password: cfg.RabbitMQPassword,
		Vhost:    cfg.RabbitMQVhost,
	}, nil
}
