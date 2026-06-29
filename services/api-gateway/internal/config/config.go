package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	Port                              string
	HotelServiceURL                   string
	BookingServiceURL                 string
	OIDCIssuerURL                     string
	OIDCAudience                      string
	OIDCBackchannelInsecureSkipVerify bool
}

func Load() (Config, error) {
	insecureBackchannel, err := getenvBool("OIDC_BACKCHANNEL_INSECURE_SKIP_VERIFY", false)
	if err != nil {
		return Config{}, err
	}

	return Config{
		Port:                              getenv("PORT", "8080"),
		HotelServiceURL:                   getenv("HOTEL_SERVICE_URL", "http://hotel-service.team-04.svc.cluster.local"),
		BookingServiceURL:                 getenv("BOOKING_SERVICE_URL", "http://booking-service.team-04.svc.cluster.local"),
		OIDCIssuerURL:                     getenv("OIDC_ISSUER_URL", "https://keycloak.34.116.253.250.nip.io/realms/team-04"),
		OIDCAudience:                      getenv("OIDC_AUDIENCE", "shop-web"),
		OIDCBackchannelInsecureSkipVerify: insecureBackchannel,
	}, nil
}

func (c Config) Addr() string {
	return fmt.Sprintf(":%s", c.Port)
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
