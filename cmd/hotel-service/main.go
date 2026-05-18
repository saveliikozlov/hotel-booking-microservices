package main

import (
	"context"
	"log"
	"net/http"
	"time"

	_ "booking/docs/hotel"
	"booking/internal/hotel"
	"booking/internal/platform/config"
	"booking/internal/platform/db"
	"booking/internal/platform/health"
	"booking/internal/platform/swagger"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// @title Hotel Service API
// @version 1.0
// @description Hotel and room catalog service.
// @BasePath /
func main() {
	cfg := config.Load()
	if err := cfg.RequireDatabaseURL(); err != nil {
		log.Fatal(err)
	}
	if cfg.BookingServiceURL == "" {
		log.Fatal("BOOKING_SERVICE_URL is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	router := chi.NewRouter()
	router.Use(middleware.RequestID, middleware.RealIP, middleware.Logger, middleware.Recoverer)
	health.Register(router, pool)
	swagger.Register(router)

	repo := hotel.NewRepository(pool)
	handler := hotel.NewHandler(repo, hotel.NewHTTPBookingClient(cfg.BookingServiceURL))
	handler.RegisterRoutes(router)

	log.Printf("hotel-service listening on %s", cfg.Addr())
	log.Fatal(http.ListenAndServe(cfg.Addr(), router))
}
