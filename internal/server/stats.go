package server

import "time"

// TunnelStats 是监控面板展示的单条隧道统计。
type TunnelStats struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	RemotePort  int    `json:"remote_port"`
	BytesIn     int64  `json:"bytes_in"`  // 公网用户 -> 内网服务
	BytesOut    int64  `json:"bytes_out"` // 内网服务 -> 公网用户
	ActiveConns int64  `json:"active_connections"`
	UDPSessions int    `json:"udp_sessions"`
	Pending     int    `json:"pending"` // TCP 待配对用户连接数
}

// ClientStats 是监控面板展示的单个客户端统计。
type ClientStats struct {
	Name        string        `json:"name"`
	ConnectedAt string        `json:"connected_at"`
	Tunnels     []TunnelStats `json:"tunnels"`
}

// ServerStats 是服务端监控面板的统计负载。
type ServerStats struct {
	ConfigPath string        `json:"config_path"`
	BindAddr   string        `json:"bind_addr"`
	BindPort   int           `json:"bind_port"`
	Clients    []ClientStats `json:"clients"`
}

// Stats 生成服务端当前运行状态的快照（客户端与隧道均取自实时状态）。
func (s *Server) Stats() *ServerStats {
	out := &ServerStats{
		ConfigPath: s.cfgPath,
		BindAddr:   s.cfg.BindAddr,
		BindPort:   s.cfg.BindPort,
		Clients:    []ClientStats{},
	}

	s.mu.Lock()
	clients := make([]*Client, 0, len(s.clients))
	for _, c := range s.clients {
		clients = append(clients, c)
	}
	s.mu.Unlock()

	for _, c := range clients {
		cs := ClientStats{
			Name:        c.name,
			ConnectedAt: c.connectedAt.Format(time.RFC3339),
			Tunnels:     []TunnelStats{},
		}
		c.tunnelsMu.Lock()
		tunnels := make([]*Tunnel, 0, len(c.tunnels))
		for _, t := range c.tunnels {
			tunnels = append(tunnels, t)
		}
		c.tunnelsMu.Unlock()
		for _, t := range tunnels {
			cs.Tunnels = append(cs.Tunnels, tunnelStats(t))
		}
		out.Clients = append(out.Clients, cs)
	}
	return out
}

// tunnelStats 生成单条隧道的统计快照。
func tunnelStats(t *Tunnel) TunnelStats {
	t.udpSessMu.Lock()
	udpSessions := len(t.udpSessions)
	t.udpSessMu.Unlock()
	return TunnelStats{
		Name:        t.name,
		Type:        t.typ,
		RemotePort:  t.remotePort,
		BytesIn:     t.stats.AB.Load() + t.udpBytesIn.Load(),
		BytesOut:    t.stats.BA.Load() + t.udpBytesOut.Load(),
		ActiveConns: t.activeConns.Load(),
		UDPSessions: udpSessions,
		Pending:     len(t.pending),
	}
}
