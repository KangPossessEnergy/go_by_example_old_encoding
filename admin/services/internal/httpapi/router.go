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
	"github.com/gin-gonic/gin"
)

type API struct {
	auth  *auth.Service
	users *users.Service
}

func New(authService *auth.Service, userService *users.Service) *gin.Engine {
	a := API{authService, userService}
	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.Use(gin.Recovery(), requestHeaders)

	api := router.Group("/api")
	api.POST("/auth/login", a.login)
	api.POST("/auth/logout", a.logout)
	protected := api.Group("", a.requireAdmin)
	protected.GET("/auth/me", a.me)
	protected.GET("/users", a.listUsers)
	protected.POST("/users", a.createUser)
	protected.PATCH("/users/:id", a.updateUser)
	protected.DELETE("/users/:id", a.deleteUser)
	return router
}

func requestHeaders(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	method := c.Request.Method
	if method != http.MethodGet && method != http.MethodHead && c.GetHeader("Sec-Fetch-Site") == "cross-site" {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "禁止跨站操作"})
		return
	}
	c.Next()
}

func readJSON(c *gin.Context, dst any) bool {
	kind, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if kind != "application/json" {
		c.AbortWithStatusJSON(http.StatusUnsupportedMediaType, gin.H{"error": "请发送 application/json"})
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 16384))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil || decoder.Decode(&struct{}{}) != io.EOF {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "请求 JSON 格式或字段有误"})
		return false
	}
	return true
}

func data(c *gin.Context, status int, v any) {
	c.JSON(status, gin.H{"data": v})
}

func fail(c *gin.Context, err error) {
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
	c.AbortWithStatusJSON(status, gin.H{"error": err.Error()})
}
