// Package service 承载业务编排。本文件是登录与身份查询。
//
// 账号分表（v1.6）：sys_user 只放 admin/editor，员工在 sys_staff，C 端客户在 sys_customer。
// 三张表的 id 全局不冲突：sys_user 1~9999、sys_customer 100000+、sys_staff 200000+；
// 历史账号保留原 id（16/17/18），因此 chat_session.user_id 无需迁移。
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

// account 是三张账号表统一后的视图（不落库）。
type account struct {
	ID           uint64
	Username     string
	PasswordHash string
	DisplayName  string
	Role         string
	DeptID       uint64
	Status       int8
	Table        string
}

const (
	tableUser     = "sys_user"
	tableStaff    = "sys_staff"
	tableCustomer = "sys_customer"
)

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

// findAccount 按登录名依次查三张账号表，角色由所在表决定。
func (s *AuthService) findAccount(username string) (*account, error) {
	if s.db == nil {
		return nil, ErrInvalidCredentials
	}
	var user model.User
	err := s.db.Where("username = ?", username).First(&user).Error
	if err == nil {
		return &account{ID: user.ID, Username: user.Username, PasswordHash: user.PasswordHash,
			DisplayName: user.DisplayName, Role: user.Role, DeptID: user.DeptID,
			Status: user.Status, Table: tableUser}, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	var staff model.Staff
	err = s.db.Where("username = ?", username).First(&staff).Error
	if err == nil {
		return &account{ID: staff.ID, Username: staff.Username, PasswordHash: staff.PasswordHash,
			DisplayName: staff.DisplayName, Role: auth.RoleStaff, DeptID: staff.DeptID,
			Status: staff.Status, Table: tableStaff}, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	var customer model.Customer
	err = s.db.Where("username = ?", username).First(&customer).Error
	if err == nil {
		return &account{ID: customer.ID, Username: customer.Username, PasswordHash: customer.PasswordHash,
			DisplayName: customer.DisplayName, Role: auth.RoleCustomer,
			Status: customer.Status, Table: tableCustomer}, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	return nil, ErrInvalidCredentials
}

// findAccountByID 按主键查（历史小 id 也在分表里，故三表依次查）。
func (s *AuthService) findAccountByID(id uint64) (*account, error) {
	if s.db == nil {
		return nil, ErrUserNotFound
	}
	var user model.User
	if err := s.db.Where("id = ?", id).First(&user).Error; err == nil {
		return &account{ID: user.ID, Username: user.Username, PasswordHash: user.PasswordHash,
			DisplayName: user.DisplayName, Role: user.Role, DeptID: user.DeptID,
			Status: user.Status, Table: tableUser}, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	var staff model.Staff
	if err := s.db.Where("id = ?", id).First(&staff).Error; err == nil {
		return &account{ID: staff.ID, Username: staff.Username, PasswordHash: staff.PasswordHash,
			DisplayName: staff.DisplayName, Role: auth.RoleStaff, DeptID: staff.DeptID,
			Status: staff.Status, Table: tableStaff}, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	var customer model.Customer
	if err := s.db.Where("id = ?", id).First(&customer).Error; err == nil {
		return &account{ID: customer.ID, Username: customer.Username, PasswordHash: customer.PasswordHash,
			DisplayName: customer.DisplayName, Role: auth.RoleCustomer,
			Status: customer.Status, Table: tableCustomer}, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	return nil, ErrUserNotFound
}

func (s *AuthService) updateLastLogin(acc *account, now time.Time) {
	switch acc.Table {
	case tableStaff:
		_ = s.db.Model(&model.Staff{}).Where("id = ?", acc.ID).Update("last_login_at", now).Error
	case tableCustomer:
		_ = s.db.Model(&model.Customer{}).Where("id = ?", acc.ID).Update("last_login_at", now).Error
	default:
		_ = s.db.Model(&model.User{}).Where("id = ?", acc.ID).Update("last_login_at", now).Error
	}
}

// Login 校验账号密码并签发 JWT。
func (s *AuthService) Login(username, password string) (*LoginResult, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" || s.db == nil {
		return nil, ErrInvalidCredentials
	}
	acc, err := s.findAccount(username)
	if err != nil {
		return nil, err
	}
	if acc.Status != 1 {
		return nil, ErrUserDisabled
	}
	if bcrypt.CompareHashAndPassword([]byte(acc.PasswordHash), []byte(password)) != nil {
		return nil, ErrInvalidCredentials
	}

	token, err := jwtx.Sign(s.secret, jwtx.Claims{
		UserID:   acc.ID,
		UserName: acc.DisplayName,
		Role:     acc.Role,
		DeptID:   acc.DeptID,
	}, s.expire)
	if err != nil {
		return nil, err
	}

	s.updateLastLogin(acc, time.Now())
	info, _ := s.userInfo(acc)
	return &LoginResult{Token: token, ExpiresIn: int64(s.expire.Seconds()), User: info}, nil
}

// Register 注册 C 端客户账号（写入 sys_customer），成功后直接返回登录态。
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

	// 用户名必须三表唯一（员工/管理员不能与客户重名）
	if acc, err := s.findAccount(username); err == nil && acc != nil {
		return nil, ErrUsernameTaken
	} else if err != nil && !errors.Is(err, ErrInvalidCredentials) {
		return nil, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	display := strings.TrimSpace(nickname)
	if display == "" {
		display = username
	}
	customer := &model.Customer{
		Username:     username,
		PasswordHash: string(hash),
		DisplayName:  display,
		Status:       1,
	}
	if err := s.db.Create(customer).Error; err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			return nil, ErrUsernameTaken
		}
		return nil, err
	}
	return s.Login(username, password)
}

// Me 返回当前用户信息（支持分表 id）。
func (s *AuthService) Me(userID uint64) (*UserInfo, error) {
	acc, err := s.findAccountByID(userID)
	if err != nil {
		return nil, err
	}
	info, _ := s.userInfo(acc)
	return &info, nil
}

func (s *AuthService) userInfo(acc *account) (UserInfo, error) {
	info := UserInfo{ID: acc.ID, Name: acc.DisplayName, Role: acc.Role, DeptID: acc.DeptID}
	if acc.DeptID == 0 || s.db == nil {
		return info, nil
	}
	var dept model.Dept
	if err := s.db.Where("id = ?", acc.DeptID).First(&dept).Error; err == nil {
		info.DeptName = dept.Name
	}
	return info, nil
}
