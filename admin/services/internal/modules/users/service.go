package users

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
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

type record struct {
	ID             int64
	Username       string
	DisplayName    string
	PasswordHash   string
	Status         string
	IsAdmin        bool
	SessionVersion uint64
	CreatedAt      time.Time
}

func (record) TableName() string { return "users" }

func (r record) public() User {
	return User{
		ID: r.ID, Username: r.Username, DisplayName: r.DisplayName,
		Status: r.Status, CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339),
	}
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

type Service struct{ db *gorm.DB }

func New(db *gorm.DB) *Service { return &Service{db: db} }

func (s *Service) adminExists(ctx context.Context) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&record{}).Where("is_admin = ?", true).Count(&count).Error
	return count > 0, err
}

func (s *Service) Bootstrap(ctx context.Context, username, password string) error {
	exists, err := s.adminExists(ctx)
	if err != nil || exists {
		return err
	}
	if password == "" {
		return errors.New("首次启动需要设置 ADMIN_PASSWORD")
	}
	input := CreateInput{Username: username, DisplayName: "管理员", Password: password, Status: Active}
	_, err = s.insert(ctx, input, true)
	// 并发启动时，唯一索引只允许一个实例创建管理员。
	if errors.Is(err, ErrDuplicate) {
		exists, checkErr := s.adminExists(ctx)
		if checkErr != nil || exists {
			return checkErr
		}
	}
	return err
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
	return s.insert(ctx, input, false)
}

func (s *Service) insert(ctx context.Context, input CreateInput, admin bool) (User, error) {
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
	row := record{
		Username: input.Username, DisplayName: input.DisplayName, PasswordHash: hash,
		Status: input.Status, IsAdmin: admin, SessionVersion: 1,
	}
	err = s.db.WithContext(ctx).Create(&row).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return User{}, ErrDuplicate
	}
	if err != nil {
		return User{}, err
	}
	return row.public(), nil
}

const publicColumns = "id, username, display_name, status, created_at"

func (s *Service) List(ctx context.Context, search, status string, page, size int) (Page, error) {
	if page < 1 || page > 1000000 || size < 1 || size > 100 || (status != "" && !validStatus(status)) {
		return Page{}, fmt.Errorf("%w：分页参数或用户状态无效", ErrInvalid)
	}
	result := Page{Items: []User{}}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query := tx.Model(&record{})
		if status != "" {
			query = query.Where("status = ?", status)
		}
		if q := strings.TrimSpace(search); q != "" {
			query = query.Where("(LOCATE(?, username) > 0 OR LOCATE(?, display_name) > 0)", q, q)
		}
		var count int64
		if err := query.Count(&count).Error; err != nil {
			return err
		}
		result.Total = int(count)
		var rows []record
		if err := query.Select(publicColumns).Order("id DESC").Limit(size).Offset((page - 1) * size).Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			result.Items = append(result.Items, row.public())
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return Page{}, err
	}
	return result, nil
}

func (s *Service) Update(ctx context.Context, actor, id int64, input UpdateInput) (User, error) {
	changes := make(map[string]any)
	if input.DisplayName != nil {
		name := strings.TrimSpace(*input.DisplayName)
		if !validName(name) {
			return User{}, fmt.Errorf("%w：显示名称应为 1 至 64 个字符", ErrInvalid)
		}
		changes["display_name"] = name
	}
	if input.Status != nil {
		if !validStatus(*input.Status) {
			return User{}, fmt.Errorf("%w：用户状态无效", ErrInvalid)
		}
		if *input.Status == Disabled {
			if actor == id {
				return User{}, ErrSelf
			}
			changes["session_version"] = gorm.Expr("session_version + 1")
		}
		changes["status"] = *input.Status
	}
	if input.Password != nil {
		hash, err := hashPassword(*input.Password)
		if err != nil {
			return User{}, err
		}
		changes["password_hash"] = hash
		changes["session_version"] = gorm.Expr("session_version + 1")
	}
	if len(changes) == 0 {
		return User{}, fmt.Errorf("%w：至少填写一个修改字段", ErrInvalid)
	}
	var updated record
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&record{}).Where("id = ?", id).Updates(changes).Error; err != nil {
			return err
		}
		return tx.Select(publicColumns).Take(&updated, id).Error
	})
	if err != nil {
		return User{}, lookupError(err)
	}
	return updated.public(), nil
}

func (s *Service) Delete(ctx context.Context, actor, id int64) error {
	if actor == id {
		return ErrSelf
	}
	result := s.db.WithContext(ctx).Delete(&record{}, id)
	if result.Error == nil && result.RowsAffected == 0 {
		return ErrNotFound
	}
	return result.Error
}

func lookupError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

func (s *Service) AdminCredentials(ctx context.Context, username string) (User, string, uint64, error) {
	var row record
	err := s.db.WithContext(ctx).Where("username = ? AND is_admin = ? AND status = ?",
		strings.TrimSpace(username), true, Active).Take(&row).Error
	if err != nil {
		return User{}, "", 0, lookupError(err)
	}
	return row.public(), row.PasswordHash, row.SessionVersion, nil
}

func (s *Service) AdminForSession(ctx context.Context, id int64, version uint64) (User, error) {
	var row record
	err := s.db.WithContext(ctx).Select(publicColumns).Where("id = ? AND is_admin = ? AND status = ? AND session_version = ?",
		id, true, Active, version).Take(&row).Error
	if err != nil {
		return User{}, lookupError(err)
	}
	return row.public(), nil
}
