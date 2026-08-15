package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	Port                              string
	ManagementPort                    string
	ClickHouseURL                     string
	ClickHouseDatabase                string
	ClickHouseUser                    string
	ClickHousePassword                string
	OIDCIssuerURL                     string
	OIDCAudience                      string
	OIDCBackchannelInsecureSkipVerify bool
}

func Load() (Config, error) {
	insecureBackchannel, err := getenvBool("OIDC_BACKCHANNEL_INSECURE_SKIP_VERIFY", false)
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		Port:                              getenv("PORT", "8080"),
		ManagementPort:                    getenv("MANAGEMENT_PORT", "8081"),
		ClickHouseURL:                     getenv("CLICKHOUSE_URL", "http://localhost:8123"),
		ClickHouseDatabase:                getenv("CLICKHOUSE_DATABASE", "team_04"),
		ClickHouseUser:                    getenv("CLICKHOUSE_USER", "default"),
		ClickHousePassword:                os.Getenv("CLICKHOUSE_PASSWORD"),
		OIDCIssuerURL:                     getenv("OIDC_ISSUER_URL", "https://keycloak.34.116.253.250.nip.io/realms/team-04"),
		OIDCAudience:                      getenv("OIDC_AUDIENCE", "account"),
		OIDCBackchannelInsecureSkipVerify: insecureBackchannel,
	}
	if cfg.ClickHouseURL == "" {
		return Config{}, fmt.Errorf("CLICKHOUSE_URL is required")
	}
	if cfg.ClickHouseDatabase == "" {
		return Config{}, fmt.Errorf("CLICKHOUSE_DATABASE is required")
	}
	return cfg, nil
}

func (c Config) Addr() string { return fmt.Sprintf(":%s", c.Port) }

func (c Config) ManagementAddr() string { return fmt.Sprintf(":%s", c.ManagementPort) }

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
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
