// Package config reads the API's settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"

	"github.com/leoopez/brocoli-and-ciruela/internal/demo"
)

type Config struct {
	DatabaseURL string
	Port        string
	LogLevel    slog.Level
	// LogPayloads logs request and response bodies, secrets removed, up to
	// LogPayloadMaxBytes each.
	LogPayloads        bool
	LogPayloadMaxBytes int
	// Nominatim server for address search, and the User-Agent to send it.
	// The public server's policy asks that it name your application.
	GeocoderURL       string
	GeocoderUserAgent string
	// PhotoDir is the folder item photos are kept in.
	PhotoDir string
	// DemoUsers is how many made-up owners to keep in DemoArea, added at
	// startup if missing. 0, the default, adds none: never set it in production.
	DemoUsers int
	DemoArea  string
}

func Load() (Config, error) {
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		Port:        getenv("PORT", "8080"),

		GeocoderURL:       getenv("GEOCODER_URL", "https://nominatim.openstreetmap.org"),
		GeocoderUserAgent: getenv("GEOCODER_USER_AGENT", "pet-donations-api/0.1"),

		PhotoDir: getenv("PHOTO_DIR", "data/photos"),

		DemoArea: getenv("DEMO_AREA", "mexico-city"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	var err error
	if err = cfg.LogLevel.UnmarshalText([]byte(getenv("LOG_LEVEL", "info"))); err != nil {
		return Config{}, fmt.Errorf("LOG_LEVEL: %w", err)
	}
	if cfg.LogPayloads, err = strconv.ParseBool(getenv("LOG_PAYLOADS", "true")); err != nil {
		return Config{}, fmt.Errorf("LOG_PAYLOADS: %w", err)
	}
	if cfg.LogPayloadMaxBytes, err = strconv.Atoi(getenv("LOG_PAYLOAD_MAX_BYTES", "4096")); err != nil || cfg.LogPayloadMaxBytes < 1 {
		return Config{}, fmt.Errorf("LOG_PAYLOAD_MAX_BYTES must be a positive number")
	}
	if cfg.DemoUsers, err = strconv.Atoi(getenv("DEMO_USERS", "0")); err != nil || cfg.DemoUsers < 0 || cfg.DemoUsers > 10_000 {
		return Config{}, fmt.Errorf("DEMO_USERS must be a number from 0 to 10000")
	}
	if _, ok := demo.Areas[cfg.DemoArea]; !ok {
		return Config{}, fmt.Errorf("DEMO_AREA %q is not one of the demo areas", cfg.DemoArea)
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
