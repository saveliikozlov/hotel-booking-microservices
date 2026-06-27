package config

import (
	"fmt"
	"os"
)

type Config struct {
	Port               string
	ClickHouseURL      string
	ClickHouseDatabase string
	ClickHouseUser     string
	ClickHousePassword string
}

func Load() (Config, error) {
	cfg := Config{
		Port:               getenv("PORT", "8080"),
		ClickHouseURL:      getenv("CLICKHOUSE_URL", "http://localhost:8123"),
		ClickHouseDatabase: getenv("CLICKHOUSE_DATABASE", "team_04"),
		ClickHouseUser:     getenv("CLICKHOUSE_USER", "default"),
		ClickHousePassword: os.Getenv("CLICKHOUSE_PASSWORD"),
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

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
