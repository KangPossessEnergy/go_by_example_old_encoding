package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"example.com/admin/services/internal/modules/users"
	"golang.org/x/crypto/bcrypt"
)

const Lifetime = 8 * time.Hour

var (
	ErrCredentials = errors.New("用户名或密码错误")
	ErrSession     = errors.New("请重新登录")
)

type Service struct{ db *sql.DB }

func New(db *sql.DB) *Service { return &Service{db: db} }

func (s *Service) Login(ctx context.Context, username, password string) (users.User, string, error) {
	var user users.User
	var hash string
	err := s.db.QueryRowContext(ctx, `SELECT id, username, display_name, status, created_at, password_hash
		FROM users WHERE username = ? AND is_admin = 1 AND status = 'active'`,
		strings.TrimSpace(username)).Scan(&user.ID, &user.Username, &user.DisplayName, &user.Status, &user.CreatedAt, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return users.User{}, "", ErrCredentials
	}
	if err != nil {
		return users.User{}, "", err
	}
	if len(password) > 72 || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return users.User{}, "", ErrCredentials
	}

	var bytes [32]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return users.User{}, "", err
	}
	token := base64.RawURLEncoding.EncodeToString(bytes[:])
	digest := sha256.Sum256([]byte(token))
	now := time.Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return users.User{}, "", err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", now.Unix()); err != nil {
		return users.User{}, "", err
	}
	// A parallel password reset may have revoked this credential during bcrypt verification.
	result, err := tx.ExecContext(ctx, `INSERT INTO sessions(token_hash, user_id, expires_at)
		SELECT ?, id, ? FROM users WHERE id = ? AND password_hash = ? AND is_admin = 1 AND status = 'active'`,
		digest[:], now.Add(Lifetime).Unix(), user.ID, hash)
	if err != nil {
		return users.User{}, "", err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return users.User{}, "", err
	}
	if count == 0 {
		return users.User{}, "", ErrCredentials
	}
	return user, token, tx.Commit()
}

func (s *Service) Current(ctx context.Context, token string) (users.User, error) {
	digest := sha256.Sum256([]byte(token))
	var user users.User
	err := s.db.QueryRowContext(ctx, `SELECT u.id, u.username, u.display_name, u.status, u.created_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ? AND u.status = 'active' AND u.is_admin = 1`,
		digest[:], time.Now().Unix()).Scan(&user.ID, &user.Username, &user.DisplayName, &user.Status, &user.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return users.User{}, ErrSession
	}
	return user, err
}

func (s *Service) Logout(ctx context.Context, token string) error {
	digest := sha256.Sum256([]byte(token))
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash = ?", digest[:])
	return err
}
