package config

import (
	"fmt"
	"os"
)

type Service struct {
	Port              string
	DatabaseURL       string
	HotelServiceURL   string
	GuestServiceURL   string
	BookingServiceURL string
}

func Load() Service {
	return Service{
		Port:              getenv("PORT", "8080"),
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		HotelServiceURL:   os.Getenv("HOTEL_SERVICE_URL"),
		GuestServiceURL:   os.Getenv("GUEST_SERVICE_URL"),
		BookingServiceURL: os.Getenv("BOOKING_SERVICE_URL"),
	}
}

func (s Service) Addr() string {
	return fmt.Sprintf(":%s", s.Port)
}

func (s Service) RequireDatabaseURL() error {
	if s.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	return nil
}

func getenv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}
