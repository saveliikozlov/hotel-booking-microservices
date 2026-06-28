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
}

func TestLoadReadsPortFromEnv(t *testing.T) {
	t.Setenv("PORT", "9000")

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
}
