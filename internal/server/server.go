// Package server 实现 nptunnel 服务端：部署在具有公网 IP 的机器上，
// 接受客户端控制连接、认证、注册隧道，并在用户与内网服务之间转发流量。
package server

import (
	"encoding/json"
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

const (
	handshakeTimeout = 10 * time.Second
	// dataConnWait 是数据连接等待待配对用户连接的最长时间。
	dataConnWait = 10 * time.Second
	// pendingQueueCap 是每个 TCP 隧道待处理用户连接的队列容量。
	pendingQueueCap = 128

	udpSessionTTL      = 120 * time.Second
	udpSessionSweepInt = 60 * time.Second
	// udpRelayWriteTimeout 限制向 UDP 中继连接写帧的耗时，避免对端失联时
	// udpReadLoop 永久阻塞、整条 UDP 隧道静默失效。
	udpRelayWriteTimeout = 5 * time.Second
)

// Server 是 nptunnel 服务端。
type Server struct {
	cfg      *config.ServerConfig
	cfgPath  string // 配置路径（监控面板展示用）
	listener net.Listener
	mu       sync.Mutex
	clients  map[string]*Client
	// lifecycleMu 串行化同名客户端的“关闭旧连接 → 注册新连接 → 建立隧道监听”。
	// 这几步必须原子完成：旧连接的监听器释放与新连接的 listen 用的是同一个端口，
	// 交错执行会让新连接拿到 EADDRINUSE（见 registerClient）。
	lifecycleMu sync.Mutex
}

// SetConfigPath 记录配置文件的绝对路径（供监控面板展示）。
func (s *Server) SetConfigPath(path string) { s.cfgPath = path }

// Client 代表一个已连接的客户端及其隧道。
type Client struct {
	name        string
	conn        *protocol.ControlConn
	connectedAt time.Time // 连接建立时间（插入 clients 前设置）
	tunnelsMu   sync.Mutex
	tunnels     map[string]*Tunnel
	closeOnce   sync.Once
	done        chan struct{}

	// teardownOnce 保证隧道监听器只被关闭一轮；teardownDone 在该轮关闭完成后关闭，
	// 供同名客户端重连时同步等待旧监听器释放（避免新连接 listen 时 EADDRINUSE）。
	teardownOnce sync.Once
	teardownDone chan struct{}
}

// Close 关闭客户端及其全部隧道（幂等）。
func (c *Client) Close() {
	c.closeOnce.Do(func() {
		close(c.done)
		c.conn.Close()
	})
}

// Done 返回客户端断开时被关闭的通道。
func (c *Client) Done() <-chan struct{} { return c.done }

// tunnel 按名称返回隧道。
func (c *Client) tunnel(name string) *Tunnel {
	c.tunnelsMu.Lock()
	defer c.tunnelsMu.Unlock()
	return c.tunnels[name]
}

// Tunnel 表示一条已注册的穿透隧道。
type Tunnel struct {
	name       string
	typ        string
	localIP    string
	localPort  int
	remotePort int

	// TCP
	tcpListener net.Listener
	pending     chan net.Conn

	// UDP
	udpListener *net.UDPConn
	udpRelayMu  sync.Mutex
	udpRelay    net.Conn
	udpWriteMu  sync.Mutex
	udpSessMu   sync.Mutex
	udpSessions map[uint32]string // sessionID -> 用户源地址
	udpByAddr   map[string]uint32 // 用户源地址 -> sessionID
	udpLastSeen map[uint32]time.Time
	udpNext     uint32

	// 监控统计
	stats       protocol.FlowStats // TCP 数据连接字节计数（AB=用户->内网，BA=内网->用户）
	udpBytesIn  atomic.Int64       // UDP 用户->内网字节数
	udpBytesOut atomic.Int64       // UDP 内网->用户字节数
	activeConns atomic.Int64       // TCP 当前活跃数据连接数
}

// New 创建服务端实例。
func New(cfg *config.ServerConfig) *Server {
	return &Server{
		cfg:     cfg,
		clients: make(map[string]*Client),
	}
}

// Run 启动监听并处理连接，直到监听器被关闭。
func (s *Server) Run() error {
	addr := net.JoinHostPort(s.cfg.BindAddr, strconv.Itoa(s.cfg.BindPort))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	s.listener = ln
	logging.Infof("nptunnel 服务端已启动，监听 %s", addr)
	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			logging.Errorf("accept 失败: %v", err)
			continue
		}
		go s.serveConn(protocol.TuneConn(conn))
	}
}

// Shutdown 关闭监听器并断开所有客户端。
func (s *Server) Shutdown() {
	if s.listener != nil {
		s.listener.Close()
	}
	s.mu.Lock()
	clients := make([]*Client, 0, len(s.clients))
	for _, c := range s.clients {
		clients = append(clients, c)
	}
	s.mu.Unlock()
	for _, c := range clients {
		c.Close()
	}
}

