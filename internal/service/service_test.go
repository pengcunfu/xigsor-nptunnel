package service

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"

	"nptunnel/internal/config"
)

func TestSystemdUnitContent(t *testing.T) {
	unit := systemdUnit(RoleServer, "/usr/local/bin/nptunnel-server", "/etc/nptunnel/server.toml")
	for _, want := range []string{
		"Description=nptunnel server (内网穿透服务端)",
		"After=network.target",
		"ExecStart=/usr/local/bin/nptunnel-server -c /etc/nptunnel/server.toml",
		"Restart=always",
		"RestartSec=3",
		"WantedBy=multi-user.target",
	} {
		if !strings.Contains(unit, want) {
			t.Errorf("unit 缺少 %q:\n%s", want, unit)
		}
	}
	cli := systemdUnit(RoleClient, "/usr/bin/nptunnel-client", "/home/u/nptunnel/client.toml")
	if !strings.Contains(cli, "ExecStart=/usr/bin/nptunnel-client -c /home/u/nptunnel/client.toml") {
		t.Errorf("client unit ExecStart 错误:\n%s", cli)
	}
	if strings.Contains(cli, "服务端") {
		t.Errorf("client unit 描述不应含服务端:\n%s", cli)
	}
}

func TestDefaultDirs(t *testing.T) {
	// Linux root
	cfg, log := defaultDirs("/root", true, false)
	if cfg != "/etc/nptunnel" || log != "" {
		t.Errorf("root 路径错误: cfg=%q log=%q", cfg, log)
	}
	// Linux 非 root
	cfg, log = defaultDirs("/home/u", false, false)
	if cfg != filepath.Join("/home/u", "nptunnel") || log != "" {
		t.Errorf("非 root 路径错误: cfg=%q log=%q", cfg, log)
	}
	// Windows
	t.Setenv("ProgramData", `C:\ProgramData`)
	cfg, log = defaultDirs(`C:\Users\u`, false, true)
	if cfg != filepath.Join(`C:\ProgramData`, "nptunnel") ||
		log != filepath.Join(`C:\ProgramData`, "nptunnel", "logs") {
		t.Errorf("Windows 路径错误: cfg=%q log=%q", cfg, log)
	}
}

func TestWriteDefaultConfig(t *testing.T) {
	dir := t.TempDir()

	// server：缺失时自动生成（含随机 token）
	srvPath := filepath.Join(dir, "server.toml")
	tok, gen, err := writeDefaultConfig(Options{Role: RoleServer}, srvPath)
	if err != nil || !gen {
		t.Fatalf("生成 server 配置失败: gen=%v err=%v", gen, err)
	}
	if tok == "" {
		t.Fatal("server 配置应生成非空 token")
	}
	var srv config.ServerConfig
	if err := srv.Load(srvPath); err != nil {
		t.Fatalf("生成的 server 配置无法加载: %v", err)
	}
	if srv.Token != tok || srv.BindPort != 7000 {
		t.Errorf("server 配置内容错误: token=%q port=%d", srv.Token, srv.BindPort)
	}

	// 已有文件绝不被覆盖
	keep := filepath.Join(dir, "keep.toml")
	if err := os.WriteFile(keep, []byte("KEEP"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, gen, err = writeDefaultConfig(Options{Role: RoleServer}, keep)
	if err != nil || gen {
		t.Fatalf("已有配置不应被重新生成: gen=%v err=%v", gen, err)
	}
	data, _ := os.ReadFile(keep)
	if string(data) != "KEEP" {
		t.Errorf("已有配置被覆盖: %q", data)
	}

	// client：占位模板（token 为空，需用户编辑）
	cliPath := filepath.Join(dir, "client.toml")
	_, gen, err = writeDefaultConfig(Options{Role: RoleClient}, cliPath)
	if err != nil || !gen {
		t.Fatalf("生成 client 配置失败: gen=%v err=%v", gen, err)
	}
	data, _ = os.ReadFile(cliPath)
	var raw map[string]any
	if err := toml.Unmarshal(data, &raw); err != nil {
		t.Fatalf("client 配置解析失败: %v", err)
	}
	if raw["token"] != "" {
		t.Errorf("client 模板 token 应为空占位: %v", raw["token"])
	}
}

func TestLoadRole(t *testing.T) {
	dir := t.TempDir()

	// server：起停生命周期，stop 后 run 返回 nil
	port := freePort(t)
	srvPath := filepath.Join(dir, "server.toml")
	writeTestConfig(t, srvPath, map[string]any{
		"token": "test-token", "bind_addr": "127.0.0.1", "bind_port": port,
		"heartbeat_interval": 10, "heartbeat_timeout": 30,
		"web_enabled": false,
	})
	p, err := loadRole(RoleServer, srvPath)
	if err != nil {
		t.Fatalf("loadRole(server) 失败: %v", err)
	}
	runErr := make(chan error, 1)
	go func() { runErr <- p.run() }()
	time.Sleep(150 * time.Millisecond)
	p.stop()
	select {
	case err := <-runErr:
		if err != nil {
			t.Fatalf("server stop 后 run 返回错误: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server 停止超时")
	}

	// client：连接失败持续重连，stop 后 run 返回 nil
	cliPath := filepath.Join(dir, "client.toml")
	writeTestConfig(t, cliPath, map[string]any{
		"server_addr": "127.0.0.1", "server_port": 1, "token": "test-token",
		"name": "test", "reconnect_delay": 1,
		"heartbeat_interval": 10, "heartbeat_timeout": 30,
		"web_enabled": false,
	})
	p2, err := loadRole(RoleClient, cliPath)
	if err != nil {
		t.Fatalf("loadRole(client) 失败: %v", err)
	}
	runErr2 := make(chan error, 1)
	go func() { runErr2 <- p2.run() }()
	time.Sleep(250 * time.Millisecond)
	p2.stop()
	select {
	case err := <-runErr2:
		if err != nil {
			t.Fatalf("client stop 后 run 返回错误: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("client 停止超时")
	}
}

// TestNewRoleProcWithPanel 验证 NewRoleProc 接线：开启面板后 /api/status 返回角色信息。
func TestNewRoleProcWithPanel(t *testing.T) {
	dir := t.TempDir()
	port := freePort(t)
	webPort := freePort(t)
	srvPath := filepath.Join(dir, "server.toml")
	writeTestConfig(t, srvPath, map[string]any{
		"token": "test-token", "bind_addr": "127.0.0.1", "bind_port": port,
		"heartbeat_interval": 10, "heartbeat_timeout": 30,
		"web_enabled": true, "web_addr": "127.0.0.1", "web_port": webPort,
	})
	p, err := NewRoleProc(RoleServer, srvPath)
	if err != nil {
		t.Fatalf("NewRoleProc 失败: %v", err)
	}
	runErr := make(chan error, 1)
	go func() { runErr <- p.Run() }()

	url := fmt.Sprintf("http://127.0.0.1:%d/api/status", webPort)
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := http.Get(url)
		if err == nil {
			var m map[string]any
			if json.NewDecoder(resp.Body).Decode(&m) == nil && m["role"] == "server" {
				resp.Body.Close()
				break
			}
			resp.Body.Close()
		}
		if time.Now().After(deadline) {
			t.Fatal("面板未就绪")
		}
		time.Sleep(100 * time.Millisecond)
	}

	p.Stop()
	select {
	case err := <-runErr:
		if err != nil {
			t.Fatalf("server stop 后返回错误: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server 停止超时")
	}
}

// freePort 分配一个空闲 TCP 端口。
func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func writeTestConfig(t *testing.T, path string, v any) {
	t.Helper()
	data, err := toml.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
