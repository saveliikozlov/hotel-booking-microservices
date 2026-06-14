package config

import (
	"fmt"
	"os"
	"strconv"
)

type BookingConfig struct {
	Port             string
	DatabaseURL      string
	HotelServiceURL  string
	GuestServiceURL  string
	OtelEndpoint     string
	RabbitMQHost     string
	RabbitMQPort     string
	RabbitMQUser     string
	RabbitMQPassword string
	RabbitMQVhost    string
}

type HotelConfig struct {
	Port             string
	DatabaseURL      string
	RabbitMQHost     string
	RabbitMQPort     string
	RabbitMQUser     string
	RabbitMQPassword string
	RabbitMQVhost    string
}

type GuestConfig struct {
	Port             string
	DatabaseURL      string
	RabbitMQHost     string
	RabbitMQPort     string
	RabbitMQUser     string
	RabbitMQPassword string
	RabbitMQVhost    string
}

type NotificationConfig struct {
	Port         string
	DatabaseURL  string
	OtelEndpoint string

	RabbitMQHost           string
	RabbitMQPort           string
	RabbitMQUser           string
	RabbitMQPassword       string
	RabbitMQVhost          string
	NotificationMaxRetries int
}

func LoadBooking() (BookingConfig, error) {
	cfg := BookingConfig{
		Port:             getenv("PORT", "8080"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		HotelServiceURL:  os.Getenv("HOTEL_SERVICE_URL"),
		GuestServiceURL:  os.Getenv("GUEST_SERVICE_URL"),
		OtelEndpoint:     os.Getenv("OTEL_ENDPOINT"),
		RabbitMQHost:     getenv("RABBITMQ_HOST", "localhost"),
		RabbitMQPort:     getenv("RABBITMQ_PORT", "5672"),
		RabbitMQUser:     getenv("RABBITMQ_USER", "guest"),
		RabbitMQPassword: getenv("RABBITMQ_PASSWORD", "guest"),
		RabbitMQVhost:    getenv("RABBITMQ_VHOST", "/"),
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
		Port:             getenv("PORT", "8080"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		RabbitMQHost:     getenv("RABBITMQ_HOST", "localhost"),
		RabbitMQPort:     getenv("RABBITMQ_PORT", "5672"),
		RabbitMQUser:     getenv("RABBITMQ_USER", "guest"),
		RabbitMQPassword: getenv("RABBITMQ_PASSWORD", "guest"),
		RabbitMQVhost:    getenv("RABBITMQ_VHOST", "/"),
	}
	if cfg.DatabaseURL == "" {
		return HotelConfig{}, fmt.Errorf("DATABASE_URL is required")
	}
	return cfg, nil
}

func LoadGuest() (GuestConfig, error) {
	cfg := GuestConfig{
		Port:             getenv("PORT", "8080"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		RabbitMQHost:     getenv("RABBITMQ_HOST", "localhost"),
		RabbitMQPort:     getenv("RABBITMQ_PORT", "5672"),
		RabbitMQUser:     getenv("RABBITMQ_USER", "guest"),
		RabbitMQPassword: getenv("RABBITMQ_PASSWORD", "guest"),
		RabbitMQVhost:    getenv("RABBITMQ_VHOST", "/"),
	}
	if cfg.DatabaseURL == "" {
		return GuestConfig{}, fmt.Errorf("DATABASE_URL is required")
	}
	return cfg, nil
}

func LoadNotification() (NotificationConfig, error) {
	maxRetries, err := positiveIntEnv("NOTIFICATION_MAX_RETRIES", 3)
	if err != nil {
		return NotificationConfig{}, err
	}
	cfg := NotificationConfig{
		Port:                   getenv("PORT", "8080"),
		DatabaseURL:            os.Getenv("DATABASE_URL"),
		OtelEndpoint:           os.Getenv("OTEL_ENDPOINT"),
		NotificationMaxRetries: maxRetries,

		RabbitMQHost:     getenv("RABBITMQ_HOST", "localhost"),
		RabbitMQPort:     getenv("RABBITMQ_PORT", "5672"),
		RabbitMQUser:     getenv("RABBITMQ_USER", "guest"),
		RabbitMQPassword: getenv("RABBITMQ_PASSWORD", "guest"),
		RabbitMQVhost:    getenv("RABBITMQ_VHOST", "/"),
	}
	if cfg.DatabaseURL == "" {
		return NotificationConfig{}, fmt.Errorf("DATABASE_URL is required")
	}
	return cfg, nil
}

func (c BookingConfig) Addr() string      { return fmt.Sprintf(":%s", c.Port) }
func (c HotelConfig) Addr() string        { return fmt.Sprintf(":%s", c.Port) }
func (c GuestConfig) Addr() string        { return fmt.Sprintf(":%s", c.Port) }
func (c NotificationConfig) Addr() string { return fmt.Sprintf(":%s", c.Port) }

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func positiveIntEnv(key string, fallback int) (int, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be a positive integer: %w", key, err)
	}
	if parsed < 1 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return parsed, nil
}
