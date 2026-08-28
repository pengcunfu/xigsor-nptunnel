package client

import (
	"net"
	"strconv"
	"time"

	"nptunnel/internal/config"
	"nptunnel/internal/logging"
	"nptunnel/internal/protocol"
)

// handleOpenTunnel 处理服务端下发的开隧道请求（TCP 类型）。
func (c *Client) handleOpenTunnel(sess *session, name string) {
	var tcfg *config.TunnelConfig
	for i := range c.cfg.Tunnels {
		if c.cfg.Tunnels[i].Name == name {
			tcfg = &c.cfg.Tunnels[i]
			break
		}
	}
	if tcfg == nil || (tcfg.Type != protocol.TunnelTCP && tcfg.Type != protocol.TunnelRDP) {
		return
	}
	go c.serveTCPConn(sess, tcfg)
}

// serveTCPConn 为一次用户连接建立本地服务连接与服务端数据连接并转发。
func (c *Client) serveTCPConn(sess *session, tcfg *config.TunnelConfig) {
	localAddr := net.JoinHostPort(tcfg.LocalIP, strconv.Itoa(tcfg.LocalPort))
	local, err := net.DialTimeout("tcp", localAddr, localTimeout)
	if err != nil {
		// 打开数据连接并向服务端报告错误，服务端会关闭用户连接。
		c.openDataConn(sess, tcfg.Name, "connect local "+localAddr+": "+err.Error())
		return
	}
	if tcfg.Type == protocol.TunnelRDP {
		protocol.TuneRDPConn(local)
	} else {
		protocol.TuneConn(local)
	}
	dc, err := c.openDataConn(sess, tcfg.Name, "")
	if err != nil {
		local.Close()
		logging.Debugf("隧道 %s 打开数据连接失败: %v", tcfg.Name, err)
		return
	}
	logging.Debugf("隧道 %s 转发中: 用户 <-> %s", tcfg.Name, localAddr)
	st := c.getTunnelStats(tcfg.Name)
	st.active.Add(1)
	defer st.active.Add(-1)
	// Pipe(local=内网服务, dc=服务端数据连接)：AB=内网->用户(bytes_out)，BA=用户->内网(bytes_in)
	if tcfg.Type == protocol.TunnelRDP {
		protocol.PipeRDPCounted(local, dc, &st.flow)
	} else {
		protocol.PipeCounted(local, dc, &st.flow)
	}
}

// openDataConn 向服务端建立一个数据连接并发送 new_conn 握手消息。
func (c *Client) openDataConn(sess *session, tunnel, errMsg string) (net.Conn, error) {
	addr := net.JoinHostPort(c.cfg.ServerAddr, strconv.Itoa(c.cfg.ServerPort))
	dc, err := net.DialTimeout("tcp", addr, localTimeout)
	if err != nil {
		return nil, err
	}
	protocol.TuneConn(dc)
	dc.SetWriteDeadline(time.Now().Add(localTimeout))
	msg := &protocol.Message{Type: protocol.TypeNewConn, Name: c.cfg.Name, Tunnel: tunnel, Error: errMsg}
	if err := protocol.WriteControl(dc, msg); err != nil {
		dc.Close()
		return nil, err
	}
	dc.SetWriteDeadline(time.Time{})
	return dc, nil
}
