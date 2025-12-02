package config

import (
	"os"
)

const (
	defaultPort     = "8080"
	defaultLogLevel = "info"
	defaultAPIKey   = "change-me"
)

// Config holds runtime configuration values.
type Config struct {
	Port     string
	LogLevel string
	APIKey   string
}

// Load gathers configuration values from the environment with sensible defaults.
func Load() *Config {
	return &Config{
		Port:     getEnv("PORT", defaultPort),
		LogLevel: getEnv("LOG_LEVEL", defaultLogLevel),
		APIKey:   getEnv("API_KEY", defaultAPIKey),
	}
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
