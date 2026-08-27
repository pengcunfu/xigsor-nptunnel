package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeUnified(t *testing.T, path string, v any) {
	t.Helper()
	if err := WriteConfigAtomic(path, v); err != nil {
		t.Fatalf("写统一配置失败: %v", err)
	}
}

func TestUnifiedLoadAndRole(t *testing.T) {
	dir := t.TempDir()

	// 空 mode（未初始配置）：Load 不校验，Role 报错提示向导
	empty := filepath.Join(dir, "empty.json")
	writeUnified(t, empty, map[string]any{"mode": "", "server": map[string]any{"token": ""}})
	cfg := DefaultUnified()
	if err := cfg.Load(empty); err != nil {
		t.Fatalf("空 mode 加载应成功: %v", err)
	}
	if _, err := cfg.Role(); err == nil {
		t.Error("空 mode 的 Role 应报错")
	}

	// mode=server：校验服务端分片；token 缺失报错
	srvPath := filepath.Join(dir, "server.json")
	writeUnified(t, srvPath, map[string]any{
		"mode":   "server",
		"server": map[string]any{"token": "s-token", "bind_port": 7000},
	})
	cfg = DefaultUnified()
	if err := cfg.Load(srvPath); err != nil {
		t.Fatalf("server 加载失败: %v", err)
	}
	if role, err := cfg.Role(); err != nil || role != ModeServer {
		t.Errorf("Role 异常: role=%q err=%v", role, err)
	}
	if cfg.Server.Token != "s-token" {
		t.Errorf("server 分片未生效: %q", cfg.Server.Token)
	}
	if cfg.Client.ServerPort != 7000 { // 默认值应保留
		t.Errorf("client 分片默认值异常: %d", cfg.Client.ServerPort)
	}

	// server 分片 token 为空 → 校验失败
	writeUnified(t, srvPath, map[string]any{"mode": "server", "server": map[string]any{"token": ""}})
	if err := DefaultUnified().Load(srvPath); err == nil {
		t.Error("server token 为空应校验失败")
	}

	// 非法 mode → 报错
	bad := filepath.Join(dir, "bad.json")
	writeUnified(t, bad, map[string]any{"mode": "bogus"})
	if err := DefaultUnified().Load(bad); err == nil {
		t.Error("非法 mode 应报错")
	}
}

func TestUpdateUnifiedRole(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nptunnel.json")
	writeUnified(t, path, map[string]any{
		"mode":   "server",
		"server": map[string]any{"token": "s-token", "bind_port": 7000},
		"client": map[string]any{"token": "c-token", "server_addr": "1.2.3.4"},
	})

	// 面板保存 server 分片：掩码保留 token，client 分片与 mode 保持不变
	if err := UpdateUnifiedRole(path, ModeServer, mustJSON(t, map[string]any{
		"token": TokenMask, "bind_port": 8000,
	})); err != nil {
		t.Fatalf("UpdateUnifiedRole: %v", err)
	}
	cur := LoadUnifiedPartial(path)
	if cur.Mode != ModeServer {
		t.Errorf("mode 不应被改动: %q", cur.Mode)
	}
	if cur.Server.Token != "s-token" {
		t.Errorf("server token 未保留: %q", cur.Server.Token)
	}
	if cur.Server.BindPort != 8000 {
		t.Errorf("server bind_port 未更新: %d", cur.Server.BindPort)
	}
	if cur.Client.Token != "c-token" || cur.Client.ServerAddr != "1.2.3.4" {
		t.Errorf("client 分片被改动: %+v", cur.Client)
	}
}

func TestSetupUnified(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nptunnel.json") // 文件不存在，首次配置

	// 首次：写入 client 分片并设置 mode
	cfg, err := SetupUnified(path, ModeClient, mustJSON(t, map[string]any{
		"server_addr": "example.com", "server_port": 7000, "token": "tok",
		"tunnels": []any{map[string]any{
			"name": "ssh", "type": "tcp", "local_ip": "127.0.0.1",
			"local_port": 22, "remote_port": 2222,
		}},
	}))
	if err != nil {
		t.Fatalf("SetupUnified: %v", err)
	}
	if cfg.Mode != ModeClient {
		t.Errorf("mode 异常: %q", cfg.Mode)
	}
	if cfg.Client.ServerAddr != "example.com" || cfg.Client.Token != "tok" {
		t.Errorf("client 分片异常: %+v", cfg.Client)
	}
	if len(cfg.Client.Tunnels) != 1 || cfg.Client.Tunnels[0].Name != "ssh" {
		t.Errorf("tunnels 异常: %+v", cfg.Client.Tunnels)
	}
	if cfg.Server.Token != "" {
		t.Errorf("首次配置 server 分片应保持默认: %+v", cfg.Server)
	}

	// 读回验证
	reloaded := LoadUnifiedPartial(path)
	if reloaded.Mode != ModeClient || reloaded.Client.Token != "tok" {
		t.Errorf("读回异常: %+v", reloaded)
	}

	// 非法角色 → 报错且不写盘
	if _, err := SetupUnified(path, "bogus", mustJSON(t, map[string]any{"token": "x"})); err == nil {
		t.Error("非法角色应报错")
	}
}

func TestLoadUnifiedPartialMissingFile(t *testing.T) {
	dir := t.TempDir()
	cur := LoadUnifiedPartial(filepath.Join(dir, "none.json"))
	if cur.Mode != "" {
		t.Errorf("缺失文件应返回默认（mode 为空）: %q", cur.Mode)
	}
	if cur.Server.BindPort != 7000 || cur.Client.WebPort != 7002 {
		t.Errorf("默认值异常: %+v", cur)
	}
	// 文件存在但损坏也应回退默认
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{oops"), 0o644); err != nil {
		t.Fatal(err)
	}
	if cur := LoadUnifiedPartial(bad); cur.Mode != "" {
		t.Errorf("损坏文件应回退默认: %+v", cur)
	}
}
