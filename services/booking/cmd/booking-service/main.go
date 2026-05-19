package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	_ "booking/docs/booking"
	"booking/services/booking/internal/adapters/httpclient"
	"booking/services/booking/internal/adapters/postgres"
	"booking/services/booking/internal/app"
	transport "booking/services/booking/internal/transport/http"
	"booking/shared/platform/config"
	"booking/shared/platform/db"
	"booking/shared/platform/health"
	"booking/shared/platform/swagger"

	"github.com/go-chi/chi/v5"
)

// @title Booking Service API
// @version 1.0
// @description Booking workflow service.
// @BasePath /
//
//goland:noinspection DuplicatedCode
func main() {
	cfg := config.Load()
	if err := cfg.RequireDatabaseURL(); err != nil {
		log.Fatal(err)
	}
	if cfg.HotelServiceURL == "" {
		log.Fatal("HOTEL_SERVICE_URL is required")
	}
	if cfg.GuestServiceURL == "" {
		log.Fatal("GUEST_SERVICE_URL is required")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	pool, err := db.Connect(connectCtx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	router := chi.NewRouter()
	health.Register(router, pool)
	swagger.Register(router)

	repo := postgres.NewRepository(pool)
	postgres.StartPendingCleanup(ctx, repo, time.Minute)
	service := app.NewService(repo, httpclient.NewHTTPHotelClient(cfg.HotelServiceURL), httpclient.NewHTTPGuestClient(cfg.GuestServiceURL))
	transport.RegisterRoutes(router, transport.NewHandler(service))

	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("booking-service listening on %s", cfg.Addr())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	<-ctx.Done()
	log.Println("booking-service shutting down")
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
}
