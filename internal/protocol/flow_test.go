package protocol

import (
	"io"
	"net"
	"testing"
	"time"
)

// TestPipeCounted 验证双向转发的字节计数（使用真实 TCP 连接对）。
func TestPipeCounted(t *testing.T) {
	relayA, peerA := tcpPair(t)
	relayB, peerB := tcpPair(t)
	defer relayA.Close()
	defer peerA.Close()
	defer relayB.Close()
	defer peerB.Close()

	var st FlowStats
	done := make(chan struct{})
	go func() {
		PipeCounted(relayA, relayB, &st)
		close(done)
	}()

	// a->b 方向：peerA -> relayA -> relayB -> peerB，共 1000 字节
	go func() { _, _ = peerA.Write(make([]byte, 1000)) }()
	if _, err := io.ReadFull(peerB, make([]byte, 1000)); err != nil {
		t.Fatalf("读 peerB 失败: %v", err)
	}

	// b->a 方向：peerB -> relayB -> relayA -> peerA，共 500 字节
	go func() { _, _ = peerB.Write(make([]byte, 500)) }()
	if _, err := io.ReadFull(peerA, make([]byte, 500)); err != nil {
		t.Fatalf("读 peerA 失败: %v", err)
	}

	relayA.Close()
	relayB.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("PipeCounted 未退出")
	}

	if got := st.AB.Load(); got != 1000 {
		t.Errorf("AB = %d, want 1000", got)
	}
	if got := st.BA.Load(); got != 500 {
		t.Errorf("BA = %d, want 500", got)
	}
}

// tcpPair 建立一条本机 TCP 连接对（relay 端 + peer 端）。
func tcpPair(t *testing.T) (relay, peer net.Conn) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	peer, err = net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	relay, err = ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()
	return relay, peer
}

// TestPipeNilStats 验证 Pipe（不计数）仍可正常转发。
func TestPipeNilStats(t *testing.T) {
	relayA, peerA := tcpPair(t)
	relayB, peerB := tcpPair(t)
	defer relayA.Close()
	defer peerA.Close()
	defer relayB.Close()
	defer peerB.Close()

	done := make(chan struct{})
	go func() {
		Pipe(relayA, relayB)
		close(done)
	}()

	payload := []byte("pipe-no-stats")
	go func() { _, _ = peerA.Write(payload) }()
	if _, err := io.ReadFull(peerB, payload); err != nil {
		t.Fatalf("读 peerB 失败: %v", err)
	}
	relayA.Close()
	relayB.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Pipe 未退出")
	}
}
