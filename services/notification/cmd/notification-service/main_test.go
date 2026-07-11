package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/config"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/health"
)

func TestApplicationRouterDoesNotExposeLegacyHealth(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	newRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestManagementLivenessStaysUpWhenRabbitMQIsDown(t *testing.T) {
	handler := newManagementHandler(health.CheckFunc(func(context.Context) error {
		return errors.New("RabbitMQ down")
	}))

	live := httptest.NewRecorder()
	handler.ServeHTTP(live, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if live.Code != http.StatusOK {
		t.Fatalf("liveness status = %d, want 200", live.Code)
	}

	ready := httptest.NewRecorder()
	handler.ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if ready.Code != http.StatusServiceUnavailable {
		t.Fatalf("readiness status = %d, want 503", ready.Code)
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