// serveConn 根据首帧类型分流：hello=控制连接，new_conn=TCP 数据连接，
// udp_start=UDP 中继连接。
func (s *Server) serveConn(conn net.Conn) {
	conn.SetReadDeadline(time.Now().Add(handshakeTimeout))
	kind, payload, err := protocol.ReadFrame(conn)
	conn.SetReadDeadline(time.Time{})
	if err != nil {
		conn.Close()
		return
	}
	if kind != protocol.KindControl {
		conn.Close()
		return
	}
	var m protocol.Message
	if err := json.Unmarshal(payload, &m); err != nil {
		conn.Close()
		return
	}
	switch m.Type {
	case protocol.TypeHello:
		s.serveClient(conn, &m)
	case protocol.TypeNewConn:
		s.serveDataConn(conn, &m)
	case protocol.TypeUDPStart:
		s.serveUDPRelay(conn, &m)
	default:
		logging.Debugf("收到未知消息类型: %s", m.Type)
		conn.Close()
	}
}

// serveClient 处理客户端控制连接：认证、注册、设置隧道并维持连接。
func (s *Server) serveClient(conn net.Conn, hello *protocol.Message) {
	if hello.Token != s.cfg.Token {
		protocol.WriteControl(conn, &protocol.Message{
			Type:  protocol.TypeHelloAck,
			OK:    false,
			Error: "invalid token",
		})
		conn.Close()
		logging.Warnf("客户端 %q 认证失败：token 不匹配", hello.Name)
		return
	}
	if hello.Name == "" {
		hello.Name = "default"
	}

	cc := protocol.NewControlConn(conn,
		time.Duration(s.cfg.HeartbeatInterval)*time.Second,
		time.Duration(s.cfg.HeartbeatTimeout)*time.Second)

	client := s.registerClient(hello.Name, cc, hello.Tunnels)
	if client == nil {
		return
	}
	defer s.removeClient(client)
	defer s.teardownClient(client)

	go s.clientReadLoop(client)
	go cc.KeepAlive(client.Done())

	<-client.Done()
	logging.Infof("客户端 %q 已断开", hello.Name)
}

// registerClient 在生命周期锁内完成“关闭同名旧连接 → 注册新连接 → 建立隧道监听”。
//
// 这三步必须在同一个临界区里做完。客户端断线后 3 秒内就会重连，而服务端往往还没
// 察觉旧 TCP 连接已死（NAT/代理静默丢包），于是出现同名“重复连接”。旧连接的
// 监听器是异步关闭的，若新连接在此之后才 listen 同一端口，就会拿到
// EADDRINUSE；此时新连接虽被注册、控制连接也保持心跳，但没有任何隧道监听器，
// 表现为“客户端显示已连接、隧道却完全不通”，直到下一次重连才恢复。
func (s *Server) registerClient(name string, cc *protocol.ControlConn, tunnels []protocol.Tunnel) *Client {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()

	if old, ok := s.clients[name]; ok {
		logging.Warnf("客户端 %q 重复连接，关闭旧连接", name)
		old.Close()
		s.teardownClient(old) // 同步等待旧连接的全部监听器关闭，释放端口
	}

	client := &Client{
		name:         name,
		conn:         cc,
		connectedAt:  time.Now(),
		tunnels:      make(map[string]*Tunnel),
		done:         make(chan struct{}),
		teardownDone: make(chan struct{}),
	}
	s.mu.Lock()
	s.clients[name] = client
	s.mu.Unlock()

	if err := cc.Send(&protocol.Message{Type: protocol.TypeHelloAck, OK: true}); err != nil {
		client.Close()
		s.removeClient(client)
		return nil
	}
	logging.Infof("客户端 %q 已连接，注册 %d 个隧道", name, len(tunnels))

	for _, t := range tunnels {
		s.setupTunnelWithRetry(client, t)
	}
	return client
}

// removeClient 从注册表中移除客户端。只删除仍指向 c 的条目：
// 旧连接的清理晚于新连接注册时，不能把同名的活跃新连接一并删掉。
func (s *Server) removeClient(c *Client) {
	s.mu.Lock()
	if s.clients[c.name] == c {
		delete(s.clients, c.name)
	}
	s.mu.Unlock()
}

