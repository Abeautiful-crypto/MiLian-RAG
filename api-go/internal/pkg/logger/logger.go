// Package logger 提供结构化 JSON 日志（zap），关键字段：request_id / user_id / latency_ms 等。
package logger

import (
	"io"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// New 构造 JSON 日志器。level 支持 debug/info/warn/error。
func New(level string, out io.Writer) *zap.Logger {
	encCfg := zap.NewProductionEncoderConfig()
	encCfg.TimeKey = "ts"
	encCfg.EncodeTime = zapcore.ISO8601TimeEncoder
	encCfg.EncodeLevel = zapcore.LowercaseLevelEncoder

	core := zapcore.NewCore(zapcore.NewJSONEncoder(encCfg), zapcore.AddSync(out), parseLevel(level))
	return zap.New(core, zap.AddCaller(), zap.AddStacktrace(zapcore.ErrorLevel))
}

// WithRequestID 返回带 request_id 的子日志器。
func WithRequestID(base *zap.Logger, requestID string) *zap.Logger {
	if base == nil {
		base = zap.NewNop()
	}
	if requestID == "" {
		return base
	}
	return base.With(zap.String("request_id", requestID))
}

func parseLevel(level string) zapcore.Level {
	switch level {
	case "debug":
		return zapcore.DebugLevel
	case "warn":
		return zapcore.WarnLevel
	case "error":
		return zapcore.ErrorLevel
	default:
		return zapcore.InfoLevel
	}
}
