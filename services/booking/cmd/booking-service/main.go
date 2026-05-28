package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/docs/booking"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/adapters/httpclient"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	transport "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/transport/http"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/clock"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/config"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/db"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/health"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/swagger"
	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/log/global"
	"go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// @title Booking Service API
// @version 1.0
// @description Booking workflow service.
// @BasePath /
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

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

	if err := db.Migrate(cfg.DatabaseURL); err != nil {
		slog.Error("migration failed", "error", err)
		os.Exit(1)
	}

	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	pool, err := db.Connect(connectCtx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("database connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	router := chi.NewRouter()
	health.Register(router, pool)
	swagger.Register(router)

	metrics, err := app.NewMetrics()
	if err != nil {
		slog.Error("init metrics", "error", err)
		os.Exit(1)
	}

	repo := postgres.NewRepository(pool)
	cleanupDone := postgres.StartPendingCleanup(ctx, repo, time.Minute)
	service := app.NewService(repo, httpclient.NewHTTPHotelClient(cfg.HotelServiceURL), httpclient.NewHTTPGuestClient(cfg.GuestServiceURL), clock.System(), metrics)
	transport.RegisterRoutes(router, transport.NewHandler(service))

	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           otelhttp.NewHandler(router, "booking-service"),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		slog.Info("booking-service listening", "addr", cfg.Addr())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("booking-service shutting down")
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown error", "error", err)
	}
	<-cleanupDone
}

func NewLoggerProvider(ctx context.Context, endpoint string) (*log.LoggerProvider, error) {
	conn, err := grpc.NewClient(endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}

	exporter, err := otlploggrpc.New(ctx, otlploggrpc.WithGRPCConn(conn))
	if err != nil {
		return nil, err
	}

	res := resource.NewWithAttributes(
		semconv.SchemaURL,
		semconv.ServiceName("booking-service"),
		semconv.ServiceVersion("2.0.0"),
	)

	provider := log.NewLoggerProvider(
		log.WithProcessor(log.NewBatchProcessor(exporter)),
		log.WithResource(res),
	)

	return provider, nil
}

func NewMeterProvider(ctx context.Context, endpoint string) (*metric.MeterProvider, error) {
	conn, err := grpc.NewClient(endpoint, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}

	exporter, err := otlpmetricgrpc.New(ctx, otlpmetricgrpc.WithGRPCConn(conn))
	if err != nil {
		return nil, err
	}

	res := resource.NewWithAttributes(
		semconv.SchemaURL,
		semconv.ServiceName("booking-service"),
		semconv.ServiceVersion("2.0.0"),
	)

	mp := metric.NewMeterProvider(
		metric.WithReader(metric.NewPeriodicReader(exporter, metric.WithInterval(15*time.Second))),
		metric.WithResource(res),
	)

	return mp, nil
}
