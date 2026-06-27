package config_test

import (
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/analytics/internal/config"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != "8080" {
		t.Errorf("Port = %q, want 8080", cfg.Port)
	}
	if cfg.ClickHouseURL != "http://localhost:8123" {
		t.Errorf("ClickHouseURL = %q", cfg.ClickHouseURL)
	}
	if cfg.ClickHouseDatabase != "team_04" {
		t.Errorf("ClickHouseDatabase = %q", cfg.ClickHouseDatabase)
	}
	if cfg.ClickHouseUser != "default" {
		t.Errorf("ClickHouseUser = %q", cfg.ClickHouseUser)
	}
	if cfg.Addr() != ":8080" {
		t.Errorf("Addr = %q", cfg.Addr())
	}
}

func TestLoadReadsEnv(t *testing.T) {
	t.Setenv("PORT", "9000")
	t.Setenv("CLICKHOUSE_URL", "http://clickhouse:8123")
	t.Setenv("CLICKHOUSE_DATABASE", "team_07")
	t.Setenv("CLICKHOUSE_USER", "reader")
	t.Setenv("CLICKHOUSE_PASSWORD", "secret")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != "9000" || cfg.ClickHouseURL != "http://clickhouse:8123" ||
		cfg.ClickHouseDatabase != "team_07" || cfg.ClickHouseUser != "reader" ||
		cfg.ClickHousePassword != "secret" {
		t.Errorf("config not read from env: %+v", cfg)
	}
}
