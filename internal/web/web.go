// Package web 提供 nptunnel 内置的 Web 监控与配置面板（服务端 / 客户端共用）。
//
// 面板通过配置文件的 web_* 字段开启（web_enabled / web_addr / web_port / web_token），
// 提供监控（/api/status）、配置查看与保存（/api/config）以及重启（/api/restart）。
package web

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"nptunnel/internal/logging"
)

// WebConfig 是监控面板的监听配置（来自配置文件的 web_* 字段）。
type WebConfig struct {
	Enabled bool
	Addr    string
	Port    int
	Token   string
}

// Handlers 是面板各 API 的行为注入点，由调用方（service 接线）实现。
type Handlers struct {
	Role       string                         // "server" | "client"
	Version    string                         // 版本号
	Stats      func() any                     // 返回角色统计对象
	GetConfig  func() (map[string]any, error) // 返回掩码后的配置对象
	SaveConfig func(data []byte) error        // 校验并保存配置（成功后触发重启）
	Restart    func()                         // 触发异步重启，立即返回
}

// Server 是一个监控面板 HTTP 服务器。
type Server struct {
	cfg       WebConfig
	h         Handlers
	ln        net.Listener
	srv       *http.Server
	startedAt time.Time
	closeOnce sync.Once
}

// Start 启动面板服务。未启用（!wc.Enabled）时返回 (nil, nil)。
func Start(h Handlers, wc WebConfig) (*Server, error) {
	if !wc.Enabled {
		return nil, nil
	}
	addr := net.JoinHostPort(wc.Addr, strconv.Itoa(wc.Port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	s := &Server{cfg: wc, h: h, ln: ln, startedAt: time.Now()}
	s.srv = &http.Server{
		Handler:           s.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	go func() {
		if err := s.srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			logging.Errorf("Web 面板服务异常退出: %v", err)
		}
	}()
	return s, nil
}

// Addr 返回面板监听地址（形如 0.0.0.0:7001）。
func (s *Server) Addr() string {
	if s == nil || s.ln == nil {
		return ""
	}
	return s.ln.Addr().String()
}

// Shutdown 优雅关闭面板服务（幂等，nil 接收者安全）。
func (s *Server) Shutdown() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.srv.Shutdown(ctx)
		_ = s.ln.Close()
	})
}
