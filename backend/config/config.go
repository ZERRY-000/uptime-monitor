// Package config reads the settings shared by the api, scheduler and worker binaries.
package config

import (
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL string
	RedisURL    string
	Port        string // api only

	DiscordWebhookURL string // worker only; empty: no alerts. Secret, never log it
}

func Load() (*Config, error) {
	// load .env if present; variables already set in the environment win
	_ = godotenv.Load()

	cfg := &Config{
		DatabaseURL: getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5433/uptime?sslmode=disable"),
		RedisURL:    getEnv("REDIS_URL", "redis://localhost:6380/0"),
		Port:        getEnv("PORT", "1324"),

		DiscordWebhookURL: os.Getenv("DISCORD_WEBHOOK_URL"),
	}
	if p, err := strconv.Atoi(cfg.Port); err != nil || p < 1 || p > 65535 {
		return nil, fmt.Errorf("PORT: %q is not a port number", cfg.Port)
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
