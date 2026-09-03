package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"

	"nptunnel/internal/config"
)

// newTestServer 启动一个使用桩处理器、监听随机端口的面板服务。
func newTestServer(t *testing.T, wc WebConfig) *Server {
	t.Helper()
	h := Handlers{
		Role:    "server",
		Version: "test",
		Stats: func() any {
			return map[string]any{"bind_port": 7000, "clients": []any{}}
		},
		GetConfig: func() (map[string]any, error) {
			return map[string]any{"token": config.TokenMask, "web_token": config.TokenMask}, nil
		},
	}
	s, err := Start(h, wc)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if s == nil {
		t.Fatal("面板未启用")
	}
	t.Cleanup(s.Shutdown)
	return s
}

func doRequest(t *testing.T, method, url, token string, body []byte) (*http.Response, []byte) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	if token != "" {
		req.Header.Set("X-Panel-Token", token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(resp.Body)
	return resp, buf.Bytes()
}

func TestAuth(t *testing.T) {
	s := newTestServer(t, WebConfig{Enabled: true, Addr: "127.0.0.1", Port: 0, Token: "secret"})
	base := "http://" + s.Addr()

	if resp, _ := doRequest(t, "GET", base+"/api/status", "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("无 token 期望 401, got %d", resp.StatusCode)
	}
	if resp, _ := doRequest(t, "GET", base+"/api/status", "wrong", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("错误 token 期望 401, got %d", resp.StatusCode)
	}
	if resp, _ := doRequest(t, "GET", base+"/api/status", "secret", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("正确 token 期望 200, got %d", resp.StatusCode)
	}
	if resp, _ := doRequest(t, "GET", base+"/api/status?token=secret", "", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("query token 期望 200, got %d", resp.StatusCode)
	}
	// 面板页面：配置令牌后同样需要鉴权
	if resp, _ := doRequest(t, "GET", base+"/", "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("无 token 面板页期望 401, got %d", resp.StatusCode)
	}
	if resp, _ := doRequest(t, "GET", base+"/", "secret", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("正确 token 面板页期望 200, got %d", resp.StatusCode)
	}
}

// mustURL 解析 URL 供 CookieJar 使用。
func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatalf("解析 URL %s: %v", s, err)
	}
	return u
}

// TestCookieAuth 校验首次鉴权后种下持久化 Cookie，后续访问仅凭 Cookie 免输入。
func TestCookieAuth(t *testing.T) {
	s := newTestServer(t, WebConfig{Enabled: true, Addr: "127.0.0.1", Port: 0, Token: "secret"})
	base := "http://" + s.Addr()

	// 首次带令牌访问面板页 => 应种下令牌 Cookie
	resp, _ := doRequest(t, "GET", base+"/", "secret", nil)
	var c *http.Cookie
	for _, cc := range resp.Cookies() {
		if cc.Name == tokenCookie {
			c = cc
		}
	}
	if c == nil || c.Value != "secret" {
		t.Fatalf("期望种下令牌 Cookie, got %v", resp.Cookies())
	}
	if !c.HttpOnly {
		t.Error("令牌 Cookie 应为 HttpOnly")
	}

	// 仅凭 Cookie 访问首页与 API（不带 header/query）
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	jar.SetCookies(mustURL(t, base), []*http.Cookie{c})
	client := &http.Client{Jar: jar}
	for _, path := range []string{"/", "/api/status", "/api/config"} {
		r, err := client.Get(base + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Errorf("仅凭 Cookie 访问 %s 期望 200, got %d", path, r.StatusCode)
		}
	}

	// 错误 Cookie 不应被接受
	req, _ := http.NewRequest("GET", base+"/api/status", nil)
	req.AddCookie(&http.Cookie{Name: tokenCookie, Value: "wrong"})
	r2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r2.Body.Close()
	if r2.StatusCode != http.StatusUnauthorized {
		t.Errorf("错误 Cookie 期望 401, got %d", r2.StatusCode)
	}
}

