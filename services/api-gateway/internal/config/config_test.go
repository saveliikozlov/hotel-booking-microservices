package config_test

import (
	"testing"
	"time"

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
	if cfg.ManagementAddr() != ":8081" {
		t.Fatalf("ManagementAddr = %q, want :8081", cfg.ManagementAddr())
	}
	if cfg.HotelServiceURL != "http://hotel-service.team-04.svc.cluster.local" {
		t.Fatalf("HotelServiceURL = %q", cfg.HotelServiceURL)
	}
	if cfg.BookingServiceURL != "http://booking-service.team-04.svc.cluster.local" {
		t.Fatalf("BookingServiceURL = %q", cfg.BookingServiceURL)
	}
	if cfg.GuestScoreServiceURL != "http://guest-score-service.team-04.svc.cluster.local" {
		t.Fatalf("GuestScoreServiceURL = %q", cfg.GuestScoreServiceURL)
	}
	if cfg.OIDCIssuerURL != "https://keycloak.34.116.253.250.nip.io/realms/team-04" {
		t.Fatalf("OIDCIssuerURL = %q", cfg.OIDCIssuerURL)
	}
	if cfg.OIDCAudience != "shop-web" {
		t.Fatalf("OIDCAudience = %q", cfg.OIDCAudience)
	}
	if cfg.OIDCBackchannelInsecureSkipVerify {
		t.Fatal("OIDCBackchannelInsecureSkipVerify = true, want false")
	}
	if cfg.RateLimit.Limit != 10 || cfg.RateLimit.Period != time.Second {
		t.Fatalf("RateLimit = %+v, want 10 requests per second", cfg.RateLimit)
	}
	if cfg.RedisAddress != "redis-master.team-04.svc.cluster.local:6379" {
		t.Fatalf("RedisAddress = %q", cfg.RedisAddress)
	}
	if cfg.RedisPassword != "" {
		t.Fatalf("RedisPassword = %q, want empty default", cfg.RedisPassword)
	}
}

func TestLoadReadsEnv(t *testing.T) {
	t.Setenv("PORT", "9000")
	t.Setenv("MANAGEMENT_PORT", "9001")
	t.Setenv("HOTEL_SERVICE_URL", "http://hotel.internal")
	t.Setenv("BOOKING_SERVICE_URL", "http://booking.internal")
	t.Setenv("GUEST_SCORE_SERVICE_URL", "http://guest-score.internal")
	t.Setenv("OIDC_ISSUER_URL", "https://issuer.example/realms/team-04")
	t.Setenv("OIDC_AUDIENCE", "api-client")
	t.Setenv("OIDC_BACKCHANNEL_INSECURE_SKIP_VERIFY", "true")
	t.Setenv("RATE_LIMIT", "25-M")
	t.Setenv("REDIS_ADDRESS", "redis.internal:6380")
	t.Setenv("REDIS_PASSWORD", "redis-secret")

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
	if cfg.ManagementAddr() != ":9001" {
		t.Fatalf("ManagementAddr = %q, want :9001", cfg.ManagementAddr())
	}
	if cfg.HotelServiceURL != "http://hotel.internal" {
		t.Fatalf("HotelServiceURL = %q", cfg.HotelServiceURL)
	}
	if cfg.BookingServiceURL != "http://booking.internal" {
		t.Fatalf("BookingServiceURL = %q", cfg.BookingServiceURL)
	}
	if cfg.GuestScoreServiceURL != "http://guest-score.internal" {
		t.Fatalf("GuestScoreServiceURL = %q", cfg.GuestScoreServiceURL)
	}
	if cfg.OIDCIssuerURL != "https://issuer.example/realms/team-04" {
		t.Fatalf("OIDCIssuerURL = %q", cfg.OIDCIssuerURL)
	}
	if cfg.OIDCAudience != "api-client" {
		t.Fatalf("OIDCAudience = %q", cfg.OIDCAudience)
	}
	if !cfg.OIDCBackchannelInsecureSkipVerify {
		t.Fatal("OIDCBackchannelInsecureSkipVerify = false, want true")
	}
	if cfg.RateLimit.Limit != 25 || cfg.RateLimit.Period != time.Minute {
		t.Fatalf("RateLimit = %+v, want 25 requests per minute", cfg.RateLimit)
	}
	if cfg.RedisAddress != "redis.internal:6380" {
		t.Fatalf("RedisAddress = %q", cfg.RedisAddress)
	}
	if cfg.RedisPassword != "redis-secret" {
		t.Fatalf("RedisPassword = %q", cfg.RedisPassword)
	}
}

func TestLoadRejectsInvalidBoolEnv(t *testing.T) {
	t.Setenv("OIDC_BACKCHANNEL_INSECURE_SKIP_VERIFY", "maybe")

	if _, err := config.Load(); err == nil {
		t.Fatal("Load should reject invalid OIDC_BACKCHANNEL_INSECURE_SKIP_VERIFY")
	}
}

func TestLoadRejectsInvalidRateLimit(t *testing.T) {
	t.Setenv("RATE_LIMIT", "ten-per-second")

	if _, err := config.Load(); err == nil {
		t.Fatal("Load should reject invalid RATE_LIMIT")
	}
}

func TestLoadRejectsZeroRateLimit(t *testing.T) {
	t.Setenv("RATE_LIMIT", "0-S")

	if _, err := config.Load(); err == nil {
		t.Fatal("Load should reject zero RATE_LIMIT")
	}
}

func TestLoadDefaultsOIDCClient(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.OIDCClientID != "shop-web" {
		t.Fatalf("OIDCClientID = %q, want shop-web", cfg.OIDCClientID)
	}
	if cfg.OIDCClientSecret != "" {
		t.Fatalf("OIDCClientSecret = %q, want empty default", cfg.OIDCClientSecret)
	}
	if cfg.GatewayBaseURL != "https://team-04.api.34.116.253.250.nip.io" {
		t.Fatalf("GatewayBaseURL = %q", cfg.GatewayBaseURL)
	}
	if cfg.RedirectURL() != "https://team-04.api.34.116.253.250.nip.io/signin-oidc" {
		t.Fatalf("RedirectURL = %q", cfg.RedirectURL())
	}
}

func TestLoadReadsOIDCClientEnv(t *testing.T) {
	t.Setenv("OIDC_CLIENT_ID", "shop-admin")
	t.Setenv("OIDC_CLIENT_SECRET", "s3cr3t")
	t.Setenv("GATEWAY_BASE_URL", "https://gw.example/")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.OIDCClientID != "shop-admin" {
		t.Fatalf("OIDCClientID = %q", cfg.OIDCClientID)
	}
	if cfg.OIDCClientSecret != "s3cr3t" {
		t.Fatalf("OIDCClientSecret = %q", cfg.OIDCClientSecret)
	}
	if cfg.RedirectURL() != "https://gw.example/signin-oidc" {
		t.Fatalf("RedirectURL = %q, want trailing slash trimmed", cfg.RedirectURL())
	}
}
