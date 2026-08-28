package e2e

import (
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"nptunnel/internal/client"
	"nptunnel/internal/config"
	"nptunnel/internal/server"
)

// freePort 返回一个当前可用的 TCP 端口。
func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("获取空闲端口失败: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return port
}

// startEchoServer 启动一个 TCP 回显服务。
func startEchoServer(t *testing.T, addr string) {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("启动 TCP 回显服务失败: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go io.Copy(conn, conn)
		}
	}()
}

// startUDPServer 启动一个 UDP 回显服务。
func startUDPServer(t *testing.T, addr string) {
	t.Helper()
	conn, err := net.ListenUDP("udp", resolveUDP(t, addr))
	if err != nil {
		t.Fatalf("启动 UDP 回显服务失败: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	go func() {
		buf := make([]byte, 4096)
		for {
			n, raddr, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			conn.WriteToUDP(buf[:n], raddr)
		}
	}()
}

func resolveUDP(t *testing.T, addr string) *net.UDPAddr {
	t.Helper()
	ua, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		t.Fatalf("解析 UDP 地址失败: %v", err)
	}
	return ua
}

// waitPort 轮询等待端口可连接（隧道就绪）。
func waitPort(t *testing.T, network, addr string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout(network, addr, time.Second)
		if err == nil {
			conn.Close()
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("等待 %s %s 就绪超时", network, addr)
}

// TestEndToEndTCP 验证 TCP 隧道端到端转发。
func TestEndToEndTCP(t *testing.T) {
	serverPort := freePort(t)
	localPort := freePort(t)
	remotePort := freePort(t)

	localAddr := net.JoinHostPort("127.0.0.1", itoa(localPort))
	startEchoServer(t, localAddr)

	srv := server.New(&config.ServerConfig{
		BindAddr: "127.0.0.1", BindPort: serverPort, Token: "test-token",
		HeartbeatInterval: 2, HeartbeatTimeout: 6,
	})
	go srv.Run()
	t.Cleanup(srv.Shutdown)

	cli := client.New(&config.ClientConfig{
		ServerAddr: "127.0.0.1", ServerPort: serverPort, Token: "test-token",
		Name: "e2e", ReconnectDelay: 1,
		Tunnels: []config.TunnelConfig{
			{Name: "echo", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: localPort, RemotePort: remotePort},
		},
	})
	t.Cleanup(cli.Stop)
	go cli.Run()

	remoteAddr := net.JoinHostPort("127.0.0.1", itoa(remotePort))
	waitPort(t, "tcp", remoteAddr, 5*time.Second)

	conn, err := net.DialTimeout("tcp", remoteAddr, 3*time.Second)
	if err != nil {
		t.Fatalf("连接隧道失败: %v", err)
	}
	defer conn.Close()

	payload := []byte("hello nptunnel tcp 中文测试")
	if _, err := conn.Write(payload); err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, got); err != nil {
		t.Fatalf("读取回显失败: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("回显不匹配: got %q want %q", got, payload)
	}
	t.Logf("TCP 隧道回显正确: %q", got)

	// 统计断言：关闭连接后活跃连接应归零，字节计数应为往返各 payload 长度。
	conn.Close()
	want := int64(len(payload))
	deadline := time.Now().Add(2 * time.Second)
	for {
		ts := srv.Stats().Clients[0].Tunnels[0]
		if ts.ActiveConns == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("活跃连接未归零: %d", ts.ActiveConns)
		}
		time.Sleep(50 * time.Millisecond)
	}
	ts := srv.Stats().Clients[0].Tunnels[0]
	if ts.BytesIn != want || ts.BytesOut != want {
		t.Errorf("服务端隧道字节计数异常: in=%d out=%d want=%d", ts.BytesIn, ts.BytesOut, want)
	}
	cst := cli.Stats()
	if !cst.Connected || len(cst.Tunnels) != 1 {
		t.Errorf("客户端统计异常: connected=%v tunnels=%d", cst.Connected, len(cst.Tunnels))
	}
	cts := cst.Tunnels[0]
	if cts.BytesIn != want || cts.BytesOut != want {
		t.Errorf("客户端隧道字节计数异常: in=%d out=%d want=%d", cts.BytesIn, cts.BytesOut, want)
	}
}

