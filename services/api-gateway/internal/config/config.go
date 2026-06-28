package config

import (
	"fmt"
	"os"
)

type Config struct {
	Port string
}

func Load() (Config, error) {
	return Config{
		Port: getenv("PORT", "8080"),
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
