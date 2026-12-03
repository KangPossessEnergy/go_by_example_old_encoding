package httpapi_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/admin/services/internal/httpapi"
	"example.com/admin/services/internal/modules/auth"
	"example.com/admin/services/internal/modules/users"
)

const loginBody = `{"username":"admin","password":"test-admin-pass"}`

func request(t *testing.T, h http.Handler, method, path, body string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != status {
		t.Fatalf("%s %s returned %d; want %d: %s", method, path, res.Code, status, res.Body.String())
	}
	return res
}

func unpack[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var payload struct{ Data T }
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	return payload.Data
}

func TestUserManagement(t *testing.T) {
	h := setup(t).router(t)
	request(t, h, "GET", "/api/users", "", nil, 401)
	login := request(t, h, "POST", "/api/auth/login", loginBody, nil, 200)
	admin := unpack[users.User](t, login)
	cookie := login.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge <= 0 {
		t.Fatalf("invalid session cookie attributes: %v", cookie)
	}
	body := `{"username":"reader","displayName":"小读者","password":"reader-pass","status":"active"}`
	create := request(t, h, "POST", "/api/users", body, cookie, 201)
	user := unpack[users.User](t, create)
	if user.Username != "reader" || user.Status != users.Active || user.CreatedAt == "" {
		t.Fatalf("invalid user: %+v", user)
	}
	request(t, h, "POST", "/api/users", strings.Replace(body, "reader", "READER", 1), cookie, 409)
	request(t, h, "POST", "/api/auth/login", `{"username":"reader","password":"reader-pass"}`, nil, 401)
	request(t, h, "POST", "/api/users", strings.Replace(body, "reader-pass", "short", 1), cookie, 400)
	request(t, h, "GET", "/api/users?page=wrong", "", cookie, 400)

	literal := unpack[users.Page](t, request(t, h, "GET", "/api/users?q=%25", "", cookie, 200))
	if literal.Total != 0 || literal.Items == nil {
		t.Fatalf("literal percent search: %+v", literal)
	}

	path := "/api/users/" + strconv.FormatInt(user.ID, 10)
	request(t, h, "PATCH", path, `{"status":"disabled","displayName":"Reader Name"}`, cookie, 200)
	list := request(t, h, "GET", "/api/users?q=Nam&status=disabled&pageSize=1", "", cookie, 200)
	page := unpack[users.Page](t, list)
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != user.ID {
		t.Fatalf("unexpected filtered page: %+v", page)
	}
	empty := unpack[users.Page](t, request(t, h, "GET", "/api/users?q=Nam&page=2&pageSize=1", "", cookie, 200))
	if empty.Total != 1 || empty.Items == nil || len(empty.Items) != 0 {
		t.Fatalf("unexpected empty page: %+v", empty)
	}
	self := "/api/users/" + strconv.FormatInt(admin.ID, 10)
	request(t, h, "DELETE", self, "", cookie, 409)
	request(t, h, "PATCH", self, `{"status":"disabled"}`, cookie, 409)
	request(t, h, "DELETE", path, "", cookie, 204)
	request(t, h, "DELETE", path, "", cookie, 404)
	next := unpack[users.User](t, request(t, h, "POST", "/api/users", body, cookie, 201))
	if next.ID == user.ID {
		t.Fatal("deleted ID reused")
	}
}

func TestSessionLifecycle(t *testing.T) {
	env := setup(t)
	h := env.router(t)
	login := func() *http.Cookie {
		return request(t, h, "POST", "/api/auth/login", loginBody, nil, 200).Result().Cookies()[0]
	}
	first, other := login(), login()
	admin := unpack[users.User](t, request(t, h, "GET", "/api/auth/me", "", first, 200))
	request(t, h, "POST", "/api/auth/logout", "", first, 204)
	request(t, h, "GET", "/api/auth/me", "", first, 401)
	request(t, h, "GET", "/api/auth/me", "", other, 200)
	key := fmt.Sprintf("%s:session:%x", env.name, sha256.Sum256([]byte(other.Value)))
	ttl, err := env.cache.TTL(t.Context(), key).Result()
	if err != nil || ttl < auth.Lifetime-time.Minute || ttl > auth.Lifetime {
		t.Fatalf("session TTL=%s, err=%v", ttl, err)
	}
	if err := env.cache.PExpireAt(t.Context(), key, time.Unix(1, 0)).Err(); err != nil {
		t.Fatal(err)
	}
	request(t, h, "GET", "/api/auth/me", "", other, 401)

	first, other = login(), login()
	request(t, h, "PATCH", "/api/users/"+strconv.FormatInt(admin.ID, 10), `{"password":"new-admin-pass"}`, first, 200)
	request(t, h, "GET", "/api/users", "", first, 401)
	request(t, h, "GET", "/api/users", "", other, 401)
	request(t, h, "POST", "/api/auth/login", loginBody, nil, 401)
	if err := users.New(env.db).Bootstrap(context.Background(), "second", ""); err != nil {
		t.Fatalf("existing admin should survive restart without a password: %v", err)
	}
	request(t, h, "POST", "/api/auth/login", `{"username":"admin","password":"new-admin-pass"}`, nil, 200)
}

func TestHTTPBoundary(t *testing.T) {
	h := httpapi.New(nil, nil)
	request(t, h, "GET", "/api/users", "", nil, 401)
	request(t, h, "GET", "/api/auth/me", "", nil, 401)
	request(t, h, "POST", "/api/auth/logout", "", nil, 204)
	request(t, h, "POST", "/api/auth/login", "{", nil, 400)
	request(t, h, "POST", "/api/auth/login", "", nil, 415)
}
