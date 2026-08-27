package web

import (
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"runtime"
	"time"
)

//go:embed panel.html
var panelHTML []byte

// routes 注册面板路由（Go 1.22+ 方法模式）。
// 面板页面本身公开（仅静态外壳，不含数据）；所有 /api/* 接口均需鉴权。
func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.handlePanel)
	mux.HandleFunc("GET /api/status", s.auth(s.handleStatus))
	mux.HandleFunc("GET /api/config", s.auth(s.handleGetConfig))
	mux.HandleFunc("POST /api/config", s.auth(s.handleSaveConfig))
	mux.HandleFunc("POST /api/restart", s.auth(s.handleRestart))
	return mux
}

// auth 是面板访问鉴权中间件：web_token 非空时要求 X-Panel-Token 头或 ?token= 参数。
func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.Token != "" && !s.authorized(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error": "未授权：请在 URL 加 ?token= 或设置 X-Panel-Token 请求头",
			})
			return
		}
		next(w, r)
	}
}

func (s *Server) authorized(r *http.Request) bool {
	token := r.Header.Get("X-Panel-Token")
	if token == "" {
		token = r.URL.Query().Get("token")
	}
	if token == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(s.cfg.Token)) == 1
}

// writeJSON 以统一格式输出 JSON 响应。
func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// handlePanel 返回内嵌面板页面。
func (s *Server) handlePanel(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(panelHTML)
}

// handleStatus 返回通用运行时信息与角色统计的合并负载。
func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	hostname, _ := os.Hostname()
	base := map[string]any{
		"role":            s.h.Role,
		"version":         s.h.Version,
		"started_at":      s.startedAt.Format(time.RFC3339),
		"uptime_seconds":  int64(time.Since(s.startedAt).Seconds()),
		"go_version":      runtime.Version(),
		"goroutines":      runtime.NumGoroutine(),
		"mem_alloc_bytes": int64(mem.Alloc),
		"mem_sys_bytes":   int64(mem.Sys),
		"num_cpu":         runtime.NumCPU(),
		"os":              runtime.GOOS,
		"arch":            runtime.GOARCH,
		"pid":             os.Getpid(),
		"hostname":        hostname,
	}
	if s.h.Stats != nil {
		if role, err := toMap(s.h.Stats()); err == nil {
			for k, v := range role {
				base[k] = v
			}
		}
	}
	writeJSON(w, http.StatusOK, base)
}

// handleGetConfig 返回掩码后的当前配置。
func (s *Server) handleGetConfig(w http.ResponseWriter, _ *http.Request) {
	if s.h.GetConfig == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "配置接口不可用"})
		return
	}
	cfg, err := s.h.GetConfig()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

// handleSaveConfig 接收面板提交的配置 JSON 并保存（校验失败返回 400）。
func (s *Server) handleSaveConfig(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "请求体过大"})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "读取请求体失败: " + err.Error()})
		return
	}
	if len(data) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求体不能为空"})
		return
	}
	if s.h.SaveConfig == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "配置保存接口不可用"})
		return
	}
	if err := s.h.SaveConfig(data); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "配置已保存，正在重启..."})
}

// handleRestart 触发进程重启。
func (s *Server) handleRestart(w http.ResponseWriter, _ *http.Request) {
	if s.h.Restart != nil {
		s.h.Restart()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "正在重启..."})
}

// toMap 将任意结构体序列化为 map（用于合并统计负载）。
func toMap(v any) (map[string]any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}
