// Package client 实现 nptunnel 客户端：部署在内网机器上，连接服务端
// 并注册隧道，将公网用户请求转发到本地服务。
package client

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"nptunnel/internal/config"
	"nptunnel/internal/logging"
	"nptunnel/internal/protocol"
)

// ErrAuthFailed 表示服务端拒绝了认证。
var ErrAuthFailed = errors.New("认证失败：token 错误或服务端拒绝连接")

const (
	// 连接超时
	connectTimeout = 10 * time.Second
	localTimeout   = 5 * time.Second

	udpSessionTTL      = 120 * time.Second
	udpSessionSweepInt = 60 * time.Second
)

// Client 是 nptunnel 客户端。
type Client struct {
	cfg *config.ClientConfig
	// configPath 是配置文件的绝对路径（监控面板展示用）。
	configPath string

	mu          sync.Mutex
	udpSessions map[string]map[uint32]*udpSession // 隧道名 -> sessionID -> 会话
	udpRelays   map[string]*udpRelayState         // 隧道名 -> 中继状态

	// 监控统计
	statsMu        sync.Mutex
	tcpStats       map[string]*tunnelStats // 隧道名 -> 流量统计（TCP 按需创建）
	reconnectCount atomic.Int64            // 累计重连次数
	connectedAt    atomic.Int64            // 最近连接建立时间（unix nano），0 = 未连接

	stopCh   chan struct{}
	stopOnce sync.Once
	sess     *session // 当前会话（供 Stop 快速断开）
}

// SetConfigPath 记录配置文件的绝对路径（供监控面板展示）。
func (c *Client) SetConfigPath(path string) { c.configPath = path }

// session 表示一次连接会话（一次成功握手到断开）。
type session struct {
	cc   *protocol.ControlConn
	stop chan struct{}
	once sync.Once
}

func (s *session) close() { s.once.Do(func() { close(s.stop) }) }

// udpSession 表示客户端本地的一条 UDP 虚拟连接。
type udpSession struct {
	conn    *net.UDPConn // 已连接本地服务的 UDP socket
	lastUse atomic.Int64 // unix nano
}

// udpRelayState 表示一条 UDP 隧道的服务端中继连接状态。
type udpRelayState struct {
	mu   sync.Mutex
	conn net.Conn
}

// New 创建客户端实例。
func New(cfg *config.ClientConfig) *Client {
	return &Client{
		cfg:         cfg,
		udpSessions: make(map[string]map[uint32]*udpSession),
		udpRelays:   make(map[string]*udpRelayState),
		tcpStats:    make(map[string]*tunnelStats),
		stopCh:      make(chan struct{}),
	}
}

// Stop 停止客户端主循环并断开当前连接（幂等）。
func (c *Client) Stop() {
	c.stopOnce.Do(func() {
		close(c.stopCh)
		c.mu.Lock()
		for _, st := range c.udpRelays {
			st.mu.Lock()
			if st.conn != nil {
				st.conn.Close()
				st.conn = nil
			}
			st.mu.Unlock()
		}
		c.mu.Unlock()
		if c.sess != nil {
			c.sess.cc.Close()
		}
	})
}

// Run 运行客户端主循环：连接服务端、注册隧道，断开后自动重连。
func (c *Client) Run() error {
	for {
		err := c.runOnce()
		select {
		case <-c.stopCh:
			return nil
		default:
		}
		if err != nil {
			if errors.Is(err, ErrAuthFailed) {
				logging.Errorf("%v", err)
				return err
			}
			logging.Errorf("连接异常: %v", err)
		}
		delay := time.Duration(c.cfg.ReconnectDelay) * time.Second
		if delay <= 0 {
			delay = 3 * time.Second
		}
		logging.Infof("%v 后重新连接...", delay)
		c.reconnectCount.Add(1)
		time.Sleep(delay)
	}
}