// TestEndToEndRDP 验证 rdp 类型隧道端到端转发（走 TCP 链路 + RDP 专用调优）。
func TestEndToEndRDP(t *testing.T) {
	serverPort := freePort(t)
	localPort := freePort(t)
	remotePort := freePort(t)

	localAddr := net.JoinHostPort("127.0.0.1", itoa(localPort))
	startEchoServer(t, localAddr)

	srv := server.New(&config.ServerConfig{
		BindAddr: "127.0.0.1", BindPort: serverPort, Token: "test-token",
		HeartbeatInterval: 2, HeartbeatTimeout: 6,
	})
	go srv.Run()
	t.Cleanup(srv.Shutdown)

	cli := client.New(&config.ClientConfig{
		ServerAddr: "127.0.0.1", ServerPort: serverPort, Token: "test-token",
		Name: "e2e-rdp", ReconnectDelay: 1,
		Tunnels: []config.TunnelConfig{
			{Name: "rdp", Type: "rdp", LocalIP: "127.0.0.1", LocalPort: localPort, RemotePort: remotePort},
		},
	})
	t.Cleanup(cli.Stop)
	go cli.Run()

	remoteAddr := net.JoinHostPort("127.0.0.1", itoa(remotePort))
	waitPort(t, "tcp", remoteAddr, 5*time.Second)

	conn, err := net.DialTimeout("tcp", remoteAddr, 3*time.Second)
	if err != nil {
		t.Fatalf("连接 rdp 隧道失败: %v", err)
	}
	defer conn.Close()

	payload := []byte("rdp tunnel 端到端 中文测试")
	if _, err := conn.Write(payload); err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, got); err != nil {
		t.Fatalf("读取回显失败: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("rdp 回显不匹配: got %q want %q", got, payload)
	}
	t.Logf("rdp 隧道回显正确: %q", got)

	// 类型应保持为 rdp 并出现在统计中。
	ts := srv.Stats().Clients[0].Tunnels[0]
	if ts.Type != "rdp" {
		t.Errorf("隧道类型应为 rdp，得到 %q", ts.Type)
	}
}

// TestEndToEndUDP 验证 UDP 隧道端到端转发。
func TestEndToEndUDP(t *testing.T) {
	serverPort := freePort(t)
	localPort := freePort(t)
	remotePort := freePort(t)

	localAddr := net.JoinHostPort("127.0.0.1", itoa(localPort))
	startUDPServer(t, localAddr)

	srv := server.New(&config.ServerConfig{
		BindAddr: "127.0.0.1", BindPort: serverPort, Token: "test-token",
		HeartbeatInterval: 2, HeartbeatTimeout: 6,
	})
	go srv.Run()
	t.Cleanup(srv.Shutdown)

	cli := client.New(&config.ClientConfig{
		ServerAddr: "127.0.0.1", ServerPort: serverPort, Token: "test-token",
		Name: "e2e", ReconnectDelay: 1,
		Tunnels: []config.TunnelConfig{
			{Name: "echo", Type: "udp", LocalIP: "127.0.0.1", LocalPort: localPort, RemotePort: remotePort},
		},
	})
	t.Cleanup(cli.Stop)
	go cli.Run()

	// 通过隧道发送探测报文直至收到回显（同时验证就绪与转发）。
	remoteAddr := net.JoinHostPort("127.0.0.1", itoa(remotePort))
	conn, err := net.DialUDP("udp", nil, resolveUDP(t, remoteAddr))
	if err != nil {
		t.Fatalf("连接 UDP 隧道失败: %v", err)
	}
	defer conn.Close()

	payload := []byte("hello nptunnel udp 中文测试")
	deadline := time.Now().Add(8 * time.Second)
	for {
		if _, err := conn.Write(payload); err != nil {
			t.Fatalf("写入失败: %v", err)
		}
		conn.SetReadDeadline(time.Now().Add(time.Second))
		got := make([]byte, 4096)
		n, err := conn.Read(got)
		if err == nil {
			if string(got[:n]) != string(payload) {
				t.Fatalf("UDP 回显不匹配: got %q want %q", got[:n], payload)
			}
			t.Logf("UDP 隧道回显正确: %q", got[:n])

			// 统计断言：UDP 往返计数至少为 payload 长度（探测可能多次往返）。
			want := int64(len(payload))
			sts := srv.Stats().Clients[0].Tunnels[0]
			if sts.BytesIn < want || sts.BytesOut < want {
				t.Errorf("服务端 UDP 字节计数异常: in=%d out=%d want>=%d", sts.BytesIn, sts.BytesOut, want)
			}
			cts := cli.Stats().Tunnels[0]
			if cts.BytesIn < want || cts.BytesOut < want {
				t.Errorf("客户端 UDP 字节计数异常: in=%d out=%d want>=%d", cts.BytesIn, cts.BytesOut, want)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待 UDP 隧道回显超时: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func itoa(i int) string { return strconv.Itoa(i) }
