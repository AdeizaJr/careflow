package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Port                 string
	Env                  string
	AppOrigin            string
	DatabaseURL          string
	MigrationDatabaseURL string
	CookieSecure         bool
	SessionTTL           time.Duration
}

func Load() (Config, error) {
	ttlHours, err := strconv.Atoi(getEnv("SESSION_TTL_HOURS", "168"))
	if err != nil || ttlHours <= 0 {
		return Config{}, fmt.Errorf("invalid SESSION_TTL_HOURS")
	}

	cookieSecure, err := strconv.ParseBool(getEnv("COOKIE_SECURE", "false"))
	if err != nil {
		return Config{}, fmt.Errorf("invalid COOKIE_SECURE")
	}

	cfg := Config{
		Port:                 getEnv("PORT", "8080"),
		Env:                  getEnv("ENV", "development"),
		AppOrigin:            getEnv("APP_ORIGIN", "http://localhost:5173"),
		DatabaseURL:          getEnv("DATABASE_URL", "postgres://app_user:hospital_dev_app_pw@localhost:5432/hospital_app?sslmode=disable"),
		MigrationDatabaseURL: getEnv("MIGRATION_DATABASE_URL", "postgres://hospital_owner:hospital_dev_owner_pw@localhost:5432/hospital_app?sslmode=disable"),
		CookieSecure:         cookieSecure,
		SessionTTL:           time.Duration(ttlHours) * time.Hour,
	}

	if cfg.Env == "production" && !cfg.CookieSecure {
		return Config{}, fmt.Errorf("COOKIE_SECURE must be true in production")
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
