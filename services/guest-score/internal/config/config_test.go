package config_test

import (
	"testing"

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
