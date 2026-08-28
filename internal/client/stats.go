package client

import (
	"net"
	"strconv"
	"sync/atomic"
	"time"

	"nptunnel/internal/protocol"
)

// tunnelStats 是客户端单条隧道的实时统计。
type tunnelStats struct {
	flow   protocol.FlowStats
	active atomic.Int64
	udpIn  atomic.Int64
	udpOut atomic.Int64
}

// getTunnelStats 获取（必要时创建）指定隧道的统计对象。
func (c *Client) getTunnelStats(name string) *tunnelStats {
	c.statsMu.Lock()
	defer c.statsMu.Unlock()
	st, ok := c.tcpStats[name]
	if !ok {
		st = &tunnelStats{}
		c.tcpStats[name] = st
	}
	return st
}

func (c *Client) snapshotTunnelStats(name string) *tunnelStats {
	c.statsMu.Lock()
	defer c.statsMu.Unlock()
	return c.tcpStats[name]
}

// TunnelStats 是监控面板展示的单条隧道统计。
type TunnelStats struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	LocalAddr   string `json:"local_addr"`
	BytesIn     int64  `json:"bytes_in"`  // 公网用户 -> 内网服务
	BytesOut    int64  `json:"bytes_out"` // 内网服务 -> 公网用户
	ActiveConns int64  `json:"active_connections"`
	UDPSessions int    `json:"udp_sessions"`
}

// ClientStats 是客户端监控面板的统计负载。
type ClientStats struct {
	ConfigPath     string        `json:"config_path"`
	ServerAddr     string        `json:"server_addr"`
	ServerPort     int           `json:"server_port"`
	Name           string        `json:"name"`
	Connected      bool          `json:"connected"`
	ConnectedAt    string        `json:"connected_at,omitempty"`
	ReconnectCount int64         `json:"reconnect_count"`
	Tunnels        []TunnelStats `json:"tunnels"`
}

// Stats 生成客户端当前运行状态的快照。
func (c *Client) Stats() *ClientStats {
	out := &ClientStats{
		ConfigPath:     c.configPath,
		ServerAddr:     c.cfg.ServerAddr,
		ServerPort:     c.cfg.ServerPort,
		Name:           c.cfg.Name,
		ReconnectCount: c.reconnectCount.Load(),
		Tunnels:        []TunnelStats{},
	}
	c.mu.Lock()
	out.Connected = c.sess != nil
	udpCounts := make(map[string]int, len(c.udpSessions))
	for name, m := range c.udpSessions {
		udpCounts[name] = len(m)
	}
	c.mu.Unlock()
	if at := c.connectedAt.Load(); at > 0 {
		out.ConnectedAt = time.Unix(0, at).Format(time.RFC3339)
	}

	// 以配置中的隧道为基准，合并实时流量统计（无流量的隧道也展示）。
	for i := range c.cfg.Tunnels {
		t := &c.cfg.Tunnels[i]
		ts := TunnelStats{
			Name:      t.Name,
			Type:      t.Type,
			LocalAddr: net.JoinHostPort(t.LocalIP, strconv.Itoa(t.LocalPort)),
		}
		if st := c.snapshotTunnelStats(t.Name); st != nil {
			ts.BytesIn = st.flow.BA.Load() + st.udpIn.Load()   // 用户->内网
			ts.BytesOut = st.flow.AB.Load() + st.udpOut.Load() // 内网->用户
			ts.ActiveConns = st.active.Load()
		}
		ts.UDPSessions = udpCounts[t.Name]
		out.Tunnels = append(out.Tunnels, ts)
	}
	return out
}
