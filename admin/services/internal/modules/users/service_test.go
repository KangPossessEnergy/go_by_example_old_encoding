package users_test

import (
	"context"
	"path/filepath"
	"testing"

	"example.com/admin/services/internal/modules/auth"
	"example.com/admin/services/internal/modules/users"
	"example.com/admin/services/internal/platform/sqlite"
)

func TestBootstrapAfterRestart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "nested", "admin.db")
	db, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	service := users.New(db)
	if err := service.Bootstrap(ctx, "owner", ""); err == nil {
		t.Fatal("missing password on first start")
	}
	if err := service.Bootstrap(ctx, "owner", "initial-test-pass"); err != nil {
		t.Fatal(err)
	}
	user, err := service.Create(ctx, users.CreateInput{Username: "reader", DisplayName: "读者", Password: "reader-pass"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	service = users.New(reopened)
	if err := service.Bootstrap(ctx, "someone-else", "replacement-pass"); err != nil {
		t.Fatal(err)
	}
	page, err := service.List(ctx, "", "", 1, 10)
	if err != nil || page.Total != 2 || len(page.Items) != 2 || page.Items[0] != user {
		t.Fatalf("users after restart: %+v, err=%v", page, err)
	}
	if _, _, err := auth.New(reopened).Login(ctx, "owner", "initial-test-pass"); err != nil {
		t.Fatalf("original administrator should still be able to log in: %v", err)
	}
}
