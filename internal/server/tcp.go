package server

import (
	"net"
	"time"

	"nptunnel/internal/logging"
	"nptunnel/internal/protocol"
)

// tcpAcceptLoop 接受远程用户对 TCP 隧道的连接：将用户连接排入待处理队列，
// 然后通过控制连接通知客户端建立数据连接进行配对。
func (s *Server) tcpAcceptLoop(c *Client, t *Tunnel) {
	for {
		conn, err := t.tcpListener.Accept()
		if err != nil {
			return
		}
		if t.typ == protocol.TunnelRDP {
			protocol.TuneRDPConn(conn)
		} else {
			protocol.TuneConn(conn)
		}
		select {
		case t.pending <- conn:
		case <-c.Done():
			conn.Close()
			return
		}
		if err := c.conn.Send(&protocol.Message{Type: protocol.TypeOpenTunnel, Tunnel: t.name}); err != nil {
			// 控制连接已失效，关闭所有待处理连接。
			drainPending(t)
			return
		}
	}
}

// drainPending 关闭隧道待处理队列中的所有用户连接。
func drainPending(t *Tunnel) {
	for {
		select {
		case conn := <-t.pending:
			conn.Close()
		default:
			return
		}
	}
}

// serveDataConn 处理客户端为某个 TCP 隧道建立的数据连接：与待处理的
// 用户连接配对，然后双向转发原始字节流。
func (s *Server) serveDataConn(conn net.Conn, m *protocol.Message) {
	c := s.lookupClient(m.Name)
	if c == nil {
		conn.Close()
		return
	}
	t := c.tunnel(m.Tunnel)
	if t == nil || (t.typ != protocol.TunnelTCP && t.typ != protocol.TunnelRDP) {
		conn.Close()
		return
	}

	var user net.Conn
	select {
	case user = <-t.pending:
	case <-c.Done():
		conn.Close()
		return
	case <-time.After(dataConnWait):
		conn.Close()
		return
	}

	if m.Error != "" {
		user.Close()
		conn.Close()
		logging.Debugf("客户端 %s 连接本地服务失败: %s", c.name, m.Error)
		return
	}
	logging.Debugf("隧道 %s/%s 建立数据连接", c.name, t.name)
	t.activeConns.Add(1)
	defer t.activeConns.Add(-1)
	if t.typ == protocol.TunnelRDP {
		protocol.TuneRDPConn(conn)
		// RDP 隧道使用专用小缓冲管道，降低交互式小包延迟。
		protocol.PipeRDPCounted(user, conn, &t.stats)
	} else {
		// Pipe(user=公网用户, conn=客户端数据连接)：AB=用户->内网(bytes_in)，BA=内网->用户(bytes_out)
		protocol.PipeCounted(user, conn, &t.stats)
	}
}
