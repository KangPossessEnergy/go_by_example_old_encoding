package httpapi_test

import (
	"context"
	"fmt"
	"testing"

	"example.com/admin/services/internal/modules/auth"
	"example.com/admin/services/internal/modules/users"
	"example.com/admin/services/internal/platform/mysql"
)

func TestBootstrapAfterRestart(t *testing.T) {
	ctx := context.Background()
	env := setup(t)
	db := env.db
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
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := mysql.Open(ctx, env.dsn)
	if err != nil {
		t.Fatal(err)
	}
	newPool, err := reopened.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer newPool.Close()
	service = users.New(reopened)
	if err := service.Bootstrap(ctx, "someone-else", "replacement-pass"); err != nil {
		t.Fatal(err)
	}
	page, err := service.List(ctx, "", "", 1, 10)
	if err != nil || page.Total != 2 || len(page.Items) != 2 || page.Items[0] != user {
		t.Fatalf("users after restart: %+v, err=%v", page, err)
	}
	if _, _, err := auth.New(service, env.cache, env.name).Login(ctx, "owner", "initial-test-pass"); err != nil {
		t.Fatalf("original administrator should still be able to log in: %v", err)
	}
}

func TestConcurrentBootstrapCreatesOneAdmin(t *testing.T) {
	env := setup(t)
	svc := users.New(env.db)
	start := make(chan struct{})
	results := make(chan error, 4)
	for i := 0; i < cap(results); i++ {
		go func() {
			<-start
			results <- svc.Bootstrap(t.Context(), fmt.Sprintf("owner%d", i), "initial-test-pass")
		}()
	}
	close(start)
	for i := 0; i < cap(results); i++ {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	page, err := svc.List(t.Context(), "", "", 1, 10)
	if err != nil || page.Total != 1 {
		t.Fatalf("after concurrent startup: total=%d, err=%v", page.Total, err)
	}
}
