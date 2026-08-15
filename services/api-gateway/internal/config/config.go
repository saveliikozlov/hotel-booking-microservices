package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/ulule/limiter/v3"
)

type Config struct {
	Port                              string
	ManagementPort                    string
	HotelServiceURL                   string
	BookingServiceURL                 string
	GuestScoreServiceURL              string
	OIDCIssuerURL                     string
	OIDCAudience                      string
	OIDCClientID                      string
	OIDCClientSecret                  string
	GatewayBaseURL                    string
	OIDCBackchannelInsecureSkipVerify bool
	RateLimit                         limiter.Rate
	RedisAddress                      string
	RedisPassword                     string
}

func Load() (Config, error) {
	insecureBackchannel, err := getenvBool("OIDC_BACKCHANNEL_INSECURE_SKIP_VERIFY", false)
	if err != nil {
		return Config{}, err
	}
	rateLimit, err := limiter.NewRateFromFormatted(getenv("RATE_LIMIT", "10-S"))
	if err != nil {
		return Config{}, fmt.Errorf("RATE_LIMIT must use <requests>-<S|M|H|D>: %w", err)
	}
	if rateLimit.Limit < 1 {
		return Config{}, fmt.Errorf("RATE_LIMIT requests must be greater than zero")
	}

	return Config{
		Port:                              getenv("PORT", "8080"),
		ManagementPort:                    getenv("MANAGEMENT_PORT", "8081"),
		HotelServiceURL:                   getenv("HOTEL_SERVICE_URL", "http://hotel-service.team-04.svc.cluster.local"),
		BookingServiceURL:                 getenv("BOOKING_SERVICE_URL", "http://booking-service.team-04.svc.cluster.local"),
		GuestScoreServiceURL:              getenv("GUEST_SCORE_SERVICE_URL", "http://guest-score-service.team-04.svc.cluster.local"),
		OIDCIssuerURL:                     getenv("OIDC_ISSUER_URL", "https://keycloak.34.116.253.250.nip.io/realms/team-04"),
		OIDCAudience:                      getenv("OIDC_AUDIENCE", "shop-web"),
		OIDCClientID:                      getenv("OIDC_CLIENT_ID", "shop-web"),
		OIDCClientSecret:                  os.Getenv("OIDC_CLIENT_SECRET"),
		GatewayBaseURL:                    getenv("GATEWAY_BASE_URL", "https://team-04.api.34.116.253.250.nip.io"),
		OIDCBackchannelInsecureSkipVerify: insecureBackchannel,
		RateLimit:                         rateLimit,
		RedisAddress:                      getenv("REDIS_ADDRESS", "redis-master.team-04.svc.cluster.local:6379"),
		RedisPassword:                     os.Getenv("REDIS_PASSWORD"),
	}, nil
}

func (c Config) Addr() string {
	return fmt.Sprintf(":%s", c.Port)
}

func (c Config) ManagementAddr() string { return fmt.Sprintf(":%s", c.ManagementPort) }

func (c Config) RedirectURL() string {
	return strings.TrimRight(c.GatewayBaseURL, "/") + "/signin-oidc"
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getenvBool(key string, fallback bool) (bool, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean: %w", key, err)
	}
	return parsed, nil
}
