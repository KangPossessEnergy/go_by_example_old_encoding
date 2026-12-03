package config

import "os"

type Config struct {
	Addr, DBPath, AdminUsername, AdminPassword string
}

func Load() Config {
	return Config{
		Addr:          envOr("ADMIN_ADDR", "127.0.0.1:8088"),
		DBPath:        envOr("ADMIN_DB", "data/admin.db"),
		AdminUsername: envOr("ADMIN_USERNAME", "admin"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
