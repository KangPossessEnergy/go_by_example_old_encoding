package httpapi

import (
	"net/http"

	"example.com/admin/services/internal/modules/auth"
	"example.com/admin/services/internal/modules/users"
)

const cookieName = "admin_session"

func setSession(w http.ResponseWriter, r *http.Request, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode,
	})
}

func (a API) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	user, token, err := a.auth.Login(r.Context(), input.Username, input.Password)
	if err != nil {
		fail(w, err)
		return
	}
	setSession(w, r, token, int(auth.Lifetime.Seconds()))
	data(w, http.StatusOK, user)
}

type protectedHandler func(http.ResponseWriter, *http.Request, users.User)

func (a API) requireAdmin(next protectedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(cookieName)
		if err != nil {
			fail(w, auth.ErrSession)
			return
		}
		user, err := a.auth.Current(r.Context(), cookie.Value)
		if err != nil {
			fail(w, err)
			return
		}
		next(w, r, user)
	}
}

func (a API) me(w http.ResponseWriter, _ *http.Request, user users.User) {
	data(w, http.StatusOK, user)
}

func (a API) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		if err := a.auth.Logout(r.Context(), c.Value); err != nil {
			fail(w, err)
			return
		}
	}
	setSession(w, r, "", -1)
	w.WriteHeader(http.StatusNoContent)
}
