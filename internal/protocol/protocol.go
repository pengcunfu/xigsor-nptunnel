// Package protocol 定义 nptunnel 客户端与服务端之间的通信协议。
//
// 所有连接（控制连接、TCP 数据连接、UDP 中继连接）使用统一的帧格式：
//
//	[4 字节长度][1 字节类型][长度字节的载荷]
//
// 长度字段为大端序，表示载荷字节数；类型字段区分控制消息与 UDP 数据包。
// TCP 数据连接在完成 new_conn 握手后，直接传输原始字节流（无帧封装），
// 以获得最大转发吞吐。
package protocol

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// 帧载荷类型。
const (
	// KindControl 表示 JSON 控制消息。
	KindControl byte = 1
	// KindUDP 表示 UDP 数据包，载荷格式为 [4 字节 sessionID][UDP 数据]。
	KindUDP byte = 2
)

// 控制消息类型。
const (
	TypeHello        = "hello"
	TypeHelloAck     = "hello_ack"
	TypeHeartbeat    = "heartbeat"
	TypeHeartbeatAck = "heartbeat_ack"
	TypeOpenTunnel   = "open_tunnel"
	TypeNewConn      = "new_conn"
	TypeUDPStart     = "udp_start"
)

// 隧道类型。
const (
	TunnelTCP = "tcp"
	TunnelUDP = "udp"
	TunnelRDP = "rdp"
)

// MaxFrameSize 限制单帧最大字节数，防止异常数据导致内存膨胀。
const MaxFrameSize = 64 * 1024 * 1024

const (
	// socketBufferSize 是数据连接的收发缓冲区大小（字节），
	// 提升高带宽-延迟积（BDP）链路的吞吐。
	socketBufferSize = 1 << 20 // 1 MiB
	// copyBufferSize 是 Pipe 转发时单次拷贝的缓冲区大小（io.Copy 默认为 32KB）。
	copyBufferSize = 128 * 1024
	// rdpSocketBufferSize 是 RDP 隧道连接的收发缓冲区大小（字节）。
	// RDP 是交互式协议，256KiB 足以吸收网络抖动，且比 1MiB 大缓冲延迟更低。
	rdpSocketBufferSize = 256 << 10
	// rdpCopyBufferSize 是 RDP 隧道专用的转发拷贝缓冲（字节）。
	// 用更小的缓冲降低单次 Read 的批量聚合，配合禁用 Nagle 让键盘/鼠标输入
	// 与屏幕刷新更快到达对端。
	rdpCopyBufferSize = 32 * 1024
)

// Tunnel 描述一条穿透隧道（随 hello 消息上报给服务端）。
type Tunnel struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	LocalIP    string `json:"local_ip"`
	LocalPort  int    `json:"local_port"`
	RemotePort int    `json:"remote_port"`
}

// Message 是控制通道上的 JSON 消息。
type Message struct {
	Type    string   `json:"type"`
	Name    string   `json:"name,omitempty"`    // hello/new_conn/udp_start：客户端名称
	Token   string   `json:"token,omitempty"`   // hello：认证令牌
	Tunnels []Tunnel `json:"tunnels,omitempty"` // hello：注册的隧道列表
	OK      bool     `json:"ok,omitempty"`      // hello_ack：是否成功
	Error   string   `json:"error,omitempty"`   // hello_ack/new_conn：错误描述
	Tunnel  string   `json:"tunnel,omitempty"`  // open_tunnel/new_conn/udp_start：隧道名
}

// WriteFrame 向 w 写入一帧。
func WriteFrame(w io.Writer, kind byte, payload []byte) error {
	if len(payload) > MaxFrameSize {
		return errors.New("frame payload too large")
	}
	var hdr [5]byte
	binary.BigEndian.PutUint32(hdr[:4], uint32(len(payload)))
	hdr[4] = kind
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

// ReadFrame 从 r 读取一帧。
func ReadFrame(r io.Reader) (kind byte, payload []byte, err error) {
	var hdr [5]byte
	if _, err = io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(hdr[:4])
	if n > MaxFrameSize {
		return 0, nil, fmt.Errorf("frame too large: %d", n)
	}
	payload = make([]byte, n)
	if _, err = io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}
	return hdr[4], payload, nil
}

// WriteControl 向 w 写入一条 JSON 控制消息帧。
func WriteControl(w io.Writer, m *Message) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return WriteFrame(w, KindControl, b)
}