// setupTunnelWithRetry 建立一条隧道监听：首次同步尝试，失败后在后台按指数退避重试，
// 直到成功或客户端断开。单次监听失败不能直接放弃，否则该隧道会一直不可用。
func (s *Server) setupTunnelWithRetry(c *Client, t protocol.Tunnel) {
	err := s.setupTunnel(c, t)
	if err == nil {
		return
	}
	logging.Errorf("客户端 %q 隧道 %s 设置失败，将在后台重试: %v", c.name, t.Name, err)
	go func() {
		delay := time.Second
		for {
			select {
			case <-c.Done():
				return
			case <-time.After(delay):
			}
			err := s.setupTunnel(c, t)
			if err == nil {
				return
			}
			logging.Warnf("客户端 %q 隧道 %s 重试失败: %v", c.name, t.Name, err)
			if delay < 30*time.Second {
				delay *= 2
			}
		}
	}()
}

// lookupClient 按名称查找客户端。
func (s *Server) lookupClient(name string) *Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.clients[name]
}

// clientReadLoop 读取控制连接上的客户端消息。
func (s *Server) clientReadLoop(c *Client) {
	defer c.Close()
	for {
		m, err := protocol.ReadControl(c.conn.RawConn())
		if err != nil {
			return
		}
		c.conn.Touch()
		switch m.Type {
		case protocol.TypeHeartbeat:
			c.conn.Send(&protocol.Message{Type: protocol.TypeHeartbeatAck})
		case protocol.TypeHeartbeatAck:
			// 无需处理
		default:
			logging.Debugf("忽略来自 %q 的未知消息: %s", c.name, m.Type)
		}
	}
}

// setupTunnel 根据隧道配置建立对应的监听器。
func (s *Server) setupTunnel(c *Client, t protocol.Tunnel) error {
	c.tunnelsMu.Lock()
	defer c.tunnelsMu.Unlock()
	// 在锁内检查连接状态：teardownClient 也要拿这把锁，因此要么它先清空 map
	// （此后不再创建监听器），要么本次创建的监听器会被它收走关闭，不会泄漏。
	select {
	case <-c.Done():
		return fmt.Errorf("客户端已断开")
	default:
	}
	if _, exists := c.tunnels[t.Name]; exists {
		return fmt.Errorf("隧道名称重复: %s", t.Name)
	}
	tun := &Tunnel{
		name:       t.Name,
		typ:        t.Type,
		localIP:    t.LocalIP,
		localPort:  t.LocalPort,
		remotePort: t.RemotePort,
	}
	switch t.Type {
	case protocol.TunnelTCP, protocol.TunnelRDP:
		tun.pending = make(chan net.Conn, pendingQueueCap)
		ln, err := net.Listen("tcp", net.JoinHostPort("0.0.0.0", strconv.Itoa(t.RemotePort)))
		if err != nil {
			return err
		}
		tun.tcpListener = ln
		go s.tcpAcceptLoop(c, tun)
	case protocol.TunnelUDP:
		pc, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4zero, Port: t.RemotePort})
		if err != nil {
			return err
		}
		tun.udpListener = pc
		tun.udpSessions = make(map[uint32]string)
		tun.udpByAddr = make(map[string]uint32)
		tun.udpLastSeen = make(map[uint32]time.Time)
		go s.udpReadLoop(c, tun)
		go s.udpSessionCleaner(c, tun)
	default:
		return fmt.Errorf("不支持的隧道类型: %s", t.Type)
	}
	c.tunnels[t.Name] = tun
	logging.Infof("隧道 %s/%s (%s) 监听端口 %d", c.name, tun.name, tun.typ, tun.remotePort)
	return nil
}

// teardownClient 关闭客户端的所有隧道监听器并排空待处理连接。
// 幂等：并发调用会阻塞到第一轮清理完成（teardownDone 关闭），
// 因此同名客户端重连时可以放心地同步等待旧连接的端口完全释放。
func (s *Server) teardownClient(c *Client) {
	c.teardownOnce.Do(func() {
		defer close(c.teardownDone)
		s.teardownClientOnce(c)
	})
}

func (s *Server) teardownClientOnce(c *Client) {
	c.tunnelsMu.Lock()
	tunnels := make([]*Tunnel, 0, len(c.tunnels))
	for _, t := range c.tunnels {
		tunnels = append(tunnels, t)
	}
	c.tunnels = make(map[string]*Tunnel)
	c.tunnelsMu.Unlock()

	for _, t := range tunnels {
		if t.tcpListener != nil {
			t.tcpListener.Close()
		}
		if t.udpListener != nil {
			t.udpListener.Close()
		}
		t.udpRelayMu.Lock()
		if t.udpRelay != nil {
			t.udpRelay.Close()
			t.udpRelay = nil
		}
		t.udpRelayMu.Unlock()
		// 排空 TCP 待处理连接
		for {
			select {
			case conn := <-t.pending:
				conn.Close()
			default:
				goto drained
			}
		}
	drained:
		logging.Infof("隧道 %s/%s 已关闭", c.name, t.name)
	}
}
