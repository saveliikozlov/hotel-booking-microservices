package config

import (
	"fmt"
	"os"
)

type BookingConfig struct {
	Port            string
	DatabaseURL     string
	HotelServiceURL string
	GuestServiceURL string
	OtelEndpoint    string
}

type HotelConfig struct {
	Port        string
	DatabaseURL string
}

type GuestConfig struct {
	Port        string
	DatabaseURL string
}

func LoadBooking() (BookingConfig, error) {
	cfg := BookingConfig{
		Port:            getenv("PORT", "8080"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		HotelServiceURL: os.Getenv("HOTEL_SERVICE_URL"),
		GuestServiceURL: os.Getenv("GUEST_SERVICE_URL"),
		OtelEndpoint:    os.Getenv("OTEL_ENDPOINT"),
	}
	if cfg.DatabaseURL == "" {
		return BookingConfig{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.HotelServiceURL == "" {
		return BookingConfig{}, fmt.Errorf("HOTEL_SERVICE_URL is required")
	}
	if cfg.GuestServiceURL == "" {
		return BookingConfig{}, fmt.Errorf("GUEST_SERVICE_URL is required")
	}
	if cfg.OtelEndpoint == "" {
		return BookingConfig{}, fmt.Errorf("OTEL_ENDPOINT is required")
	}
	return cfg, nil
}

func LoadHotel() (HotelConfig, error) {
	cfg := HotelConfig{
		Port:        getenv("PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}
	if cfg.DatabaseURL == "" {
		return HotelConfig{}, fmt.Errorf("DATABASE_URL is required")
	}
	return cfg, nil
}

func LoadGuest() (GuestConfig, error) {
	cfg := GuestConfig{
		Port:        getenv("PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}
	if cfg.DatabaseURL == "" {
		return GuestConfig{}, fmt.Errorf("DATABASE_URL is required")
	}
	return cfg, nil
}

func (c BookingConfig) Addr() string { return fmt.Sprintf(":%s", c.Port) }
func (c HotelConfig) Addr() string   { return fmt.Sprintf(":%s", c.Port) }
func (c GuestConfig) Addr() string   { return fmt.Sprintf(":%s", c.Port) }

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
