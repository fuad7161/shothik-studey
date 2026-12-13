// Package config loads runtime configuration from environment variables.
package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Env             string // dev | prod
	Addr            string // HTTP listen address
	DatabaseURL     string
	AutoMigrate     bool  // apply pending migrations when the server starts
	DBMaxConns      int32 // keep small on Supabase's free pooler
	ShutdownTimeout time.Duration
}

func Load() Config {
	addr := env("APP_ADDR", ":8080")
	if p := os.Getenv("PORT"); p != "" { // Render (and most hosts) pass the port this way
		addr = ":" + p
	}
	conns, err := strconv.Atoi(env("DB_MAX_CONNS", "10"))
	if err != nil || conns < 1 {
		conns = 10
	}
	return Config{
		Env:             env("APP_ENV", "dev"),
		Addr:            addr,
		DBMaxConns:      int32(conns),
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
