// Package config 负责配置加载：YAML 为底，环境变量覆盖（铁律：配置外置、不硬编码内网地址）。
package config

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config 是全局配置根。
type Config struct {
	Server    ServerConfig    `mapstructure:"server"`
	MySQL     MySQLConfig     `mapstructure:"mysql"`
	Redis     RedisConfig     `mapstructure:"redis"`
	JWT       JWTConfig       `mapstructure:"jwt"`
	AI        AIConfig        `mapstructure:"ai"`
	Log       LogConfig       `mapstructure:"log"`
	Upload    UploadConfig    `mapstructure:"upload"`
	Retrieval RetrievalConfig `mapstructure:"retrieval"`
}

// ServerConfig HTTP 服务配置。
type ServerConfig struct {
	Port            int           `mapstructure:"port"`
	Mode            string        `mapstructure:"mode"`
	ReadTimeout     time.Duration `mapstructure:"read_timeout"`
	WriteTimeout    time.Duration `mapstructure:"write_timeout"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout"`
}

// MySQLConfig 元数据库配置。
type MySQLConfig struct {
	DSN             string        `mapstructure:"dsn"`
	MaxOpen         int           `mapstructure:"max_open"`
	MaxIdle         int           `mapstructure:"max_idle"`
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime"`
}

// RedisConfig 会话 / 限流 / 缓存配置。
type RedisConfig struct {
	Addr     string `mapstructure:"addr"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
}

// JWTConfig 鉴权配置。
type JWTConfig struct {
	Secret string        `mapstructure:"secret"`
	Expire time.Duration `mapstructure:"expire"`
}

// AIConfig 模型服务配置（Go 只通过 /internal/* 访问）。
type AIConfig struct {
	BaseURL string        `mapstructure:"base_url"`
	Token   string        `mapstructure:"token"`
	Timeout time.Duration `mapstructure:"timeout"`
}

// LogConfig 日志配置。
type LogConfig struct {
	Level string `mapstructure:"level"`
}

// UploadConfig 上传配置。
type UploadConfig struct {
	Dir     string `mapstructure:"dir"`
	MaxSize int64  `mapstructure:"max_size"`
}

// RetrievalConfig 检索参数（tech-stack.md §6）。
type RetrievalConfig struct {
	RecallTopK      int     `mapstructure:"recall_top_k"`
	RerankTopN      int     `mapstructure:"rerank_top_n"`
	RerankTimeoutMS int     `mapstructure:"rerank_timeout_ms"`
	ScoreThreshold  float64 `mapstructure:"score_threshold"`
	HistoryRounds   int     `mapstructure:"history_rounds"`
	// HandoffThreshold 低于该相关度视为"机器人答不上来"，自动转人工（默认 0.20）
	HandoffThreshold float64 `mapstructure:"handoff_threshold"`
}

// Load 读取配置文件（可为空/不存在）并用环境变量覆盖。
// 环境变量命名：把 key 中的 "." 换成 "_" 并大写，如 server.port -> SERVER_PORT。
func Load(path string) (*Config, error) {
	v := viper.New()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	setDefaults(v)

	if path != "" {
		v.SetConfigFile(path)
		if err := v.ReadInConfig(); err != nil {
			var notFound viper.ConfigFileNotFoundError
			if !os.IsNotExist(err) && !isNotFound(err, &notFound) {
				return nil, fmt.Errorf("读取配置文件失败: %w", err)
			}
		}
	}

	// viper 的 Unmarshal 不读 AutomaticEnv，逐 key 显式绑定。
	bindEnvs(v, "", reflect.TypeOf(Config{}))

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("解析配置失败: %w", err)
	}
	if cfg.JWT.Secret == "" {
		return nil, fmt.Errorf("jwt.secret 不能为空")
	}
	return &cfg, nil
}

func isNotFound(err error, target *viper.ConfigFileNotFoundError) bool {
	if e, ok := err.(viper.ConfigFileNotFoundError); ok { //nolint:errorlint
		*target = e
		return true
	}
	return false
}

func bindEnvs(v *viper.Viper, prefix string, t reflect.Type) {
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		key := field.Tag.Get("mapstructure")
		if key == "" {
			continue
		}
		full := key
		if prefix != "" {
			full = prefix + "." + key
		}
		if field.Type.Kind() == reflect.Struct {
			bindEnvs(v, full, field.Type)
			continue
		}
		_ = v.BindEnv(full)
	}
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("server.port", 8080)
	v.SetDefault("server.mode", "debug")
	v.SetDefault("server.read_timeout", 15*time.Second)
	v.SetDefault("server.write_timeout", 120*time.Second)
	v.SetDefault("server.shutdown_timeout", 30*time.Second)

	v.SetDefault("mysql.dsn", "root:milian_root@tcp(127.0.0.1:3307)/milian_rag?charset=utf8mb4&parseTime=true&loc=Local")
	v.SetDefault("mysql.max_open", 50)
	v.SetDefault("mysql.max_idle", 10)
	v.SetDefault("mysql.conn_max_lifetime", time.Hour)

	v.SetDefault("redis.addr", "127.0.0.1:6380")
	v.SetDefault("redis.password", "")
	v.SetDefault("redis.db", 0)

	v.SetDefault("jwt.secret", "dev-jwt-secret-change-me")
	v.SetDefault("jwt.expire", 2*time.Hour)

	v.SetDefault("ai.base_url", "http://127.0.0.1:8000")
	v.SetDefault("ai.token", "dev-internal-token")
	v.SetDefault("ai.timeout", 60*time.Second)

	v.SetDefault("log.level", "info")

	v.SetDefault("upload.dir", "data/uploads")
	v.SetDefault("upload.max_size", 50<<20)

	v.SetDefault("retrieval.recall_top_k", 20)
	v.SetDefault("retrieval.rerank_top_n", 3)
	v.SetDefault("retrieval.rerank_timeout_ms", 600)
	v.SetDefault("retrieval.score_threshold", 0.0)
	v.SetDefault("retrieval.history_rounds", 6)
}
