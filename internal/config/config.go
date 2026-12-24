// Package config reads the API's settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
)

type Config struct {
	DatabaseURL string
	Port        string
	LogLevel    slog.Level
	// Nominatim server for address search, and the User-Agent to send it.
	// The public server's policy asks that it name your application.
	GeocoderURL       string
	GeocoderUserAgent string
}

func Load() (Config, error) {
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		Port:        getenv("PORT", "8080"),

		GeocoderURL:       getenv("GEOCODER_URL", "https://nominatim.openstreetmap.org"),
		GeocoderUserAgent: getenv("GEOCODER_USER_AGENT", "pet-donations-api/0.1"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if err := cfg.LogLevel.UnmarshalText([]byte(getenv("LOG_LEVEL", "info"))); err != nil {
		return Config{}, fmt.Errorf("LOG_LEVEL: %w", err)
	}
	return cfg, nil
}

func (c Config) Addr() string { return ":" + c.Port }

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