// runOnce 执行一次连接会话，返回时连接已断开。
func (c *Client) runOnce() error {
	addr := net.JoinHostPort(c.cfg.ServerAddr, strconv.Itoa(c.cfg.ServerPort))
	conn, err := net.DialTimeout("tcp", addr, connectTimeout)
	if err != nil {
		return fmt.Errorf("连接服务端 %s 失败: %w", addr, err)
	}
	conn = protocol.TuneConn(conn)

	cc := protocol.NewControlConn(conn,
		time.Duration(c.cfg.HeartbeatInterval)*time.Second,
		time.Duration(c.cfg.HeartbeatTimeout)*time.Second)

	// 发送 hello 握手
	hello := &protocol.Message{Type: protocol.TypeHello, Name: c.cfg.Name, Token: c.cfg.Token}
	for _, t := range c.cfg.Tunnels {
		hello.Tunnels = append(hello.Tunnels, protocol.Tunnel{
			Name: t.Name, Type: t.Type,
			LocalIP: t.LocalIP, LocalPort: t.LocalPort, RemotePort: t.RemotePort,
		})
	}
	if err := cc.Send(hello); err != nil {
		conn.Close()
		return err
	}

	// 读取 hello_ack
	conn.SetReadDeadline(time.Now().Add(connectTimeout))
	m, err := protocol.ReadControl(conn)
	conn.SetReadDeadline(time.Time{})
	if err != nil {
		conn.Close()
		return err
	}
	if m.Type != protocol.TypeHelloAck {
		conn.Close()
		return fmt.Errorf("服务端返回意外消息: %s", m.Type)
	}
	if !m.OK {
		conn.Close()
		return ErrAuthFailed
	}
	c.connectedAt.Store(time.Now().UnixNano())

	sess := &session{cc: cc, stop: make(chan struct{})}
	c.mu.Lock()
	c.sess = sess
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		if c.sess == sess {
			c.sess = nil
		}
		c.mu.Unlock()
		c.connectedAt.Store(0)
	}()
	logging.Infof("已连接服务端 %s，注册 %d 个隧道", addr, len(c.cfg.Tunnels))

	// 启动 UDP 隧道中继与会话清理
	go c.udpSessionCleaner(sess)
	for _, t := range c.cfg.Tunnels {
		if t.Type == protocol.TunnelUDP {
			go c.udpTunnelLoop(sess, &t)
		}
	}

	// 控制连接读循环（阻塞直至断开）
	err = c.controlReadLoop(sess)
	sess.close()
	c.closeAllUDP()
	logging.Infof("与服务端 %s 的连接已断开", addr)
	return err
}

// controlReadLoop 读取服务端下发的控制消息。
func (c *Client) controlReadLoop(sess *session) error {
	cc := sess.cc
	defer sess.close()
	go cc.KeepAlive(sess.stop)
	for {
		m, err := protocol.ReadControl(cc.RawConn())
		if err != nil {
			return err
		}
		cc.Touch()
		switch m.Type {
		case protocol.TypeHeartbeat:
			cc.Send(&protocol.Message{Type: protocol.TypeHeartbeatAck})
		case protocol.TypeHeartbeatAck:
			// 无需处理
		case protocol.TypeOpenTunnel:
			c.handleOpenTunnel(sess, m.Tunnel)
		default:
			logging.Debugf("忽略未知消息: %s", m.Type)
		}
	}
}

// closeAllUDP 关闭所有 UDP 虚拟连接与中继。
func (c *Client) closeAllUDP() {
	c.mu.Lock()
	var conns []*net.UDPConn
	for _, m := range c.udpSessions {
		for _, s := range m {
			conns = append(conns, s.conn)
		}
	}
	c.udpSessions = make(map[string]map[uint32]*udpSession)
	for _, st := range c.udpRelays {
		st.mu.Lock()
		if st.conn != nil {
			st.conn.Close()
			st.conn = nil
		}
		st.mu.Unlock()
	}
	c.mu.Unlock()
	for _, conn := range conns {
		conn.Close()
	}
}
