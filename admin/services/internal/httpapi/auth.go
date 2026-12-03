package httpapi

import (
	"net/http"

	"example.com/admin/services/internal/modules/auth"
	"example.com/admin/services/internal/modules/users"
	"github.com/gin-gonic/gin"
)

const cookieName = "admin_session"
const actorKey = "adminUser"

func setSession(c *gin.Context, token string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   c.Request.TLS != nil,
		SameSite: http.SameSiteStrictMode,
	})
}

func (a API) login(c *gin.Context) {
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !readJSON(c, &input) {
		return
	}
	user, token, err := a.auth.Login(c.Request.Context(), input.Username, input.Password)
	if err != nil {
		fail(c, err)
		return
	}
	setSession(c, token, int(auth.Lifetime.Seconds()))
	data(c, http.StatusOK, user)
}

func (a API) requireAdmin(c *gin.Context) {
	cookie, err := c.Request.Cookie(cookieName)
	if err != nil {
		fail(c, auth.ErrSession)
		return
	}
	user, err := a.auth.Current(c.Request.Context(), cookie.Value)
	if err != nil {
		fail(c, err)
		return
	}
	c.Set(actorKey, user)
	c.Next()
}

func actor(c *gin.Context) users.User {
	return c.MustGet(actorKey).(users.User)
}

func (a API) me(c *gin.Context) {
	data(c, http.StatusOK, actor(c))
}

func (a API) logout(c *gin.Context) {
	if cookie, err := c.Request.Cookie(cookieName); err == nil {
		if err := a.auth.Logout(c.Request.Context(), cookie.Value); err != nil {
			fail(c, err)
			return
		}
	}
	setSession(c, "", -1)
	c.Status(http.StatusNoContent)
}
