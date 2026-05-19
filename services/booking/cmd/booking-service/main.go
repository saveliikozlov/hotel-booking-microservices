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
)

// @title Booking Service API
// @version 1.0
// @description Booking workflow service.
// @BasePath /
//
//goland:noinspection DuplicatedCode
func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	cfg := config.Load()
	if err := cfg.RequireDatabaseURL(); err != nil {
		slog.Error("config error", "error", err)
		os.Exit(1)
	}
	if cfg.HotelServiceURL == "" {
		slog.Error("HOTEL_SERVICE_URL is required")
		os.Exit(1)
	}
	if cfg.GuestServiceURL == "" {
		slog.Error("GUEST_SERVICE_URL is required")
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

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

	repo := postgres.NewRepository(pool)
	cleanupDone := postgres.StartPendingCleanup(ctx, repo, time.Minute)
	service := app.NewService(repo, httpclient.NewHTTPHotelClient(cfg.HotelServiceURL), httpclient.NewHTTPGuestClient(cfg.GuestServiceURL), clock.System())
	transport.RegisterRoutes(router, transport.NewHandler(service))

	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           router,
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
