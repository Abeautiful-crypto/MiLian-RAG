// Package service 承载业务编排。本文件是登录与身份查询。
package service

import (
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/milian/rag/api-go/internal/model"
	"github.com/milian/rag/api-go/internal/pkg/auth"
	"github.com/milian/rag/api-go/internal/pkg/jwtx"
)

// 登录相关错误（对前端统一成 401，不区分用户名/密码）。
var (
	ErrInvalidCredentials = errors.New("用户名或密码错误")
	ErrUserDisabled       = errors.New("账号已停用")
	ErrUserNotFound       = errors.New("用户不存在")
	ErrInvalidUsername    = errors.New("用户名需 3-32 位")
	ErrInvalidPassword    = errors.New("密码至少 6 位")
	ErrUsernameTaken      = errors.New("用户名已被占用")
)

// UserInfo 是返回给前端的用户信息。
type UserInfo struct {
	ID       uint64 `json:"id"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	DeptID   uint64 `json:"dept_id"`
	DeptName string `json:"dept_name"`
}

// LoginResult 是登录成功结果。
type LoginResult struct {
	Token     string   `json:"token"`
	ExpiresIn int64    `json:"expires_in"`
	User      UserInfo `json:"user"`
}

// AuthService 登录与身份。
type AuthService struct {
	db     *gorm.DB
	secret string
	expire time.Duration
}

// NewAuthService 构造。
func NewAuthService(db *gorm.DB, secret string, expire time.Duration) *AuthService {
	if expire <= 0 {
		expire = 2 * time.Hour
	}
	return &AuthService{db: db, secret: secret, expire: expire}
}

// Login 校验账号密码并签发 JWT。
func (s *AuthService) Login(username, password string) (*LoginResult, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return nil, ErrInvalidCredentials
	}
	var user model.User
	if err := s.db.Where("username = ?", username).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}
	if user.Status != 1 {
		return nil, ErrUserDisabled
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return nil, ErrInvalidCredentials
	}

	token, err := jwtx.Sign(s.secret, jwtx.Claims{
		UserID:   user.ID,
		UserName: user.DisplayName,
		Role:     user.Role,
		DeptID:   user.DeptID,
	}, s.expire)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	_ = s.db.Model(&model.User{}).Where("id = ?", user.ID).Update("last_login_at", now).Error

	info, _ := s.userInfo(user)
	return &LoginResult{Token: token, ExpiresIn: int64(s.expire.Seconds()), User: info}, nil
}

// Register 注册 C 端客户账号（role=customer），成功后直接返回登录态。
//
// 说明：客服 H5 改为需登录（FR-26），账号用于会话归属与转人工识别。
func (s *AuthService) Register(username, password, nickname string) (*LoginResult, error) {
	username = strings.TrimSpace(username)
	if length := len([]rune(username)); length < 3 || length > 32 {
		return nil, ErrInvalidUsername
	}
	if len([]rune(password)) < 6 {
		return nil, ErrInvalidPassword
	}
	if s.db == nil {
		return nil, errors.New("数据库未就绪")
	}

	var count int64
	if err := s.db.Model(&model.User{}).Where("username = ?", username).Count(&count).Error; err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, ErrUsernameTaken
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	display := strings.TrimSpace(nickname)
	if display == "" {
		display = username
	}
	user := &model.User{
		Username:     username,
		PasswordHash: string(hash),
		DisplayName:  display,
		Role:         auth.RoleCustomer,
		Status:       1,
	}
	if err := s.db.Create(user).Error; err != nil {
		// 只有唯一键冲突才算"已占用"，其余数据库错误要原样上抛（避免掩盖约束问题）
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			return nil, ErrUsernameTaken
		}
		return nil, err
	}
	return s.Login(username, password)
}

// Me 返回当前用户信息。
func (s *AuthService) Me(userID uint64) (*UserInfo, error) {
	var user model.User
	if err := s.db.Where("id = ?", userID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	info, _ := s.userInfo(user)
	return &info, nil
}

func (s *AuthService) userInfo(user model.User) (UserInfo, error) {
	info := UserInfo{ID: user.ID, Name: user.DisplayName, Role: user.Role, DeptID: user.DeptID}
	if user.DeptID == 0 {
		return info, nil
	}
	var dept model.Dept
	if err := s.db.Where("id = ?", user.DeptID).First(&dept).Error; err == nil {
		info.DeptName = dept.Name
	}
	return info, nil
}
