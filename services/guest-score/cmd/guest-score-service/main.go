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

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/adapters/httpclient"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/config"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/observability"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/resilience"
	transport "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/transport/http"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/health"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		slog.Error("config error", "error", err)
		os.Exit(1)
	}

	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))
	if cfg.OtelEndpoint != "" {
		tp, err := observability.NewTracerProvider(ctx, cfg.OtelEndpoint)
		if err != nil {
			slog.Error("tracer provider", "error", err)
			os.Exit(1)
		}
		otel.SetTracerProvider(tp)
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := tp.Shutdown(shutdownCtx); err != nil {
				slog.Error("tracer provider shutdown", "error", err)
			}
		}()
	}

	settings := resilience.DefaultSettings()
	settings.MaxRetries = cfg.MaxRetries
	settings.RetryDelay = cfg.RetryDelay
	settings.MaxRetryDelay = cfg.MaxRetryDelay
	settings.PerAttemptTimeout = cfg.PerAttemptTimeout
	settings.TotalRequestTimeout = cfg.RequestTimeout
	client := httpclient.NewWithSettings(cfg.GuestServiceURL, cfg.HotelServiceURL, settings)
	service := app.NewService(client, client, time.Now)

	router := chi.NewRouter()
	router.Use(otelhttp.NewMiddleware(observability.ServiceName))
	router.Use(middleware.RequestID, middleware.RealIP, middleware.Recoverer)
	transport.RegisterRoutes(router, transport.NewHandler(service))

	server := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}
	managementServer := &http.Server{
		Addr:              cfg.ManagementAddr(),
		Handler:           health.NewHandler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		slog.Info("guest score service listening", "addr", cfg.Addr())
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("http server failed", "error", err)
			stop()
		}
	}()
	go func() {
		slog.Info("guest score management listening", "addr", cfg.ManagementAddr())
		if err := managementServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("management server failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("http server shutdown failed", "error", err)
	}
	if err := managementServer.Shutdown(shutdownCtx); err != nil {
		slog.Error("management server shutdown failed", "error", err)
	}
}
