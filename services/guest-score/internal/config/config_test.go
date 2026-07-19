package config_test

import (
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest-score/internal/config"
)

func TestManagementPortDefaultsAndReadsEnv(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load defaults: %v", err)
	}
	if cfg.ManagementAddr() != ":8081" {
		t.Fatalf("ManagementAddr = %q, want :8081", cfg.ManagementAddr())
	}

	t.Setenv("MANAGEMENT_PORT", "9001")
	cfg, err = config.Load()
	if err != nil {
		t.Fatalf("Load env: %v", err)
	}
	if cfg.ManagementAddr() != ":9001" {
		t.Fatalf("ManagementAddr = %q, want :9001", cfg.ManagementAddr())
	}
}

func TestResilienceDefaults(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load defaults: %v", err)
	}
	if cfg.RequestTimeout != 5*time.Second {
		t.Fatalf("RequestTimeout = %s, want 5s", cfg.RequestTimeout)
	}
	if cfg.PerAttemptTimeout != 2*time.Second {
		t.Fatalf("PerAttemptTimeout = %s, want 2s", cfg.PerAttemptTimeout)
	}
	if cfg.MaxRetries != 3 {
		t.Fatalf("MaxRetries = %d, want 3", cfg.MaxRetries)
	}
}

func TestResilienceConfigRejectsInvalidBounds(t *testing.T) {
	t.Setenv("REQUEST_TIMEOUT_MS", "1000")
	t.Setenv("PER_ATTEMPT_TIMEOUT_MS", "2000")
	if _, err := config.Load(); err == nil {
		t.Fatal("Load accepted a per-attempt timeout above the total timeout")
	}
}
