// Package logging 提供轻量级分级日志输出，仅依赖标准库。
package logging

import (
	"io"
	"log"
	"os"
	"strings"
	"sync"
)

// Level 表示日志级别。
type Level int

const (
	LevelDebug Level = iota
	LevelInfo
	LevelWarn
	LevelError
)

var (
	mu      sync.Mutex
	current           = LevelInfo
	out     io.Writer = os.Stdout
	logger            = log.New(out, "", log.LstdFlags)
)

// SetOutput 替换日志输出目标（服务模式重定向到文件）；传入 nil 恢复默认 os.Stdout。
func SetOutput(w io.Writer) {
	mu.Lock()
	defer mu.Unlock()
	if w == nil {
		w = os.Stdout
	}
	out = w
	logger = log.New(out, "", log.LstdFlags)
}

// SetLevel 根据字符串设置日志级别（debug/info/warn/error）。
func SetLevel(s string) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		current = LevelDebug
	case "warn", "warning":
		current = LevelWarn
	case "error":
		current = LevelError
	case "info", "":
		current = LevelInfo
	default:
		current = LevelInfo
	}
}

func logf(l Level, prefix, format string, args ...any) {
	if l < current {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	logger.Printf(prefix+format, args...)
}

// Debugf 记录调试信息。
func Debugf(format string, args ...any) { logf(LevelDebug, "[DEBUG] ", format, args...) }

// Infof 记录普通信息。
func Infof(format string, args ...any) { logf(LevelInfo, "[INFO]  ", format, args...) }

// Warnf 记录警告。
func Warnf(format string, args ...any) { logf(LevelWarn, "[WARN]  ", format, args...) }

// Errorf 记录错误。
func Errorf(format string, args ...any) { logf(LevelError, "[ERROR] ", format, args...) }
