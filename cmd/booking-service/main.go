package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	_ "booking/docs/booking"
	"booking/internal/booking"
	"booking/internal/platform/config"
	"booking/internal/platform/db"
	"booking/internal/platform/health"
	"booking/internal/platform/swagger"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// @title Booking Service API
// @version 1.0
// @description Booking workflow service.
// @BasePath /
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
	router.Use(middleware.RequestID, middleware.RealIP, middleware.Logger, middleware.Recoverer)
	health.Register(router, pool)
	swagger.Register(router)

	repo := booking.NewRepository(pool)
	booking.StartPendingCleanup(ctx, repo, time.Minute)
	handler := booking.NewHandler(repo, booking.NewHTTPHotelClient(cfg.HotelServiceURL), booking.NewHTTPGuestClient(cfg.GuestServiceURL))
	handler.RegisterRoutes(router)

	log.Printf("booking-service listening on %s", cfg.Addr())
	log.Fatal(http.ListenAndServe(cfg.Addr(), router))
}
