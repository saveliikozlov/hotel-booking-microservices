package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port              string
	ManagementPort    string
	GuestServiceURL   string
	HotelServiceURL   string
	OtelEndpoint      string
	RequestTimeout    time.Duration
	PerAttemptTimeout time.Duration
	MaxRetries        int
	RetryDelay        time.Duration
	MaxRetryDelay     time.Duration
}

func Load() (Config, error) {
	timeoutMS, err := getenvInt("REQUEST_TIMEOUT_MS", 5000)
	if err != nil {
		return Config{}, err
	}
	perAttemptTimeoutMS, err := getenvInt("PER_ATTEMPT_TIMEOUT_MS", 2000)
	if err != nil {
		return Config{}, err
	}
	maxRetries, err := getenvNonNegativeInt("MAX_RETRIES", 3)
	if err != nil {
		return Config{}, err
	}
	retryDelayMS, err := getenvInt("RETRY_DELAY_MS", 200)
	if err != nil {
		return Config{}, err
	}
	maxRetryDelayMS, err := getenvInt("MAX_RETRY_DELAY_MS", 1000)
	if err != nil {
		return Config{}, err
	}
	cfg := Config{
		Port:              getenv("PORT", "8080"),
		ManagementPort:    getenv("MANAGEMENT_PORT", "8081"),
		GuestServiceURL:   strings.TrimRight(getenv("GUEST_SERVICE_URL", "http://guest-service.team-04.svc.cluster.local"), "/"),
		HotelServiceURL:   strings.TrimRight(getenv("HOTEL_SERVICE_URL", "http://hotel-service.team-04.svc.cluster.local"), "/"),
		OtelEndpoint:      strings.TrimSpace(os.Getenv("OTEL_ENDPOINT")),
		RequestTimeout:    time.Duration(timeoutMS) * time.Millisecond,
		PerAttemptTimeout: time.Duration(perAttemptTimeoutMS) * time.Millisecond,
		MaxRetries:        maxRetries,
		RetryDelay:        time.Duration(retryDelayMS) * time.Millisecond,
		MaxRetryDelay:     time.Duration(maxRetryDelayMS) * time.Millisecond,
	}
	if cfg.GuestServiceURL == "" {
		return Config{}, fmt.Errorf("GUEST_SERVICE_URL is required")
	}
	if cfg.HotelServiceURL == "" {
		return Config{}, fmt.Errorf("HOTEL_SERVICE_URL is required")
	}
	if cfg.PerAttemptTimeout > cfg.RequestTimeout {
		return Config{}, fmt.Errorf("PER_ATTEMPT_TIMEOUT_MS must not exceed REQUEST_TIMEOUT_MS")
	}
	if cfg.RetryDelay > cfg.MaxRetryDelay {
		return Config{}, fmt.Errorf("RETRY_DELAY_MS must not exceed MAX_RETRY_DELAY_MS")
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

func getenvNonNegativeInt(key string, fallback int) (int, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	if parsed < 0 {
		return 0, fmt.Errorf("%s must not be negative", key)
	}
	return parsed, nil
}
