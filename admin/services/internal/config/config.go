package config

import "os"

type Config struct {
	Addr, AdminUsername, AdminPassword    string
	MySQLDSN                              string
	RedisAddr, RedisPassword, RedisPrefix string
}

func Load() Config {
	return Config{
		Addr:          envOr("ADMIN_ADDR", "127.0.0.1:8088"),
		AdminUsername: envOr("ADMIN_USERNAME", "admin"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
		MySQLDSN:      os.Getenv("ADMIN_MYSQL_DSN"),
		RedisAddr:     envOr("ADMIN_REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword: os.Getenv("ADMIN_REDIS_PASSWORD"),
		RedisPrefix:   envOr("ADMIN_REDIS_PREFIX", "admin"),
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