// ReadControl 从 r 读取一条 JSON 控制消息帧。
func ReadControl(r io.Reader) (*Message, error) {
	kind, payload, err := ReadFrame(r)
	if err != nil {
		return nil, err
	}
	if kind != KindControl {
		return nil, fmt.Errorf("unexpected frame kind %d", kind)
	}
	var m Message
	if err := json.Unmarshal(payload, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// EncodeUDP 将 sessionID 与 UDP 数据编码为 KindUDP 帧载荷。
func EncodeUDP(sessionID uint32, data []byte) []byte {
	b := make([]byte, 4+len(data))
	binary.BigEndian.PutUint32(b, sessionID)
	copy(b[4:], data)
	return b
}

// DecodeUDP 解析 KindUDP 帧载荷，返回 sessionID 与 UDP 数据。
func DecodeUDP(payload []byte) (sessionID uint32, data []byte, err error) {
	if len(payload) < 4 {
		return 0, nil, errors.New("udp payload too short")
	}
	return binary.BigEndian.Uint32(payload[:4]), payload[4:], nil
}

// ControlConn 包装一条控制连接：提供线程安全的发送、心跳保活与
// 活跃度检测（双方周期性发送 heartbeat，超时未收到任何帧即判定断开）。
type ControlConn struct {
	conn     net.Conn
	writeMu  sync.Mutex
	lastRead atomic.Int64 // 最近一次收到帧的时间（unix nano）
	interval time.Duration
	timeout  time.Duration
	// writeTimeout 限制单次控制消息写入的最长时间。对端失联（链路静默丢包）时
	// Write 可能长期阻塞；不设上限会让 KeepAlive 卡死在 Send 里，永远走不到
	// 超时判定，连接就此僵死、无法重连。
	writeTimeout time.Duration
	closed       atomic.Bool
	closeOnce    sync.Once
	done         chan struct{}
}

// NewControlConn 创建控制连接包装器。interval 或 timeout 非正数时使用安全默认值。
func NewControlConn(conn net.Conn, interval, timeout time.Duration) *ControlConn {
	if interval <= 0 {
		interval = 10 * time.Second
	}
	if timeout <= 0 || timeout <= interval {
		timeout = 3 * interval
	}
	c := &ControlConn{
		conn:         conn,
		interval:     interval,
		timeout:      timeout,
		writeTimeout: timeout,
		done:         make(chan struct{}),
	}
	c.lastRead.Store(time.Now().UnixNano())
	return c
}

// Touch 记录收到一帧的时间。
func (c *ControlConn) Touch() { c.lastRead.Store(time.Now().UnixNano()) }

// LastSeen 返回最近一次收到帧的时间。
func (c *ControlConn) LastSeen() time.Time { return time.Unix(0, c.lastRead.Load()) }

// Send 线程安全地发送一条控制消息。
func (c *ControlConn) Send(m *Message) error {
	if c.closed.Load() {
		return net.ErrClosed
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	// 写超时防止对端失联时 Send 永久阻塞（见 writeTimeout 注释）。
	_ = c.conn.SetWriteDeadline(time.Now().Add(c.writeTimeout))
	err := WriteControl(c.conn, m)
	_ = c.conn.SetWriteDeadline(time.Time{})
	return err
}

// RawConn 返回底层网络连接（供读循环直接读取）。
func (c *ControlConn) RawConn() net.Conn { return c.conn }

// Done 返回一个在连接关闭时被关闭的通道。
func (c *ControlConn) Done() <-chan struct{} { return c.done }

// Close 关闭底层连接（幂等）。
func (c *ControlConn) Close() {
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		close(c.done)
		c.conn.Close()
	})
}

// KeepAlive 周期性发送心跳并检测超时，stop 关闭或连接死亡时退出。
func (c *ControlConn) KeepAlive(stop <-chan struct{}) {
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-c.Done():
			return
		case <-ticker.C:
			if time.Since(c.LastSeen()) > c.timeout {
				c.Close()
				return
			}
			if err := c.Send(&Message{Type: TypeHeartbeat}); err != nil {
				c.Close()
				return
			}
		}
	}
}

// TuneConn 对 TCP 连接应用代理性能优化：
//   - 禁用 Nagle 算法，降低交互式小包的排队延迟；
//   - 启用 TCP KeepAlive，及时清理失效连接；
//   - 增大收发缓冲区，提升高带宽-延迟积链路的吞吐。
//
// 非 TCP 连接（如 UDP）原样返回。
func TuneConn(conn net.Conn) net.Conn {
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
		_ = tc.SetKeepAlive(true)
		_ = tc.SetKeepAlivePeriod(30 * time.Second)
		_ = tc.SetReadBuffer(socketBufferSize)
		_ = tc.SetWriteBuffer(socketBufferSize)
	}
	return conn
}

// TuneRDPConn 对 RDP 隧道的数据连接应用专用调优，面向 Windows 远程桌面
// 这类交互式、低延迟协议：
//   - 禁用 Nagle（小包即时发出，降低键盘/鼠标/画面刷新延迟）；
//   - 启用 TCP KeepAlive，且间隔更短（15s），及时清理 RDP 断开后的死连接；
//   - 使用 256KiB 收发缓冲，兼顾吞吐与交互延迟。
func TuneRDPConn(conn net.Conn) net.Conn {
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
		_ = tc.SetKeepAlive(true)
		_ = tc.SetKeepAlivePeriod(15 * time.Second)
		_ = tc.SetReadBuffer(rdpSocketBufferSize)
		_ = tc.SetWriteBuffer(rdpSocketBufferSize)
	}
	return conn
}

// Pipe 在 a 与 b 之间双向转发数据（不计数，保留 Linux splice 零拷贝快路径）。
func Pipe(a, b net.Conn) { pipe(a, b, nil, copyBufferSize) }
