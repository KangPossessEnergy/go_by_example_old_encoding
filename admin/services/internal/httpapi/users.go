package httpapi

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"example.com/admin/services/internal/modules/users"
	"github.com/gin-gonic/gin"
)

func integerParam(q url.Values, key string, fallback int) (int, error) {
	if !q.Has(key) {
		return fallback, nil
	}
	n, err := strconv.Atoi(q.Get(key))
	if err != nil {
		return 0, fmt.Errorf("%w：%s 应为整数", users.ErrInvalid, key)
	}
	return n, nil
}

func (a API) listUsers(c *gin.Context) {
	q := c.Request.URL.Query()
	page, err := integerParam(q, "page", 1)
	if err != nil {
		fail(c, err)
		return
	}
	size, err := integerParam(q, "pageSize", 10)
	if err != nil {
		fail(c, err)
		return
	}
	result, err := a.users.List(c.Request.Context(), q.Get("q"), q.Get("status"), page, size)
	if err != nil {
		fail(c, err)
		return
	}
	data(c, http.StatusOK, result)
}

func (a API) createUser(c *gin.Context) {
	var input users.CreateInput
	if !readJSON(c, &input) {
		return
	}
	user, err := a.users.Create(c.Request.Context(), input)
	if err != nil {
		fail(c, err)
		return
	}
	data(c, http.StatusCreated, user)
}

func userID(c *gin.Context) (int64, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, fmt.Errorf("%w：用户 ID 应为正整数", users.ErrInvalid)
	}
	return id, nil
}

func (a API) updateUser(c *gin.Context) {
	id, err := userID(c)
	if err != nil {
		fail(c, err)
		return
	}
	var input users.UpdateInput
	if !readJSON(c, &input) {
		return
	}
	user, err := a.users.Update(c.Request.Context(), actor(c).ID, id, input)
	if err != nil {
		fail(c, err)
		return
	}
	data(c, http.StatusOK, user)
}

func (a API) deleteUser(c *gin.Context) {
	id, err := userID(c)
	if err == nil {
		err = a.users.Delete(c.Request.Context(), actor(c).ID, id)
	}
	if err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
