// Package config loads runtime configuration from environment variables.
package config

import (
	"os"
	"time"
)

type Config struct {
	Env             string // dev | prod
	Addr            string // HTTP listen address
	DatabaseURL     string
	AutoMigrate     bool // apply pending migrations when the server starts
	ShutdownTimeout time.Duration
}

func Load() Config {
	return Config{
		Env:             env("APP_ENV", "dev"),
		Addr:            env("APP_ADDR", ":8080"),
		DatabaseURL:     env("DATABASE_URL", "postgres://mcq:mcq@localhost:5432/mcq?sslmode=disable"),
		AutoMigrate:     env("AUTO_MIGRATE", "1") == "1",
		ShutdownTimeout: 10 * time.Second,
	}
}

func (c Config) IsDev() bool { return c.Env == "dev" }

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}
