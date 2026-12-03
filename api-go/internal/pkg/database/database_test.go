package database_test

import (
	"testing"

	"github.com/milian/rag/api-go/internal/pkg/config"
	"github.com/milian/rag/api-go/internal/pkg/database"
)

func TestNewMySQL_InvalidDSNReturnsError(t *testing.T) {
	_, err := database.NewMySQL(config.MySQLConfig{DSN: "not-a-valid-dsn", MaxOpen: 1})
	if err == nil {
		t.Fatal("非法 DSN 必须返回错误，不能静默成功")
	}
}

func TestNewRedis_UnreachableReturnsError(t *testing.T) {
	_, err := database.NewRedis(config.RedisConfig{Addr: "127.0.0.1:1"})
	if err == nil {
		t.Fatal("不可达的 Redis 必须返回错误")
	}
}
