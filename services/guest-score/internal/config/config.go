package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port            string
	ManagementPort  string
	GuestServiceURL string
	HotelServiceURL string
	RequestTimeout  time.Duration
}

func Load() (Config, error) {
	timeoutMS, err := getenvInt("REQUEST_TIMEOUT_MS", 1500)
	if err != nil {
		return Config{}, err
	}
	cfg := Config{
		Port:            getenv("PORT", "8080"),
		ManagementPort:  getenv("MANAGEMENT_PORT", "8081"),
		GuestServiceURL: strings.TrimRight(getenv("GUEST_SERVICE_URL", "http://guest-service.team-04.svc.cluster.local"), "/"),
		HotelServiceURL: strings.TrimRight(getenv("HOTEL_SERVICE_URL", "http://hotel-service.team-04.svc.cluster.local"), "/"),
		RequestTimeout:  time.Duration(timeoutMS) * time.Millisecond,
	}
	if cfg.GuestServiceURL == "" {
		return Config{}, fmt.Errorf("GUEST_SERVICE_URL is required")
	}
	if cfg.HotelServiceURL == "" {
		return Config{}, fmt.Errorf("HOTEL_SERVICE_URL is required")
	}
	return cfg, nil
}

func (c Config) Addr() string { return fmt.Sprintf(":%s", c.Port) }

func (c Config) ManagementAddr() string { return fmt.Sprintf(":%s", c.ManagementPort) }

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getenvInt(key string, fallback int) (int, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	if parsed < 1 {
		return 0, fmt.Errorf("%s must be positive", key)
	}
	return parsed, nil
}
