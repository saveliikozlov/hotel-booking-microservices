package config

import (
	"fmt"
	"os"
)

type Config struct {
	Port              string
	HotelServiceURL   string
	BookingServiceURL string
	OIDCIssuerURL     string
	OIDCAudience      string
}

func Load() (Config, error) {
	return Config{
		Port:              getenv("PORT", "8080"),
		HotelServiceURL:   getenv("HOTEL_SERVICE_URL", "http://hotel-service.team-04.svc.cluster.local"),
		BookingServiceURL: getenv("BOOKING_SERVICE_URL", "http://booking-service.team-04.svc.cluster.local"),
		OIDCIssuerURL:     getenv("OIDC_ISSUER_URL", "https://keycloak.34.116.253.250.nip.io/realms/team-04"),
		OIDCAudience:      getenv("OIDC_AUDIENCE", "shop-web"),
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
