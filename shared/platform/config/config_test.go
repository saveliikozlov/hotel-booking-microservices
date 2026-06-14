package config_test

import (
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/config"
)

func setBookingRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("HOTEL_SERVICE_URL", "http://hotel")
	t.Setenv("GUEST_SERVICE_URL", "http://guest")
	t.Setenv("OTEL_ENDPOINT", "otel:4317")
}

func TestLoadBookingRabbitMQDefaults(t *testing.T) {
	setBookingRequiredEnv(t)

	cfg, err := config.LoadBooking()
	if err != nil {
		t.Fatalf("LoadBooking: %v", err)
	}
	if cfg.RabbitMQHost != "localhost" {
		t.Errorf("RabbitMQHost = %q, want localhost", cfg.RabbitMQHost)
	}
	if cfg.RabbitMQPort != "5672" {
		t.Errorf("RabbitMQPort = %q, want 5672", cfg.RabbitMQPort)
	}
	if cfg.RabbitMQUser != "guest" {
		t.Errorf("RabbitMQUser = %q, want guest", cfg.RabbitMQUser)
	}
	if cfg.RabbitMQPassword != "guest" {
		t.Errorf("RabbitMQPassword = %q, want guest", cfg.RabbitMQPassword)
	}
	if cfg.RabbitMQVhost != "/" {
		t.Errorf("RabbitMQVhost = %q, want /", cfg.RabbitMQVhost)
	}
}

func TestLoadBookingRabbitMQFromEnv(t *testing.T) {
	setBookingRequiredEnv(t)
	t.Setenv("RABBITMQ_HOST", "rabbit.example")
	t.Setenv("RABBITMQ_PORT", "5673")
	t.Setenv("RABBITMQ_USER", "admin")
	t.Setenv("RABBITMQ_PASSWORD", "secret")
	t.Setenv("RABBITMQ_VHOST", "/app")

	cfg, err := config.LoadBooking()
	if err != nil {
		t.Fatalf("LoadBooking: %v", err)
	}
	if cfg.RabbitMQHost != "rabbit.example" || cfg.RabbitMQPort != "5673" ||
		cfg.RabbitMQUser != "admin" || cfg.RabbitMQPassword != "secret" || cfg.RabbitMQVhost != "/app" {
		t.Errorf("rabbitmq config not read from env: %+v", cfg)
	}
}

func TestLoadNotificationDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://notification:notification@localhost/notification")
	cfg, err := config.LoadNotification()
	if err != nil {
		t.Fatalf("LoadNotification: %v", err)
	}
	if cfg.Port != "8080" {
		t.Errorf("Port = %q, want 8080", cfg.Port)
	}
	if cfg.RabbitMQHost != "localhost" || cfg.RabbitMQPort != "5672" ||
		cfg.RabbitMQUser != "guest" || cfg.RabbitMQPassword != "guest" || cfg.RabbitMQVhost != "/" {
		t.Errorf("rabbitmq defaults wrong: %+v", cfg)
	}
	if cfg.NotificationMaxRetries != 3 {
		t.Errorf("NotificationMaxRetries = %d, want 3", cfg.NotificationMaxRetries)
	}
}

func TestLoadNotificationReadsEnv(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://notification:notification@localhost/notification")
	t.Setenv("PORT", "5004")
	t.Setenv("RABBITMQ_HOST", "rabbit.example")
	t.Setenv("OTEL_ENDPOINT", "otel:4317")
	t.Setenv("NOTIFICATION_MAX_RETRIES", "5")

	cfg, err := config.LoadNotification()
	if err != nil {
		t.Fatalf("LoadNotification: %v", err)
	}
	if cfg.Port != "5004" {
		t.Errorf("Port = %q, want 5004", cfg.Port)
	}
	if cfg.RabbitMQHost != "rabbit.example" {
		t.Errorf("RabbitMQHost = %q, want rabbit.example", cfg.RabbitMQHost)
	}
	if cfg.OtelEndpoint != "otel:4317" {
		t.Errorf("OtelEndpoint = %q, want otel:4317", cfg.OtelEndpoint)
	}
	if cfg.NotificationMaxRetries != 5 {
		t.Errorf("NotificationMaxRetries = %d, want 5", cfg.NotificationMaxRetries)
	}
}

func TestLoadNotificationRejectsInvalidMaxRetries(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://notification:notification@localhost/notification")
	t.Setenv("NOTIFICATION_MAX_RETRIES", "zero")

	_, err := config.LoadNotification()
	if err == nil {
		t.Fatal("LoadNotification should reject non-numeric NOTIFICATION_MAX_RETRIES")
	}
}
