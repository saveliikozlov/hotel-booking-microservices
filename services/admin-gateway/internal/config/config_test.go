package config_test

import (
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/admin-gateway/internal/config"
)

func TestLoadDefaultsAdminGateway(t *testing.T) {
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
	if cfg.ManagementAddr() != ":8081" {
		t.Fatalf("ManagementAddr = %q, want :8081", cfg.ManagementAddr())
	}
	if cfg.AnalyticsServiceURL != "http://analytics-service.team-04.svc.cluster.local" {
		t.Fatalf("AnalyticsServiceURL = %q", cfg.AnalyticsServiceURL)
	}
	if cfg.HotelServiceURL != "http://hotel-service.team-04.svc.cluster.local" {
		t.Fatalf("HotelServiceURL = %q", cfg.HotelServiceURL)
	}
	if cfg.OIDCIssuerURL != "https://keycloak.34.116.253.250.nip.io/realms/team-04" {
		t.Fatalf("OIDCIssuerURL = %q", cfg.OIDCIssuerURL)
	}
	if cfg.OIDCAudience != "shop-admin" {
		t.Fatalf("OIDCAudience = %q, want shop-admin", cfg.OIDCAudience)
	}
	if cfg.OIDCClientID != "shop-admin" {
		t.Fatalf("OIDCClientID = %q, want shop-admin", cfg.OIDCClientID)
	}
	if cfg.GatewayBaseURL != "https://team-04.admin.34.116.253.250.nip.io" {
		t.Fatalf("GatewayBaseURL = %q", cfg.GatewayBaseURL)
	}
	if cfg.RedirectURL() != "https://team-04.admin.34.116.253.250.nip.io/signin-oidc" {
		t.Fatalf("RedirectURL = %q", cfg.RedirectURL())
	}
}

func TestLoadReadsAdminGatewayEnv(t *testing.T) {
	t.Setenv("PORT", "9000")
	t.Setenv("MANAGEMENT_PORT", "9001")
	t.Setenv("ANALYTICS_SERVICE_URL", "http://analytics.internal")
	t.Setenv("HOTEL_SERVICE_URL", "http://hotel.internal")
	t.Setenv("OIDC_ISSUER_URL", "https://issuer.example/realms/team-04")
	t.Setenv("OIDC_AUDIENCE", "admin-api")
	t.Setenv("OIDC_CLIENT_ID", "shop-admin-alt")
	t.Setenv("OIDC_CLIENT_SECRET", "secret")
	t.Setenv("GATEWAY_BASE_URL", "https://admin.example/")
	t.Setenv("OIDC_BACKCHANNEL_INSECURE_SKIP_VERIFY", "true")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != "9000" || cfg.Addr() != ":9000" {
		t.Fatalf("port config = %q/%q, want 9000/:9000", cfg.Port, cfg.Addr())
	}
	if cfg.ManagementAddr() != ":9001" {
		t.Fatalf("ManagementAddr = %q, want :9001", cfg.ManagementAddr())
	}
	if cfg.AnalyticsServiceURL != "http://analytics.internal" {
		t.Fatalf("AnalyticsServiceURL = %q", cfg.AnalyticsServiceURL)
	}
	if cfg.HotelServiceURL != "http://hotel.internal" {
		t.Fatalf("HotelServiceURL = %q", cfg.HotelServiceURL)
	}
	if cfg.OIDCIssuerURL != "https://issuer.example/realms/team-04" {
		t.Fatalf("OIDCIssuerURL = %q", cfg.OIDCIssuerURL)
	}
	if cfg.OIDCAudience != "admin-api" {
		t.Fatalf("OIDCAudience = %q", cfg.OIDCAudience)
	}
	if cfg.OIDCClientID != "shop-admin-alt" {
		t.Fatalf("OIDCClientID = %q", cfg.OIDCClientID)
	}
	if cfg.OIDCClientSecret != "secret" {
		t.Fatalf("OIDCClientSecret = %q", cfg.OIDCClientSecret)
	}
	if cfg.RedirectURL() != "https://admin.example/signin-oidc" {
		t.Fatalf("RedirectURL = %q, want trailing slash trimmed", cfg.RedirectURL())
	}
	if !cfg.OIDCBackchannelInsecureSkipVerify {
		t.Fatal("OIDCBackchannelInsecureSkipVerify = false, want true")
	}
}

func TestLoadRejectsInvalidBoolEnv(t *testing.T) {
	t.Setenv("OIDC_BACKCHANNEL_INSECURE_SKIP_VERIFY", "maybe")

	if _, err := config.Load(); err == nil {
		t.Fatal("Load should reject invalid OIDC_BACKCHANNEL_INSECURE_SKIP_VERIFY")
	}
}
