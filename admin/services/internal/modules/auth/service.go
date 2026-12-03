package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"example.com/admin/services/internal/modules/users"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

const Lifetime = 8 * time.Hour

var (
	ErrCredentials = errors.New("用户名或密码错误")
	ErrSession     = errors.New("请重新登录")
)

type session struct {
	UserID  int64  `json:"userId"`
	Version uint64 `json:"version"`
}

type Service struct {
	users  *users.Service
	cache  *redis.Client
	prefix string
}

func New(userService *users.Service, cache *redis.Client, prefix string) *Service {
	return &Service{users: userService, cache: cache, prefix: prefix}
}

func (s *Service) key(token string) string {
	digest := sha256.Sum256([]byte(token))
	return s.prefix + ":session:" + hex.EncodeToString(digest[:])
}

func (s *Service) Login(ctx context.Context, username, password string) (users.User, string, error) {
	user, hash, version, err := s.users.AdminCredentials(ctx, strings.TrimSpace(username))
	if errors.Is(err, users.ErrNotFound) {
		return users.User{}, "", ErrCredentials
	}
	if err != nil {
		return users.User{}, "", err
	}
	if len(password) > 72 || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return users.User{}, "", ErrCredentials
	}

	// 校验密码期间若账号已改密或停用，不为旧凭据返回成功的登录响应。
	user, err = s.users.AdminForSession(ctx, user.ID, version)
	if errors.Is(err, users.ErrNotFound) {
		return users.User{}, "", ErrCredentials
	}
	if err != nil {
		return users.User{}, "", err
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return users.User{}, "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	value, err := json.Marshal(session{UserID: user.ID, Version: version})
	if err != nil {
		return users.User{}, "", err
	}
	if err := s.cache.Set(ctx, s.key(token), value, Lifetime).Err(); err != nil {
		return users.User{}, "", err
	}
	return user, token, nil
}

func (s *Service) Current(ctx context.Context, token string) (users.User, error) {
	value, err := s.cache.Get(ctx, s.key(token)).Bytes()
	if errors.Is(err, redis.Nil) {
		return users.User{}, ErrSession
	}
	if err != nil {
		return users.User{}, err
	}
	var record session
	if err := json.Unmarshal(value, &record); err != nil {
		return users.User{}, err
	}
	user, err := s.users.AdminForSession(ctx, record.UserID, record.Version)
	if errors.Is(err, users.ErrNotFound) {
		return users.User{}, ErrSession
	}
	return user, err
}

func (s *Service) Logout(ctx context.Context, token string) error {
	return s.cache.Del(ctx, s.key(token)).Err()
}
