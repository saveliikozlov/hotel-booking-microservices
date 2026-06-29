package config_test

import (
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/api-gateway/internal/config"
)

func TestLoadDefaultsPort(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != "8080" {
		t.Fatalf("Port = %q, want 8080", cfg.Port)
	}
	if cfg.Addr() != ":8080" {
		t.Fatalf("Addr = %q, want :8080", cfg.Addr())
	}
	if cfg.HotelServiceURL != "http://hotel-service.team-04.svc.cluster.local" {
		t.Fatalf("HotelServiceURL = %q", cfg.HotelServiceURL)
	}
	if cfg.BookingServiceURL != "http://booking-service.team-04.svc.cluster.local" {
		t.Fatalf("BookingServiceURL = %q", cfg.BookingServiceURL)
	}
}

func TestLoadReadsEnv(t *testing.T) {
	t.Setenv("PORT", "9000")
	t.Setenv("HOTEL_SERVICE_URL", "http://hotel.internal")
	t.Setenv("BOOKING_SERVICE_URL", "http://booking.internal")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != "9000" {
		t.Fatalf("Port = %q, want 9000", cfg.Port)
	}
	if cfg.Addr() != ":9000" {
		t.Fatalf("Addr = %q, want :9000", cfg.Addr())
	}
	if cfg.HotelServiceURL != "http://hotel.internal" {
		t.Fatalf("HotelServiceURL = %q", cfg.HotelServiceURL)
	}
	if cfg.BookingServiceURL != "http://booking.internal" {
		t.Fatalf("BookingServiceURL = %q", cfg.BookingServiceURL)
	}
}
