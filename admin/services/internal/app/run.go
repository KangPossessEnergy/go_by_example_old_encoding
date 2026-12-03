package app

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/admin/services/internal/config"
	"example.com/admin/services/internal/httpapi"
	"example.com/admin/services/internal/modules/auth"
	"example.com/admin/services/internal/modules/users"
	"example.com/admin/services/internal/platform/mysql"
	"example.com/admin/services/internal/platform/rediscache"
	"github.com/gin-gonic/gin"
)

func Run(cfg config.Config) error {
	if cfg.MySQLDSN == "" {
		return errors.New("请设置 ADMIN_MYSQL_DSN")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	db, err := mysql.Open(startup, cfg.MySQLDSN)
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	cache, err := rediscache.Open(startup, cfg.RedisAddr, cfg.RedisPassword)
	if err != nil {
		return err
	}
	defer cache.Close()

	userService := users.New(db)
	if err := userService.Bootstrap(startup, cfg.AdminUsername, cfg.AdminPassword); err != nil {
		return err
	}
	cancel()
	gin.SetMode(gin.ReleaseMode)
	authService := auth.New(userService, cache, cfg.RedisPrefix)
	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           httpapi.New(authService, userService),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       time.Minute,
	}
	log.Printf("后台服务监听 %s", cfg.Addr)
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, finish := context.WithTimeout(context.Background(), 5*time.Second)
		defer finish()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			return err
		}
		return nil
	}
}
