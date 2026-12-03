package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"

	"example.com/admin/services/internal/modules/auth"
	"example.com/admin/services/internal/modules/users"
)

type API struct {
	auth  *auth.Service
	users *users.Service
}

func New(authService *auth.Service, userService *users.Service) http.Handler {
	a := API{authService, userService}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/login", a.login)
	mux.HandleFunc("GET /api/auth/me", a.requireAdmin(a.me))
	mux.HandleFunc("POST /api/auth/logout", a.logout)
	mux.HandleFunc("GET /api/users", a.requireAdmin(a.listUsers))
	mux.HandleFunc("POST /api/users", a.requireAdmin(a.createUser))
	mux.HandleFunc("PATCH /api/users/{id}", a.requireAdmin(a.updateUser))
	mux.HandleFunc("DELETE /api/users/{id}", a.requireAdmin(a.deleteUser))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "禁止跨站操作"})
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if kind != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "请发送 application/json"})
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil || decoder.Decode(&struct{}{}) != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求 JSON 格式或字段有误"})
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func data(w http.ResponseWriter, status int, v any) {
	writeJSON(w, status, map[string]any{"data": v})
}

func fail(w http.ResponseWriter, err error) {
	var status int
	switch {
	case errors.Is(err, auth.ErrCredentials), errors.Is(err, auth.ErrSession):
		status = http.StatusUnauthorized
	case errors.Is(err, users.ErrInvalid):
		status = http.StatusBadRequest
	case errors.Is(err, users.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, users.ErrDuplicate), errors.Is(err, users.ErrSelf):
		status = http.StatusConflict
	default:
		log.Printf("处理请求失败: %v", err)
		status = http.StatusInternalServerError
		err = errors.New("服务暂时不可用")
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
