package server

import (
	"net"
	"time"

	"nptunnel/internal/protocol"
)

// udpReadLoop 读取远程用户发往 UDP 隧道端口的报文，为每个用户源地址
// 分配/复用 sessionID，并通过客户端的中继连接转发。
func (s *Server) udpReadLoop(c *Client, t *Tunnel) {
	buf := make([]byte, 64*1024)
	for {
		n, addr, err := t.udpListener.ReadFromUDP(buf)
		if err != nil {
			return
		}
		t.udpBytesIn.Add(int64(n)) // 用户->内网
		sid := t.getOrCreateSession(addr.String())
		payload := protocol.EncodeUDP(sid, buf[:n])

		t.udpWriteMu.Lock()
		relay := t.udpRelay
		t.udpWriteMu.Unlock()
		if relay == nil {
			// 客户端中继尚未就绪，丢弃该报文。
			continue
		}
		relay.SetWriteDeadline(time.Now().Add(udpRelayWriteTimeout))
		err = protocol.WriteFrame(relay, protocol.KindUDP, payload)
		relay.SetWriteDeadline(time.Time{})
		if err != nil {
			t.dropRelay(relay)
			return
		}
	}
}

// getOrCreateSession 返回用户源地址对应的 sessionID，不存在则分配新 ID。
func (t *Tunnel) getOrCreateSession(addr string) uint32 {
	t.udpSessMu.Lock()
	defer t.udpSessMu.Unlock()
	if sid, ok := t.udpByAddr[addr]; ok {
		t.udpLastSeen[sid] = time.Now()
		return sid
	}
	t.udpNext++
	sid := t.udpNext
	t.udpSessions[sid] = addr
	t.udpByAddr[addr] = sid
	t.udpLastSeen[sid] = time.Now()
	return sid
}

// dropRelay 将指定中继连接标记为失效并关闭。
func (t *Tunnel) dropRelay(relay net.Conn) {
	t.udpWriteMu.Lock()
	if t.udpRelay == relay {
		t.udpRelay = nil
	}
	t.udpWriteMu.Unlock()
	relay.Close()
}

// serveUDPRelay 处理客户端为 UDP 隧道建立的中继连接：读取客户端回传的
// UDP 报文并发送给对应的远程用户地址。
func (s *Server) serveUDPRelay(conn net.Conn, m *protocol.Message) {
	c := s.lookupClient(m.Name)
	if c == nil {
		conn.Close()
		return
	}
	t := c.tunnel(m.Tunnel)
	if t == nil || t.typ != protocol.TunnelUDP {
		conn.Close()
		return
	}

	t.udpWriteMu.Lock()
	if t.udpRelay != nil {
		t.udpRelay.Close() // 替换旧中继
	}
	t.udpRelay = conn
	t.udpWriteMu.Unlock()

	defer t.dropRelay(conn)
	for {
		kind, payload, err := protocol.ReadFrame(conn)
		if err != nil {
			return
		}
		if kind != protocol.KindUDP {
			continue
		}
		sid, data, err := protocol.DecodeUDP(payload)
		if err != nil {
			continue
		}
		t.udpSessMu.Lock()
		addr := t.udpSessions[sid]
		if addr != "" {
			t.udpLastSeen[sid] = time.Now()
		}
		t.udpSessMu.Unlock()
		if addr == "" {
			continue
		}
		ua, err := net.ResolveUDPAddr("udp", addr)
		if err != nil {
			continue
		}
		t.udpBytesOut.Add(int64(len(data))) // 内网->用户
		t.udpListener.WriteToUDP(data, ua)
	}
}

// udpSessionCleaner 定期清理长时间无活动的 UDP 会话，防止内存泄漏。
func (s *Server) udpSessionCleaner(c *Client, t *Tunnel) {
	ticker := time.NewTicker(udpSessionSweepInt)
	defer ticker.Stop()
	for {
		select {
		case <-c.Done():
			return
		case <-ticker.C:
			now := time.Now()
			t.udpSessMu.Lock()
			for sid, last := range t.udpLastSeen {
				if now.Sub(last) > udpSessionTTL {
					if addr, ok := t.udpSessions[sid]; ok {
						delete(t.udpByAddr, addr)
					}
					delete(t.udpSessions, sid)
					delete(t.udpLastSeen, sid)
				}
			}
			t.udpSessMu.Unlock()
		}
	}
}
