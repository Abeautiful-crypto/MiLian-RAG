// 命令 seed 写入演示账号（bcrypt），幂等执行。
//
//	go run ./cmd/seed -dsn "root:milian_root@tcp(127.0.0.1:3307)/milian_rag?charset=utf8mb4&parseTime=true&loc=Local"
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

type seedUser struct {
	username    string
	password    string
	displayName string
	role        string
	deptID      uint64
}

var users = []seedUser{
	{"admin", "admin123", "系统管理员", "admin", 1},
	{"editor", "editor123", "知识库编辑", "editor", 2},
	{"staff01", "staff123", "林小满", "staff", 2},
	{"staff02", "staff123", "陈知远", "staff", 3},
}

func main() {
	dsn := flag.String("dsn", "root:milian_root@tcp(127.0.0.1:3307)/milian_rag?charset=utf8mb4&parseTime=true&loc=Local", "MySQL DSN")
	flag.Parse()

	db, err := gorm.Open(mysql.Open(*dsn), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		fmt.Fprintf(os.Stderr, "连接 MySQL 失败: %v\n", err)
		os.Exit(1)
	}

	for _, user := range users {
		hash, err := bcrypt.GenerateFromPassword([]byte(user.password), bcrypt.DefaultCost)
		if err != nil {
			fmt.Fprintf(os.Stderr, "生成密码失败: %v\n", err)
			os.Exit(1)
		}
		row := model.User{
			Username:     user.username,
			PasswordHash: string(hash),
			DisplayName:  user.displayName,
			Role:         user.role,
			DeptID:       user.deptID,
			Status:       1,
		}
		result := db.Where("username = ?", user.username).Assign(map[string]any{
			"password_hash": row.PasswordHash,
			"display_name":  row.DisplayName,
			"role":          row.Role,
			"dept_id":       row.DeptID,
			"status":        1,
		}).FirstOrCreate(&row)
		if result.Error != nil {
			fmt.Fprintf(os.Stderr, "写入用户 %s 失败: %v\n", user.username, result.Error)
			os.Exit(1)
		}
		fmt.Printf("seed user ok: %s / %s (%s)\n", user.username, user.password, user.role)
	}
}
