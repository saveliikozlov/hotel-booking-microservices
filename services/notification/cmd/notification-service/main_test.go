package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/config"
)

func TestNewRouterServesHealthz(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	newRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

func TestNewRouterServesMetrics(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()

	newRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

func TestAMQPURIFromConfig(t *testing.T) {
	uri, err := amqpURIFromConfig(config.NotificationConfig{
		RabbitMQHost:     "rabbit.example",
		RabbitMQPort:     "5673",
		RabbitMQUser:     "admin",
		RabbitMQPassword: "secret",
		RabbitMQVhost:    "/team-04",
	})
	if err != nil {
		t.Fatalf("amqpURIFromConfig: %v", err)
	}
	if got := uri.String(); got != "amqp://admin:secret@rabbit.example:5673/%2Fteam-04" {
		t.Errorf("uri = %q, want amqp://admin:secret@rabbit.example:5673/%%2Fteam-04", got)
	}
}

func TestAMQPURIFromConfigRejectsInvalidPort(t *testing.T) {
	_, err := amqpURIFromConfig(config.NotificationConfig{RabbitMQPort: "not-a-port"})
	if err == nil {
		t.Fatal("amqpURIFromConfig should reject invalid RabbitMQ port")
	}
}
