package client

import (
	"errors"
	"net"
	"strconv"
	"time"

	"nptunnel/internal/config"
	"nptunnel/internal/logging"
	"nptunnel/internal/protocol"
)

var errNoRelay = errors.New("UDP 中继尚未就绪")

// udpTunnelLoop 为一条 UDP 隧道维护与服务端的中继 TCP 连接，断开后自动重建。
func (c *Client) udpTunnelLoop(sess *session, tcfg *config.TunnelConfig) {
	addr := net.JoinHostPort(c.cfg.ServerAddr, strconv.Itoa(c.cfg.ServerPort))
	for {
		select {
		case <-sess.stop:
			return
		default:
		}
		relay, err := net.DialTimeout("tcp", addr, connectTimeout)
		if err != nil {
			logging.Errorf("UDP 隧道 %s 中继连接失败: %v", tcfg.Name, err)
			if !sleepOrStop(sess, 2*time.Second) {
				return
			}
			continue
		}
		protocol.TuneConn(relay)
		relay.SetWriteDeadline(time.Now().Add(localTimeout))
		msg := &protocol.Message{Type: protocol.TypeUDPStart, Name: c.cfg.Name, Tunnel: tcfg.Name}
		if err := protocol.WriteControl(relay, msg); err != nil {
			relay.Close()
			if !sleepOrStop(sess, 2*time.Second) {
				return
			}
			continue
		}
		relay.SetWriteDeadline(time.Time{})

		state := c.getUDPRelayState(tcfg.Name)
		state.mu.Lock()
		state.conn = relay
		state.mu.Unlock()
		logging.Debugf("UDP 隧道 %s 中继已建立", tcfg.Name)

		err = c.udpRelayReadLoop(sess, tcfg, state)
		state.mu.Lock()
		if state.conn == relay {
			state.conn = nil
		}
		state.mu.Unlock()
		relay.Close()
		logging.Debugf("UDP 隧道 %s 中继断开: %v", tcfg.Name, err)

		if !sleepOrStop(sess, 2*time.Second) {
			return
		}
	}
}

// sleepOrStop 睡眠指定时长，期间会话结束则立即返回 false。
func sleepOrStop(sess *session, d time.Duration) bool {
	select {
	case <-sess.stop:
		return false
	case <-time.After(d):
		return true
	}
}

// getUDPRelayState 返回指定隧道的中继状态（不存在则创建）。
func (c *Client) getUDPRelayState(name string) *udpRelayState {
	c.mu.Lock()
	defer c.mu.Unlock()
	if st, ok := c.udpRelays[name]; ok {
		return st
	}
	st := &udpRelayState{}
	c.udpRelays[name] = st
	return st
}

// udpRelayReadLoop 读取服务端经中继下发的 UDP 报文，转发给本地服务。
func (c *Client) udpRelayReadLoop(sess *session, tcfg *config.TunnelConfig, state *udpRelayState) error {
	for {
		state.mu.Lock()
		relay := state.conn
		state.mu.Unlock()
		if relay == nil {
			return errNoRelay
		}
		kind, payload, err := protocol.ReadFrame(relay)
		if err != nil {
			return err
		}
		if kind != protocol.KindUDP {
			continue
		}
		sid, data, err := protocol.DecodeUDP(payload)
		if err != nil {
			continue
		}
		c.getTunnelStats(tcfg.Name).udpIn.Add(int64(len(data))) // 用户->内网
		sessObj := c.getUdpSession(tcfg, sid)
		if sessObj == nil {
			continue
		}
		sessObj.lastUse.Store(time.Now().UnixNano())
		if _, err := sessObj.conn.Write(data); err != nil {
			c.removeUdpSession(tcfg.Name, sid)
		}
	}
}

// getUdpSession 获取（或创建）指定 sessionID 对应的本地 UDP 虚拟连接。
func (c *Client) getUdpSession(tcfg *config.TunnelConfig, sid uint32) *udpSession {
	c.mu.Lock()
	m := c.udpSessions[tcfg.Name]
	if m == nil {
		m = make(map[uint32]*udpSession)
		c.udpSessions[tcfg.Name] = m
	}
	if sess, ok := m[sid]; ok {
		c.mu.Unlock()
		return sess
	}

	ra, err := net.ResolveUDPAddr("udp", net.JoinHostPort(tcfg.LocalIP, strconv.Itoa(tcfg.LocalPort)))
	if err != nil {
		c.mu.Unlock()
		logging.Errorf("UDP 隧道 %s 解析本地地址失败: %v", tcfg.Name, err)
		return nil
	}
	conn, err := net.DialUDP("udp", nil, ra)
	if err != nil {
		c.mu.Unlock()
		logging.Errorf("UDP 隧道 %s 连接本地 %s 失败: %v", tcfg.Name, ra, err)
		return nil
	}
	sess := &udpSession{conn: conn}
	sess.lastUse.Store(time.Now().UnixNano())
	m[sid] = sess
	c.mu.Unlock()

	// 读取本地服务回包并回传服务端
	go func() {
		buf := make([]byte, 64*1024)
		for {
			n, err := sess.conn.Read(buf)
			if err != nil {
				break
			}
			sess.lastUse.Store(time.Now().UnixNano())
			if c.sendUDPToServer(tcfg, sid, buf[:n]) != nil {
				break
			}
		}
		c.removeUdpSession(tcfg.Name, sid)
		sess.conn.Close()
	}()
	return sess
}

// removeUdpSession 移除本地 UDP 会话。
func (c *Client) removeUdpSession(tunnel string, sid uint32) {
	c.mu.Lock()
	if m, ok := c.udpSessions[tunnel]; ok {
		if sess, ok := m[sid]; ok {
			delete(m, sid)
			sess.conn.Close()
		}
		if len(m) == 0 {
			delete(c.udpSessions, tunnel)
		}
	}
	c.mu.Unlock()
}

// sendUDPToServer 将本地服务的回包通过中继发送给服务端。
func (c *Client) sendUDPToServer(tcfg *config.TunnelConfig, sid uint32, data []byte) error {
	c.mu.Lock()
	state := c.udpRelays[tcfg.Name]
	c.mu.Unlock()
	if state == nil {
		return errNoRelay
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.conn == nil {
		return errNoRelay
	}
	payload := protocol.EncodeUDP(sid, data)
	c.getTunnelStats(tcfg.Name).udpOut.Add(int64(len(data))) // 内网->用户
	state.conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
	err := protocol.WriteFrame(state.conn, protocol.KindUDP, payload)
	state.conn.SetWriteDeadline(time.Time{})
	return err
}

// udpSessionCleaner 定期清理长时间无活动的本地 UDP 会话。
func (c *Client) udpSessionCleaner(sess *session) {
	ticker := time.NewTicker(udpSessionSweepInt)
	defer ticker.Stop()
	for {
		select {
		case <-sess.stop:
			return
		case <-ticker.C:
			now := time.Now().UnixNano()
			var toClose []*net.UDPConn
			c.mu.Lock()
			for tname, m := range c.udpSessions {
				for sid, s := range m {
					if now-s.lastUse.Load() > int64(udpSessionTTL) {
						delete(m, sid)
						toClose = append(toClose, s.conn)
					}
				}
				if len(m) == 0 {
					delete(c.udpSessions, tname)
				}
			}
			c.mu.Unlock()
			for _, conn := range toClose {
				conn.Close()
			}
		}
	}
}
