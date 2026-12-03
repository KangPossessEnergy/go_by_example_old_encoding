package httpapi_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/http"
	"os"
	"testing"
	"time"

	driver "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"example.com/admin/services/internal/httpapi"
	"example.com/admin/services/internal/modules/auth"
	"example.com/admin/services/internal/modules/users"
	"example.com/admin/services/internal/platform/mysql"
	"example.com/admin/services/internal/platform/rediscache"
)

type integrationEnv struct {
	db    *gorm.DB
	cache *redis.Client
	name  string
	dsn   string
}

// Each test owns its schema and session namespace, including parallel test runs.
func setup(t *testing.T) *integrationEnv {
	t.Helper()
	dsn, addr := os.Getenv("ADMIN_TEST_MYSQL_DSN"), os.Getenv("ADMIN_TEST_REDIS_ADDR")
	if dsn == "" && addr == "" {
		t.Skip("set ADMIN_TEST_MYSQL_DSN and ADMIN_TEST_REDIS_ADDR for the real MySQL/Redis integration tests")
	}
	if dsn == "" || addr == "" {
		t.Fatal("both ADMIN_TEST_MYSQL_DSN and ADMIN_TEST_REDIS_ADDR are required")
	}
	cfg, err := driver.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.DBName = ""
	management, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { management.Close() })
	var suffix [10]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatal(err)
	}
	name := "admin_test_" + hex.EncodeToString(suffix[:])
	if _, err := management.ExecContext(t.Context(), "CREATE DATABASE "+name+" CHARACTER SET utf8mb4"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := management.ExecContext(ctx, "DROP DATABASE "+name); err != nil {
			t.Errorf("clean test database: %v", err)
		}
	})
	cfg.DBName = name
	cfg.MultiStatements = true
	env := &integrationEnv{name: name, dsn: cfg.FormatDSN()}
	env.db, err = mysql.Open(t.Context(), env.dsn)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := env.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	schema, err := os.ReadFile("../../migrations/001_users.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.ExecContext(t.Context(), string(schema)); err != nil {
		t.Fatal(err)
	}
	env.cache, err = rediscache.Open(t.Context(), addr, os.Getenv("ADMIN_TEST_REDIS_PASSWORD"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		defer env.cache.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		it := env.cache.Scan(ctx, 0, name+":session:*", 100).Iterator()
		var keys []string
		for it.Next(ctx) {
			keys = append(keys, it.Val())
		}
		if err := it.Err(); err != nil {
			t.Error(err)
			return
		}
		if len(keys) > 0 {
			if err := env.cache.Del(ctx, keys...).Err(); err != nil {
				t.Error(err)
			}
		}
	})
	return env
}

func (e *integrationEnv) router(t *testing.T) http.Handler {
	t.Helper()
	svc := users.New(e.db)
	if err := svc.Bootstrap(t.Context(), "admin", "test-admin-pass"); err != nil {
		t.Fatal(err)
	}
	return httpapi.New(auth.New(svc, e.cache, e.name), svc)
}
