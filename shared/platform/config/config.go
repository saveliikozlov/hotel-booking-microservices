package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type BookingConfig struct {
	Port                              string
	ManagementPort                    string
	DatabaseURL                       string
	OtelEndpoint                      string
	OIDCIssuerURL                     string
	OIDCAudience                      string
	OIDCBackchannelInsecureSkipVerify bool
	RabbitMQHost                      string
	RabbitMQPort                      string
	RabbitMQUser                      string
	RabbitMQPassword                  string
	RabbitMQVhost                     string
	KafkaBrokers                      []string
	KafkaRoomTopic                    string
	KafkaRoomGroup                    string
	KafkaGuestTopic                   string
	KafkaGuestGroup                   string
	KafkaClientID                     string
	GuestScoreServiceURL              string
}

type HotelConfig struct {
	Port             string
	ManagementPort   string
	DatabaseURL      string
	RabbitMQHost     string
	RabbitMQPort     string
	RabbitMQUser     string
	RabbitMQPassword string
	RabbitMQVhost    string
}

type GuestConfig struct {
	Port             string
	ManagementPort   string
	DatabaseURL      string
	RabbitMQHost     string
	RabbitMQPort     string
	RabbitMQUser     string
	RabbitMQPassword string
	RabbitMQVhost    string
}

type NotificationConfig struct {
	Port           string
	ManagementPort string
	OtelEndpoint   string

	RabbitMQHost           string
	RabbitMQPort           string
	RabbitMQUser           string
	RabbitMQPassword       string
	RabbitMQVhost          string
	NotificationMaxRetries int
}

func LoadBooking() (BookingConfig, error) {
	insecureBackchannel, err := getenvBool("OIDC_BACKCHANNEL_INSECURE_SKIP_VERIFY", false)
	if err != nil {
		return BookingConfig{}, err
	}
	cfg := BookingConfig{
		Port:                              getenv("PORT", "8080"),
		ManagementPort:                    getenv("MANAGEMENT_PORT", "8081"),
		DatabaseURL:                       os.Getenv("DATABASE_URL"),
		OtelEndpoint:                      os.Getenv("OTEL_ENDPOINT"),
		OIDCIssuerURL:                     getenv("OIDC_ISSUER_URL", "https://keycloak.34.116.253.250.nip.io/realms/team-04"),
		OIDCAudience:                      getenv("OIDC_AUDIENCE", "shop-web"),
		OIDCBackchannelInsecureSkipVerify: insecureBackchannel,
		RabbitMQHost:                      getenv("RABBITMQ_HOST", "localhost"),
		RabbitMQPort:                      getenv("RABBITMQ_PORT", "5672"),
		RabbitMQUser:                      getenv("RABBITMQ_USER", "guest"),
		RabbitMQPassword:                  getenv("RABBITMQ_PASSWORD", "guest"),
		RabbitMQVhost:                     getenv("RABBITMQ_VHOST", "/"),
		KafkaBrokers:                      splitAndTrim(os.Getenv("KAFKA_BROKERS")),
		KafkaRoomTopic:                    getenv("KAFKA_ROOM_TOPIC", "team-04.hotel.public.rooms"),
		KafkaRoomGroup:                    getenv("KAFKA_ROOM_GROUP", "team-04-booking-room-replica"),
		KafkaGuestTopic:                   getenv("KAFKA_GUEST_TOPIC", "team-04.guests.public.guests"),
		KafkaGuestGroup:                   getenv("KAFKA_GUEST_GROUP", "team-04-booking-guest-replica"),
		KafkaClientID:                     getenv("KAFKA_CLIENT_ID", "booking-service"),
		GuestScoreServiceURL:              getenv("GUEST_SCORE_SERVICE_URL", "http://guest-score-service.team-04.svc.cluster.local"),
	}
	if cfg.DatabaseURL == "" {
		return BookingConfig{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.OtelEndpoint == "" {
		return BookingConfig{}, fmt.Errorf("OTEL_ENDPOINT is required")
	}
	return cfg, nil
}

func LoadHotel() (HotelConfig, error) {
	cfg := HotelConfig{
		Port:             getenv("PORT", "8080"),
		ManagementPort:   getenv("MANAGEMENT_PORT", "8081"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		RabbitMQHost:     getenv("RABBITMQ_HOST", "localhost"),
		RabbitMQPort:     getenv("RABBITMQ_PORT", "5672"),
		RabbitMQUser:     getenv("RABBITMQ_USER", "guest"),
		RabbitMQPassword: getenv("RABBITMQ_PASSWORD", "guest"),
		RabbitMQVhost:    getenv("RABBITMQ_VHOST", "/"),
	}
	if cfg.DatabaseURL == "" {
		return HotelConfig{}, fmt.Errorf("DATABASE_URL is required")
	}
	return cfg, nil
}

func LoadGuest() (GuestConfig, error) {
	cfg := GuestConfig{
		Port:             getenv("PORT", "8080"),
		ManagementPort:   getenv("MANAGEMENT_PORT", "8081"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		RabbitMQHost:     getenv("RABBITMQ_HOST", "localhost"),
		RabbitMQPort:     getenv("RABBITMQ_PORT", "5672"),
		RabbitMQUser:     getenv("RABBITMQ_USER", "guest"),
		RabbitMQPassword: getenv("RABBITMQ_PASSWORD", "guest"),
		RabbitMQVhost:    getenv("RABBITMQ_VHOST", "/"),
	}
	if cfg.DatabaseURL == "" {
		return GuestConfig{}, fmt.Errorf("DATABASE_URL is required")
	}
	return cfg, nil
}

func LoadNotification() (NotificationConfig, error) {
	maxRetries, err := positiveIntEnv("NOTIFICATION_MAX_RETRIES", 3)
	if err != nil {
		return NotificationConfig{}, err
	}
	cfg := NotificationConfig{
		Port:                   getenv("PORT", "8080"),
		ManagementPort:         getenv("MANAGEMENT_PORT", "8081"),
		OtelEndpoint:           os.Getenv("OTEL_ENDPOINT"),
		NotificationMaxRetries: maxRetries,

		RabbitMQHost:     getenv("RABBITMQ_HOST", "localhost"),
		RabbitMQPort:     getenv("RABBITMQ_PORT", "5672"),
		RabbitMQUser:     getenv("RABBITMQ_USER", "guest"),
		RabbitMQPassword: getenv("RABBITMQ_PASSWORD", "guest"),
		RabbitMQVhost:    getenv("RABBITMQ_VHOST", "/"),
	}
	return cfg, nil
}

func (c BookingConfig) Addr() string      { return fmt.Sprintf(":%s", c.Port) }
func (c HotelConfig) Addr() string        { return fmt.Sprintf(":%s", c.Port) }
func (c GuestConfig) Addr() string        { return fmt.Sprintf(":%s", c.Port) }
func (c NotificationConfig) Addr() string { return fmt.Sprintf(":%s", c.Port) }

func (c BookingConfig) ManagementAddr() string      { return fmt.Sprintf(":%s", c.ManagementPort) }
func (c HotelConfig) ManagementAddr() string        { return fmt.Sprintf(":%s", c.ManagementPort) }
func (c GuestConfig) ManagementAddr() string        { return fmt.Sprintf(":%s", c.ManagementPort) }
func (c NotificationConfig) ManagementAddr() string { return fmt.Sprintf(":%s", c.ManagementPort) }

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

func splitAndTrim(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func positiveIntEnv(key string, fallback int) (int, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be a positive integer: %w", key, err)
	}
	if parsed < 1 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return parsed, nil
}
