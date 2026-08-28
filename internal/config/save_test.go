package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestValidateServerJSON(t *testing.T) {
	existing := DefaultServer()
	existing.Token = "old-token"
	existing.WebToken = "web-old"

	// 掩码 / 空值应保留现有 token
	next, err := ValidateServerJSON(existing, mustJSON(t, map[string]any{
		"token": TokenMask, "web_token": TokenMask, "bind_port": 7000,
	}))
	if err != nil {
		t.Fatalf("合法配置校验失败: %v", err)
	}
	if next.Token != "old-token" {
		t.Errorf("token 未保留: %q", next.Token)
	}
	if next.WebToken != "web-old" {
		t.Errorf("web_token 未保留: %q", next.WebToken)
	}

	// 新值应生效
	next2, err := ValidateServerJSON(existing, mustJSON(t, map[string]any{"token": "new-token"}))
	if err != nil {
		t.Fatalf("新 token 校验失败: %v", err)
	}
	if next2.Token != "new-token" {
		t.Errorf("token 未更新: %q", next2.Token)
	}

	// 端口冲突：web_port 不得等于 bind_port
	if _, err := ValidateServerJSON(existing, mustJSON(t, map[string]any{"token": "x", "web_port": 7000})); err == nil {
		t.Error("期望 web_port 与 bind_port 冲突校验失败")
	}

	// token 为空（existing 也为空）应校验失败
	if _, err := ValidateServerJSON(DefaultServer(), mustJSON(t, map[string]any{"token": ""})); err == nil {
		t.Error("期望空 token 校验失败")
	}
}

func TestValidateClientJSON(t *testing.T) {
	existing := DefaultClient()
	existing.Token = "cli-old"

	next, err := ValidateClientJSON(existing, mustJSON(t, map[string]any{
		"token": "********", "server_addr": "1.2.3.4", "server_port": 7000,
	}))
	if err != nil {
		t.Fatalf("合法客户端配置校验失败: %v", err)
	}
	if next.Token != "cli-old" {
		t.Errorf("客户端 token 未保留: %q", next.Token)
	}
	if next.ServerAddr != "1.2.3.4" {
		t.Errorf("server_addr 未生效: %q", next.ServerAddr)
	}

	// 隧道校验
	if _, err := ValidateClientJSON(existing, mustJSON(t, map[string]any{
		"token":   "x",
		"tunnels": []any{map[string]any{"name": "a", "type": "bad"}},
	})); err == nil {
		t.Error("期望非法隧道类型校验失败")
	}
}

func TestConfigMapMasking(t *testing.T) {
	c := DefaultServer()
	c.Token = "secret"
	c.WebToken = "web-secret"
	m := ServerConfigMap(c)
	if m["token"] != TokenMask {
		t.Errorf("token 未掩码: %v", m["token"])
	}
	if m["web_token"] != TokenMask {
		t.Errorf("web_token 未掩码: %v", m["web_token"])
	}
	if m["bind_port"] != float64(7000) {
		t.Errorf("bind_port 异常: %v", m["bind_port"])
	}

	c2 := DefaultServer() // token 为空
	m2 := ServerConfigMap(c2)
	if m2["token"] != "" {
		t.Errorf("空 token 应保持空字符串: %v", m2["token"])
	}

	cm := ClientConfigMap(DefaultClient())
	if _, ok := cm["tunnels"]; !ok {
		t.Error("客户端配置应包含 tunnels 键")
	}
}

func TestWriteConfigAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.toml")
	c := DefaultServer()
	c.Token = "test-token"
	if err := WriteConfigAtomic(path, c); err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Error(".tmp 临时文件残留")
	}
	cfg := DefaultServer()
	if err := cfg.Load(path); err != nil {
		t.Fatalf("读回失败: %v", err)
	}
	if cfg.Token != "test-token" {
		t.Errorf("读回 token 异常: %q", cfg.Token)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal 失败: %v", err)
	}
	return b
}
func TestValidateClientRDPTunnel(t *testing.T) {
	existing := DefaultClient()
	existing.Token = "cli-old"
	next, err := ValidateClientJSON(existing, mustJSON(t, map[string]any{
		"token": "x",
		"tunnels": []any{
			map[string]any{"name": "rdp", "type": "rdp", "remote_port": 3390},
		},
	}))
	if err != nil {
		t.Fatalf("rdp 隧道校验失败: %v", err)
	}
	var found bool
	for _, tn := range next.Tunnels {
		if tn.Name == "rdp" {
			found = true
			if tn.LocalPort != 3389 {
				t.Errorf("rdp 隧道 local_port 应默认为 3389，得到 %d", tn.LocalPort)
			}
			if tn.RemotePort != 3390 {
				t.Errorf("rdp 隧道 remote_port 应为 3390，得到 %d", tn.RemotePort)
			}
		}
	}
	if !found {
		t.Error("未找到 rdp 隧道")
	}
}
