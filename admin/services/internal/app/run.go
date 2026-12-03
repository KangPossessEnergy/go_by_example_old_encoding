package app

import (
	"context"
	"log"
	"net/http"
	"time"

	"example.com/admin/services/internal/config"
	"example.com/admin/services/internal/httpapi"
	"example.com/admin/services/internal/modules/auth"
	"example.com/admin/services/internal/modules/users"
	"example.com/admin/services/internal/platform/sqlite"
)

func Run(cfg config.Config) error {
	db, err := sqlite.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer db.Close()
	userService := users.New(db)
	if err := userService.Bootstrap(context.Background(), cfg.AdminUsername, cfg.AdminPassword); err != nil {
		return err
	}
	server := &http.Server{
		Addr: cfg.Addr, Handler: httpapi.New(auth.New(db), userService),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: time.Minute,
	}
	log.Printf("后台服务监听 %s", cfg.Addr)
	return server.ListenAndServe()
}
