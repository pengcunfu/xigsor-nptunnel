package server

import (
	"net"
	"testing"
	"time"

	"nptunnel/internal/config"
	"nptunnel/internal/protocol"
)

// newDiscardControlConn 返回一条只写不读的控制连接（对端持续丢弃帧），
// 用于在不起真实网络的场景下构造客户端。
func newDiscardControlConn(t *testing.T) *protocol.ControlConn {
	t.Helper()
	local, remote := net.Pipe()
	t.Cleanup(func() {
		local.Close()
		remote.Close()
	})
	go func() {
		for {
			if _, _, err := protocol.ReadFrame(remote); err != nil {
				return
			}
		}
	}()
	return protocol.NewControlConn(local, time.Second, 3*time.Second)
}

// TestRegisterClientWaitsForOldTeardown 验证同名客户端重连时，新连接必须等旧连接的
// 隧道监听器同步释放后再 listen。否则新连接会拿到 EADDRINUSE，出现“控制连接还在、
// 隧道却全部不可用”的假在线状态。
func TestRegisterClientWaitsForOldTeardown(t *testing.T) {
	srv := New(&config.ServerConfig{})

	// 构造一个仍在注册表中、且占用隧道端口的旧客户端。
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatalf("监听临时端口失败: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	old := &Client{
		name:         "dup",
		conn:         newDiscardControlConn(t),
		done:         make(chan struct{}),
		teardownDone: make(chan struct{}),
		tunnels: map[string]*Tunnel{
			"rdp": {
				name:        "rdp",
				typ:         protocol.TunnelTCP,
				remotePort:  port,
				tcpListener: ln,
				pending:     make(chan net.Conn, pendingQueueCap),
			},
		},
	}
	srv.mu.Lock()
	srv.clients["dup"] = old
	srv.mu.Unlock()

	// 同名客户端重连，注册同一条隧道（同一远端端口）。
	client := srv.registerClient("dup", newDiscardControlConn(t), []protocol.Tunnel{
		{Name: "rdp", Type: protocol.TunnelTCP, LocalIP: "127.0.0.1", LocalPort: 1, RemotePort: port},
	})
	if client == nil {
		t.Fatal("registerClient 返回 nil，新连接注册失败")
	}
	t.Cleanup(func() { srv.teardownClient(client) })

	// 新隧道必须同步建立成功；若退化为后台重试说明端口释放与 listen 仍有竞争。
	client.tunnelsMu.Lock()
	tun := client.tunnels["rdp"]
	client.tunnelsMu.Unlock()
	if tun == nil || tun.tcpListener == nil {
		t.Fatal("新连接未能建立隧道监听器：旧监听器未在 listen 前释放")
	}

	// 旧监听器必须已经关闭（加超时避免测试自身阻塞）。
	if tl, ok := ln.(*net.TCPListener); ok {
		_ = tl.SetDeadline(time.Now().Add(time.Second))
	}
	if conn, err := ln.Accept(); err == nil {
		conn.Close()
		t.Fatal("旧监听器仍在接受连接，说明 teardown 未同步完成")
	}
}

// TestRemoveClientKeepsNewerRegistration 验证旧连接的清理不会误删同名的活跃新连接。
func TestRemoveClientKeepsNewerRegistration(t *testing.T) {
	srv := New(&config.ServerConfig{})
	oldC := &Client{name: "same"}
	newC := &Client{name: "same"}
	srv.clients["same"] = newC

	srv.removeClient(oldC)

	if got := srv.lookupClient("same"); got != newC {
		t.Fatal("旧连接清理误删了同名的活跃新连接")
	}
}
