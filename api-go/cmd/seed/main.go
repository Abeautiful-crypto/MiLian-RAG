// 命令 seed 初始化系统管理员账号（bcrypt 存 MySQL sys_user 表），幂等执行。
//
//	go run ./cmd/seed -dsn "root:milian_root@tcp(127.0.0.1:3307)/milian_rag?charset=utf8mb4&parseTime=true&loc=Local"
//
// 说明：sys_user 只放内部账号（admin/editor）；员工在 sys_staff、客户在 sys_customer，
// 演示账号统一由 scripts/seed_accounts.py 初始化（密码 123456）。
package main

import (
	"flag"
	"fmt"
	"os"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/milian/rag/api-go/internal/model"
)

const (
	adminUsername    = "admin"
	adminPassword    = "123456"
	adminDisplayName = "系统管理员"
)

// 历史演示账号：升级后统一清理，避免多角色混淆。
var legacyUsers = []string{"editor", "staff01", "staff02"}

func main() {
	dsn := flag.String("dsn", "root:milian_root@tcp(127.0.0.1:3307)/milian_rag?charset=utf8mb4&parseTime=true&loc=Local", "MySQL DSN")
	password := flag.String("password", adminPassword, "管理员密码（首次初始化用，建议改成强密码）")
	flag.Parse()

	db, err := gorm.Open(mysql.Open(*dsn), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		fmt.Fprintf(os.Stderr, "连接 MySQL 失败: %v\n", err)
		os.Exit(1)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(*password), bcrypt.DefaultCost)
	if err != nil {
		fmt.Fprintf(os.Stderr, "生成密码失败: %v\n", err)
		os.Exit(1)
	}

	row := model.User{
		Username:     adminUsername,
		PasswordHash: string(hash),
		DisplayName:  adminDisplayName,
		Role:         "admin",
		DeptID:       1,
		Status:       1,
	}
	if result := db.Where("username = ?", adminUsername).Assign(map[string]any{
		"password_hash": row.PasswordHash,
		"display_name":  row.DisplayName,
		"role":          row.Role,
		"dept_id":       row.DeptID,
		"status":        1,
	}).FirstOrCreate(&row); result.Error != nil {
		fmt.Fprintf(os.Stderr, "写入管理员失败: %v\n", result.Error)
		os.Exit(1)
	}
	fmt.Printf("admin ok: %s / %s\n", adminUsername, *password)

	if result := db.Where("username IN ?", legacyUsers).Delete(&model.User{}); result.Error != nil {
		fmt.Fprintf(os.Stderr, "清理历史账号失败: %v\n", result.Error)
		os.Exit(1)
	} else if result.RowsAffected > 0 {
		fmt.Printf("removed legacy users: %v\n", legacyUsers)
	}
}