// TestPanelLoginGate 校验未通过鉴权时只返回登录页，不含任何面板内容。
func TestPanelLoginGate(t *testing.T) {
	s := newTestServer(t, WebConfig{Enabled: true, Addr: "127.0.0.1", Port: 0, Token: "secret"})
	base := "http://" + s.Addr()

	resp, body := doRequest(t, "GET", base+"/", "", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("无 token 面板页期望 401, got %d", resp.StatusCode)
	}
	if !strings.Contains(string(body), "访问令牌") {
		t.Error("登录页缺少令牌输入提示")
	}
	for _, marker := range []string{"概览", "客户端", "隧道", "配置", "api/status", "restart"} {
		if strings.Contains(string(body), marker) {
			t.Errorf("登录页不应包含面板内容标记: %s", marker)
		}
	}
	// 正确令牌应返回完整面板
	resp, body = doRequest(t, "GET", base+"/", "secret", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("正确 token 面板页期望 200, got %d", resp.StatusCode)
	}
	if !strings.Contains(string(body), "概览") {
		t.Error("正确令牌后应返回完整面板内容")
	}
}

func TestStatusMerged(t *testing.T) {
	s := newTestServer(t, WebConfig{Enabled: true, Addr: "127.0.0.1", Port: 0})
	resp, body := doRequest(t, "GET", "http://"+s.Addr()+"/api/status", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status 期望 200, got %d", resp.StatusCode)
	}
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	for _, k := range []string{"role", "version", "uptime_seconds", "go_version", "pid", "bind_port"} {
		if _, ok := m[k]; !ok {
			t.Errorf("status 缺少字段 %s", k)
		}
	}
	if m["role"] != "server" || m["version"] != "test" {
		t.Errorf("role/version 异常: %v %v", m["role"], m["version"])
	}
}

func TestConfigGetAndSave(t *testing.T) {
	var saved []byte
	restartFired := make(chan struct{}, 1)
	h := Handlers{
		Role:    "client",
		Version: "test",
		Stats:   func() any { return map[string]any{} },
		GetConfig: func() (map[string]any, error) {
			return map[string]any{"token": config.TokenMask}, nil
		},
		SaveConfig: func(data []byte) error {
			saved = data
			restartFired <- struct{}{}
			return nil
		},
		Restart: func() {},
	}
	s, err := Start(h, WebConfig{Enabled: true, Addr: "127.0.0.1", Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Shutdown)
	base := "http://" + s.Addr()

	resp, body := doRequest(t, "GET", base+"/api/config", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("config 期望 200, got %d", resp.StatusCode)
	}
	if !strings.Contains(string(body), config.TokenMask) {
		t.Errorf("config 未包含掩码: %s", body)
	}

	resp, _ = doRequest(t, "POST", base+"/api/config", "", []byte(`{"token":"new"}`))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("保存期望 200, got %d", resp.StatusCode)
	}
	select {
	case <-restartFired:
	case <-time.After(2 * time.Second):
		t.Error("保存后未触发重启")
	}
	if string(saved) != `{"token":"new"}` {
		t.Errorf("保存内容异常: %s", saved)
	}
}

func TestConfigSaveErrors(t *testing.T) {
	s := newTestServer(t, WebConfig{Enabled: true, Addr: "127.0.0.1", Port: 0})
	base := "http://" + s.Addr()

	if resp, _ := doRequest(t, "POST", base+"/api/config", "", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("空 body 期望 400, got %d", resp.StatusCode)
	}
	big := make([]byte, 1<<20+1024)
	if resp, _ := doRequest(t, "POST", base+"/api/config", "", big); resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("超限 body 期望 413, got %d", resp.StatusCode)
	}
}

func TestRestartEndpoint(t *testing.T) {
	fired := make(chan struct{}, 1)
	h := Handlers{
		Role: "server", Version: "test",
		Stats:   func() any { return map[string]any{} },
		Restart: func() { fired <- struct{}{} },
	}
	s, err := Start(h, WebConfig{Enabled: true, Addr: "127.0.0.1", Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Shutdown)

	resp, _ := doRequest(t, "POST", "http://"+s.Addr()+"/api/restart", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("restart 期望 200, got %d", resp.StatusCode)
	}
	select {
	case <-fired:
	case <-time.After(2 * time.Second):
		t.Error("重启回调未触发")
	}
}

func TestPanelServed(t *testing.T) {
	s := newTestServer(t, WebConfig{Enabled: true, Addr: "127.0.0.1", Port: 0})
	resp, body := doRequest(t, "GET", "http://"+s.Addr()+"/", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("面板期望 200, got %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type 异常: %s", ct)
	}
	if !strings.Contains(string(body), "nptunnel") || !strings.Contains(string(body), "概览") {
		t.Error("面板内容缺少标记")
	}
}
