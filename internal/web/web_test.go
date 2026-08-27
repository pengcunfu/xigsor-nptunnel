package web

import (
	"bytes"
	"encoding/json"
	"net/http"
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
	// 面板页面本身公开
	if resp, _ := doRequest(t, "GET", base+"/", "", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("面板页面期望 200, got %d", resp.StatusCode)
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
