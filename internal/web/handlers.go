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

//go:embed login.html
var loginHTML []byte

// tokenCookie 是面板鉴权用的持久化 Cookie 名：首次成功鉴权后种下，
// 后续访问（含首页 GET /）由浏览器自动携带，无需每次手动输入令牌。
const tokenCookie = "nptunnel_token"

// tokenCookieMaxAge 是令牌 Cookie 的存活秒数（30 天）。
const tokenCookieMaxAge = 30 * 24 * 3600

// routes 注册面板路由（Go 1.22+ 方法模式）。
// 配置 web_token 时，面板页面与所有 /api/* 接口均需鉴权；
// 未通过鉴权的 / 仅返回最小登录页（不含任何面板内容）。
func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.handlePanel)
	mux.HandleFunc("GET /api/status", s.auth(s.handleStatus))
	mux.HandleFunc("GET /api/config", s.auth(s.handleGetConfig))
	mux.HandleFunc("POST /api/config", s.auth(s.handleSaveConfig))
	mux.HandleFunc("POST /api/restart", s.auth(s.handleRestart))
	return mux
}

// auth 是面板访问鉴权中间件：web_token 非空时要求 X-Panel-Token 头、?token= 参数
// 或持久化令牌 Cookie 之一通过校验；通过后种下 Cookie 以便后续访问免输入。
func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.Token != "" && !s.authorized(r) {
			s.clearTokenCookie(w)
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error": "未授权：请在 URL 加 ?token= 或设置 X-Panel-Token 请求头",
			})
			return
		}
		s.setTokenCookie(w, r)
		next(w, r)
	}
}

func (s *Server) authorized(r *http.Request) bool {
	token := r.Header.Get("X-Panel-Token")
	if token == "" {
		token = r.URL.Query().Get("token")
	}
	if token == "" {
		if c, err := r.Cookie(tokenCookie); err == nil {
			token = c.Value
		}
	}
	if token == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(s.cfg.Token)) == 1
}

// setTokenCookie 在鉴权通过后种下持久化令牌 Cookie（HttpOnly，30 天有效期）。
func (s *Server) setTokenCookie(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Token == "" {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     tokenCookie,
		Value:    s.cfg.Token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil,
		MaxAge:   tokenCookieMaxAge,
	})
}

// clearTokenCookie 清除持久化令牌 Cookie（未授权时调用，避免失效令牌反复携带）。
func (s *Server) clearTokenCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     tokenCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
}

// writeJSON 以统一格式输出 JSON 响应。
func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// handlePanel 返回内嵌面板页面。
// 配置了访问令牌（web_token）且请求未通过鉴权时，只返回最小登录页（不含任何面板内容），
// 避免面板外壳与数据在输入令牌前对外暴露；通过鉴权后种下 Cookie，后续访问免输入。
func (s *Server) handlePanel(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if s.cfg.Token != "" && !s.authorized(r) {
		s.clearTokenCookie(w)
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write(loginHTML)
		return
	}
	s.setTokenCookie(w, r)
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
