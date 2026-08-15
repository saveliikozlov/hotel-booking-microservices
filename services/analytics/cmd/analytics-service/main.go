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

	clickhouseadapter "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/analytics/internal/adapters/clickhouse"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/analytics/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/analytics/internal/config"
	transport "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/analytics/internal/transport/http"
	gatewayauth "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/auth"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/health"

	"github.com/go-chi/chi/v5"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("config error", "error", err)
		os.Exit(1)
	}

	client := clickhouseadapter.NewClient(cfg.ClickHouseURL, cfg.ClickHouseDatabase, cfg.ClickHouseUser, cfg.ClickHousePassword)
	service := app.NewService(clickhouseadapter.NewRepository(client))

	bearer, err := gatewayauth.NewBearerAuthenticator(ctx, gatewayauth.Config{
		IssuerURL:                     cfg.OIDCIssuerURL,
		Audience:                      cfg.OIDCAudience,
		BackchannelInsecureSkipVerify: cfg.OIDCBackchannelInsecureSkipVerify,
	}, logger)
	if err != nil {
		logger.Error("auth setup error", "error", err)
		os.Exit(1)
	}

	router := chi.NewRouter()
	transport.RegisterAuthenticatedRoutes(router, transport.NewHandler(service), bearer.Middleware, gatewayauth.RequireRole("admin"))

	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	managementSrv := &http.Server{
		Addr:              cfg.ManagementAddr(),
		Handler:           health.NewHandler(health.CheckFunc(client.Ping)),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("analytics-service listening", "addr", cfg.Addr())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server error", "error", err)
			os.Exit(1)
		}
	}()
	go func() {
		logger.Info("analytics-service management listening", "addr", cfg.ManagementAddr())
		if err := managementSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("management server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("analytics-service shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown error", "error", err)
	}
	if err := managementSrv.Shutdown(shutdownCtx); err != nil {
		logger.Error("management shutdown error", "error", err)
	}
}
