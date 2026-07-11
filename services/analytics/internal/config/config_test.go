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
	if cfg.ManagementAddr() != ":8081" {
		t.Errorf("ManagementAddr = %q, want :8081", cfg.ManagementAddr())
	}
}

func TestLoadReadsEnv(t *testing.T) {
	t.Setenv("PORT", "9000")
	t.Setenv("MANAGEMENT_PORT", "9001")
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
	if cfg.ManagementAddr() != ":9001" {
		t.Errorf("ManagementAddr = %q, want :9001", cfg.ManagementAddr())
	}
}

func TestLoadDefaultsOIDC(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.OIDCIssuerURL != "https://keycloak.34.116.253.250.nip.io/realms/team-04" {
		t.Errorf("OIDCIssuerURL = %q", cfg.OIDCIssuerURL)
	}
	if cfg.OIDCAudience != "account" {
		t.Errorf("OIDCAudience = %q, want account", cfg.OIDCAudience)
	}
	if cfg.OIDCBackchannelInsecureSkipVerify {
		t.Error("OIDCBackchannelInsecureSkipVerify = true, want false")
	}
}

func TestLoadReadsOIDCEnv(t *testing.T) {
	t.Setenv("OIDC_ISSUER_URL", "https://issuer.example/realms/team-04")
	t.Setenv("OIDC_AUDIENCE", "analytics")
	t.Setenv("OIDC_BACKCHANNEL_INSECURE_SKIP_VERIFY", "true")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.OIDCIssuerURL != "https://issuer.example/realms/team-04" ||
		cfg.OIDCAudience != "analytics" || !cfg.OIDCBackchannelInsecureSkipVerify {
		t.Errorf("OIDC config not read from env: %+v", cfg)
	}
}

func TestLoadRejectsInvalidBoolEnv(t *testing.T) {
	t.Setenv("OIDC_BACKCHANNEL_INSECURE_SKIP_VERIFY", "maybe")

	if _, err := config.Load(); err == nil {
		t.Fatal("Load should reject invalid OIDC_BACKCHANNEL_INSECURE_SKIP_VERIFY")
	}
}
