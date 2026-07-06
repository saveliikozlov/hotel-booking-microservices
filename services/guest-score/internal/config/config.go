package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port                string
	GuestServiceURL     string
	AnalyticsServiceURL string
	AnalyticsToken      string
	RequestTimeout      time.Duration
}

func Load() (Config, error) {
	timeoutMS, err := getenvInt("REQUEST_TIMEOUT_MS", 1500)
	if err != nil {
		return Config{}, err
	}
	cfg := Config{
		Port:                getenv("PORT", "8080"),
		GuestServiceURL:     strings.TrimRight(getenv("GUEST_SERVICE_URL", "http://guest-service.team-04.svc.cluster.local"), "/"),
		AnalyticsServiceURL: strings.TrimRight(getenv("ANALYTICS_SERVICE_URL", "http://analytics-service.team-04.svc.cluster.local"), "/"),
		AnalyticsToken:      os.Getenv("ANALYTICS_INTERNAL_TOKEN"),
		RequestTimeout:      time.Duration(timeoutMS) * time.Millisecond,
	}
	if cfg.GuestServiceURL == "" {
		return Config{}, fmt.Errorf("GUEST_SERVICE_URL is required")
	}
	if cfg.AnalyticsServiceURL == "" {
		return Config{}, fmt.Errorf("ANALYTICS_SERVICE_URL is required")
	}
	return cfg, nil
}

func (c Config) Addr() string { return fmt.Sprintf(":%s", c.Port) }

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
