package httpapi_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"example.com/admin/services/internal/httpapi"
	"example.com/admin/services/internal/modules/auth"
	"example.com/admin/services/internal/modules/users"
	"example.com/admin/services/internal/platform/sqlite"
)

const loginBody = `{"username":"admin","password":"test-admin-pass"}`

func setup(t *testing.T) (http.Handler, *sql.DB) {
	t.Helper()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	service := users.New(db)
	if err := service.Bootstrap(context.Background(), "admin", "test-admin-pass"); err != nil {
		t.Fatal(err)
	}
	return httpapi.New(auth.New(db), service), db
}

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
	h, _ := setup(t)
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
	h, db := setup(t)
	login := func() *http.Cookie {
		return request(t, h, "POST", "/api/auth/login", loginBody, nil, 200).Result().Cookies()[0]
	}
	first, other := login(), login()
	admin := unpack[users.User](t, request(t, h, "GET", "/api/auth/me", "", first, 200))
	request(t, h, "POST", "/api/auth/logout", "", first, 204)
	request(t, h, "GET", "/api/auth/me", "", first, 401)
	request(t, h, "GET", "/api/auth/me", "", other, 200)
	if _, err := db.Exec("UPDATE sessions SET expires_at=0"); err != nil {
		t.Fatal(err)
	}
	request(t, h, "GET", "/api/auth/me", "", other, 401)

	first, other = login(), login()
	request(t, h, "PATCH", "/api/users/"+strconv.FormatInt(admin.ID, 10), `{"password":"new-admin-pass"}`, first, 200)
	request(t, h, "GET", "/api/users", "", first, 401)
	request(t, h, "GET", "/api/users", "", other, 401)
	request(t, h, "POST", "/api/auth/login", loginBody, nil, 401)
	if err := users.New(db).Bootstrap(context.Background(), "second", ""); err != nil {
		t.Fatalf("existing admin should survive restart without a password: %v", err)
	}
	request(t, h, "POST", "/api/auth/login", `{"username":"admin","password":"new-admin-pass"}`, nil, 200)
}
