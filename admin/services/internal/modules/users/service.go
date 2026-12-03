package users

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-sqlite3"
	"golang.org/x/crypto/bcrypt"
)

const Active = "active"
const Disabled = "disabled"

var (
	ErrInvalid   = errors.New("输入有误")
	ErrNotFound  = errors.New("用户不存在")
	ErrDuplicate = errors.New("用户名已存在")
	ErrSelf      = errors.New("不能禁用或删除当前管理员")
	usernameRE   = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,32}$`)
)

type User struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Status      string `json:"status"`
	CreatedAt   string `json:"createdAt"`
}

type CreateInput struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
	Status      string `json:"status"`
}

type UpdateInput struct {
	DisplayName *string `json:"displayName"`
	Password    *string `json:"password"`
	Status      *string `json:"status"`
}

type Page struct {
	Items []User `json:"items"`
	Total int    `json:"total"`
}

type Service struct{ db *sql.DB }

func New(db *sql.DB) *Service { return &Service{db: db} }

func (s *Service) Bootstrap(ctx context.Context, username, password string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE is_admin = 1)").Scan(&exists); err != nil || exists {
		return err
	}
	if password == "" {
		return errors.New("首次启动需要设置 ADMIN_PASSWORD")
	}
	input := CreateInput{Username: username, DisplayName: "管理员", Password: password, Status: Active}
	if _, err := insert(ctx, tx, input, true); err != nil {
		return err
	}
	return tx.Commit()
}

type executor interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

const publicColumns = "id, username, display_name, status, created_at"

type scanner interface{ Scan(...any) error }

func scanUser(row scanner) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.Status, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func validName(name string) bool {
	return name != "" && utf8.RuneCountInString(name) <= 64
}

func validStatus(status string) bool { return status == Active || status == Disabled }

func hashPassword(password string) (string, error) {
	if len(password) < 8 || len(password) > 72 {
		return "", fmt.Errorf("%w：密码长度应为 8 至 72 字节", ErrInvalid)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

func (s *Service) Create(ctx context.Context, input CreateInput) (User, error) {
	return insert(ctx, s.db, input, false)
}

func insert(ctx context.Context, db executor, input CreateInput, admin bool) (User, error) {
	input.Username = strings.TrimSpace(input.Username)
	input.DisplayName = strings.TrimSpace(input.DisplayName)
	if !usernameRE.MatchString(input.Username) {
		return User{}, fmt.Errorf("%w：用户名应为 3 至 32 位字母、数字、下划线、点或短横线", ErrInvalid)
	}
	if !validName(input.DisplayName) {
		return User{}, fmt.Errorf("%w：显示名称应为 1 至 64 个字符", ErrInvalid)
	}
	if input.Status == "" {
		input.Status = Active
	}
	if !validStatus(input.Status) {
		return User{}, fmt.Errorf("%w：用户状态无效", ErrInvalid)
	}
	hash, err := hashPassword(input.Password)
	if err != nil {
		return User{}, err
	}
	user, err := scanUser(db.QueryRowContext(ctx, `INSERT INTO users
		(username, display_name, password_hash, status, is_admin) VALUES (?, ?, ?, ?, ?) RETURNING `+publicColumns,
		input.Username, input.DisplayName, hash, input.Status, admin))
	var dbErr sqlite3.Error
	if errors.As(err, &dbErr) && dbErr.ExtendedCode == sqlite3.ErrConstraintUnique {
		return User{}, ErrDuplicate
	}
	return user, err
}

func (s *Service) List(ctx context.Context, search, status string, page, size int) (Page, error) {
	if page < 1 || page > 1000000 || size < 1 || size > 100 || (status != "" && !validStatus(status)) {
		return Page{}, fmt.Errorf("%w：分页参数或用户状态无效", ErrInvalid)
	}
	filter := ` FROM users WHERE (? = '' OR status = ?) AND
		(instr(lower(username), lower(?)) > 0 OR instr(lower(display_name), lower(?)) > 0)`
	search = strings.TrimSpace(search)
	args := []any{status, status, search, search}
	result := Page{Items: []User{}}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Page{}, err
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, "SELECT count(*)"+filter, args...).Scan(&result.Total); err != nil {
		return Page{}, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT "+publicColumns+filter+" ORDER BY id DESC LIMIT ? OFFSET ?", append(args, size, (page-1)*size)...)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return Page{}, err
		}
		result.Items = append(result.Items, user)
	}
	if err := rows.Err(); err != nil {
		return Page{}, err
	}
	return result, tx.Commit()
}

func (s *Service) Update(ctx context.Context, actor, id int64, input UpdateInput) (User, error) {
	if input.DisplayName == nil && input.Status == nil && input.Password == nil {
		return User{}, fmt.Errorf("%w：至少填写一个修改字段", ErrInvalid)
	}
	if input.DisplayName != nil {
		*input.DisplayName = strings.TrimSpace(*input.DisplayName)
		if !validName(*input.DisplayName) {
			return User{}, fmt.Errorf("%w：显示名称应为 1 至 64 个字符", ErrInvalid)
		}
	}
	if input.Status != nil {
		if !validStatus(*input.Status) {
			return User{}, fmt.Errorf("%w：用户状态无效", ErrInvalid)
		}
		if actor == id && *input.Status == Disabled {
			return User{}, ErrSelf
		}
	}
	var hash *string
	if input.Password != nil {
		h, err := hashPassword(*input.Password)
		if err != nil {
			return User{}, err
		}
		hash = &h
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	user, err := scanUser(tx.QueryRowContext(ctx, `UPDATE users SET display_name=coalesce(?, display_name),
		status=coalesce(?, status), password_hash=coalesce(?, password_hash) WHERE id=? RETURNING `+publicColumns,
		input.DisplayName, input.Status, hash, id))
	if err != nil {
		return User{}, err
	}
	if hash != nil || user.Status == Disabled {
		if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", id); err != nil {
			return User{}, err
		}
	}
	return user, tx.Commit()
}

func (s *Service) Delete(ctx context.Context, actor, id int64) error {
	if actor == id {
		return ErrSelf
	}
	result, err := s.db.ExecContext(ctx, "DELETE FROM users WHERE id = ?", id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrNotFound
	}
	return err
}
