package setup

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"nptunnel/internal/config"
)

func TestSetupFlow(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "nptunnel.json")
	done := make(chan struct{}, 1)
	srv := httptest.NewServer(routes(cfgPath, done))
	defer srv.Close()

	// meta 返回版本与默认分片（未配置时 mode 为空）
	resp, err := http.Get(srv.URL + "/api/meta")
	if err != nil {
		t.Fatalf("GET /api/meta: %v", err)
	}
	var meta map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&meta); err != nil {
		t.Fatalf("解析 meta 失败: %v", err)
	}
	resp.Body.Close()
	if meta["mode"] != "" || meta["server"] == nil || meta["client"] == nil || meta["version"] == "" {
		t.Errorf("meta 异常: %v", meta)
	}

	// 保存 client 配置：应写盘并通知 done
	body := map[string]any{
		"mode": "client",
		"config": map[string]any{
			"server_addr": "example.com", "server_port": 7000, "token": "tok",
			"tunnels": []any{map[string]any{
				"name": "ssh", "type": "tcp", "local_ip": "127.0.0.1",
				"local_port": 22, "remote_port": 2222,
			}},
		},
	}
	data, _ := json.Marshal(body)
	resp, err = http.Post(srv.URL+"/api/setup", "application/json", bytes.NewReader(data))
	if err != nil {
		t.Fatalf("POST /api/setup: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("保存期望 200, got %d", resp.StatusCode)
	}
	select {
	case <-done:
	default:
		t.Error("保存后未通知 done")
	}
	cfg := config.LoadUnifiedPartial(cfgPath)
	if cfg.Mode != config.ModeClient || cfg.Client.Token != "tok" ||
		cfg.Client.ServerAddr != "example.com" || len(cfg.Client.Tunnels) != 1 {
		t.Errorf("写盘异常: %+v", cfg)
	}
}

func TestSetupErrors(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "nptunnel.json")
	srv := httptest.NewServer(routes(cfgPath, make(chan struct{}, 1)))
	defer srv.Close()

	// 非法 mode → 400 且不写盘
	bad := map[string]any{"mode": "bogus", "config": map[string]any{"token": "x"}}
	b, _ := json.Marshal(bad)
	resp, err := http.Post(srv.URL+"/api/setup", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("非法 mode 期望 400, got %d", resp.StatusCode)
	}
	if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
		t.Error("非法保存不应写盘")
	}

	// 空 token（首次配置，无既有值）→ 校验失败 400
	empty := map[string]any{"mode": "client", "config": map[string]any{"token": "", "server_addr": "x"}}
	eb, _ := json.Marshal(empty)
	resp, err = http.Post(srv.URL+"/api/setup", "application/json", bytes.NewReader(eb))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("空 token 期望 400, got %d", resp.StatusCode)
	}
}
