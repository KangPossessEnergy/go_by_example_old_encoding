package httpapi

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"example.com/admin/services/internal/modules/users"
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

func (a API) listUsers(w http.ResponseWriter, r *http.Request, _ users.User) {
	q := r.URL.Query()
	page, err := integerParam(q, "page", 1)
	if err != nil {
		fail(w, err)
		return
	}
	size, err := integerParam(q, "pageSize", 10)
	if err != nil {
		fail(w, err)
		return
	}
	result, err := a.users.List(r.Context(), q.Get("q"), q.Get("status"), page, size)
	if err != nil {
		fail(w, err)
		return
	}
	data(w, http.StatusOK, result)
}

func (a API) createUser(w http.ResponseWriter, r *http.Request, _ users.User) {
	var input users.CreateInput
	if !readJSON(w, r, &input) {
		return
	}
	user, err := a.users.Create(r.Context(), input)
	if err != nil {
		fail(w, err)
		return
	}
	data(w, http.StatusCreated, user)
}

func userID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, fmt.Errorf("%w：用户 ID 应为正整数", users.ErrInvalid)
	}
	return id, nil
}

func (a API) updateUser(w http.ResponseWriter, r *http.Request, actor users.User) {
	id, err := userID(r)
	if err != nil {
		fail(w, err)
		return
	}
	var input users.UpdateInput
	if !readJSON(w, r, &input) {
		return
	}
	user, err := a.users.Update(r.Context(), actor.ID, id, input)
	if err != nil {
		fail(w, err)
		return
	}
	data(w, http.StatusOK, user)
}

func (a API) deleteUser(w http.ResponseWriter, r *http.Request, actor users.User) {
	id, err := userID(r)
	if err == nil {
		err = a.users.Delete(r.Context(), actor.ID, id)
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
