// Package config 负责加载与校验 nptunnel 的 TOML 配置文件。
// 配置文件使用 TOML 格式（server.toml / client.toml）；
// 监控面板与运行中保存配置的 Web 表单仍以 JSON 交互（见 save.go）。
package config

import (
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"
)

// TunnelConfig 描述一条穿透隧道。
type TunnelConfig struct {
	Name       string `json:"name" toml:"name"`
	Type       string `json:"type" toml:"type"` // tcp | udp
	LocalIP    string `json:"local_ip" toml:"local_ip"`
	LocalPort  int    `json:"local_port" toml:"local_port"`
	RemotePort int    `json:"remote_port" toml:"remote_port"`
}

// ServerConfig 是服务端配置。
type ServerConfig struct {
	BindAddr          string `json:"bind_addr" toml:"bind_addr"`
	BindPort          int    `json:"bind_port" toml:"bind_port"`
	Token             string `json:"token" toml:"token"`
	HeartbeatInterval int    `json:"heartbeat_interval" toml:"heartbeat_interval"` // 秒
	HeartbeatTimeout  int    `json:"heartbeat_timeout" toml:"heartbeat_timeout"`   // 秒
	LogLevel          string `json:"log_level" toml:"log_level"`

	// Web 监控面板
	WebEnabled bool   `json:"web_enabled" toml:"web_enabled"`
	WebAddr    string `json:"web_addr" toml:"web_addr"`
	WebPort    int    `json:"web_port" toml:"web_port"`
	WebToken   string `json:"web_token" toml:"web_token"` // 面板访问令牌（空 = 无鉴权）
}

// DefaultServer 返回服务端默认配置。
func DefaultServer() *ServerConfig {
	return &ServerConfig{
		BindAddr:          "0.0.0.0",
		BindPort:          7000,
		Token:             "",
		HeartbeatInterval: 10,
		HeartbeatTimeout:  30,
		LogLevel:          "info",
		WebEnabled:        true,
		WebAddr:           "0.0.0.0",
		WebPort:           7001,
		WebToken:          "",
	}
}

// Load 从 TOML 文件加载配置，缺失字段使用默认值。
func (c *ServerConfig) Load(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取配置失败: %w", err)
	}
	def := DefaultServer()
	if err := toml.Unmarshal(data, def); err != nil {
		return fmt.Errorf("解析配置失败: %w", err)
	}
	*c = *def
	return c.validate()
}

func (c *ServerConfig) validate() error {
	if c.Token == "" {
		return fmt.Errorf("token 不能为空，请设置一个强随机令牌")
	}
	if c.BindPort <= 0 || c.BindPort > 65535 {
		return fmt.Errorf("无效的 bind_port: %d", c.BindPort)
	}
	if err := validateHeartbeat(c.HeartbeatInterval, c.HeartbeatTimeout); err != nil {
		return err
	}
	if err := validateWeb(c.WebEnabled, c.WebAddr, c.WebPort, c.BindPort); err != nil {
		return err
	}
	return nil
}

// validateWeb 校验监控面板字段；port 不得与业务端口（rolePort）相同。
func validateWeb(enabled bool, addr string, port, rolePort int) error {
	if !enabled {
		return nil
	}
	if port <= 0 || port > 65535 {
		return fmt.Errorf("无效的 web_port: %d", port)
	}
	if addr == "" {
		return fmt.Errorf("web_addr 不能为空")
	}
	if port == rolePort {
		return fmt.Errorf("web_port 不能与业务端口相同: %d", port)
	}
	return nil
}

// ClientConfig 是客户端配置。
type ClientConfig struct {
	ServerAddr        string         `json:"server_addr" toml:"server_addr"`
	ServerPort        int            `json:"server_port" toml:"server_port"`
	Token             string         `json:"token" toml:"token"`
	Name              string         `json:"name" toml:"name"`
	ReconnectDelay    int            `json:"reconnect_delay" toml:"reconnect_delay"` // 秒
	HeartbeatInterval int            `json:"heartbeat_interval" toml:"heartbeat_interval"`
	HeartbeatTimeout  int            `json:"heartbeat_timeout" toml:"heartbeat_timeout"`
	Tunnels           []TunnelConfig `json:"tunnels" toml:"tunnels"`
	LogLevel          string         `json:"log_level" toml:"log_level"`

	// Web 监控面板
	WebEnabled bool   `json:"web_enabled" toml:"web_enabled"`
	WebAddr    string `json:"web_addr" toml:"web_addr"`
	WebPort    int    `json:"web_port" toml:"web_port"`
	WebToken   string `json:"web_token" toml:"web_token"` // 面板访问令牌（空 = 无鉴权）
}

// DefaultClient 返回客户端默认配置。
func DefaultClient() *ClientConfig {
	return &ClientConfig{
		ServerAddr:        "127.0.0.1",
		ServerPort:        7000,
		Token:             "",
		Name:              "default",
		ReconnectDelay:    3,
		HeartbeatInterval: 10,
		HeartbeatTimeout:  30,
		LogLevel:          "info",
		WebEnabled:        true,
		WebAddr:           "127.0.0.1",
		WebPort:           7002,
		WebToken:          "",
	}
}

// Load 从 TOML 文件加载客户端配置，缺失字段使用默认值。
func (c *ClientConfig) Load(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取配置失败: %w", err)
	}
	def := DefaultClient()
	if err := toml.Unmarshal(data, def); err != nil {
		return fmt.Errorf("解析配置失败: %w", err)
	}
	*c = *def
	return c.validate()
}

func (c *ClientConfig) validate() error {
	if c.Token == "" {
		return fmt.Errorf("token 不能为空，必须与服务端一致")
	}
	if c.ServerPort <= 0 || c.ServerPort > 65535 {
		return fmt.Errorf("无效的 server_port: %d", c.ServerPort)
	}
	seen := map[string]bool{}
	for i := range c.Tunnels {
		t := &c.Tunnels[i]
		if t.Name == "" {
			return fmt.Errorf("隧道 %d 缺少 name", i+1)
		}
		if seen[t.Name] {
			return fmt.Errorf("隧道名称重复: %s", t.Name)
		}
		seen[t.Name] = true
		switch t.Type {
		case "tcp", "udp", "rdp":
		default:
			return fmt.Errorf("隧道 %s 的类型 %q 不受支持（仅支持 tcp/udp/rdp）", t.Name, t.Type)
		}
		// rdp 面向 Windows 远程桌面：本地端口默认 3389，未指定远端端口时也默认 3389。
		if t.Type == "rdp" {
			if t.LocalPort == 0 {
				t.LocalPort = 3389
			}
			if t.RemotePort == 0 {
				t.RemotePort = 3389
			}
		}
		if t.LocalPort <= 0 || t.LocalPort > 65535 {
			return fmt.Errorf("隧道 %s 的 local_port 无效: %d", t.Name, t.LocalPort)
		}
		if t.RemotePort <= 0 || t.RemotePort > 65535 {
			return fmt.Errorf("隧道 %s 的 remote_port 无效: %d", t.Name, t.RemotePort)
		}
		if t.LocalIP == "" {
			t.LocalIP = "127.0.0.1"
		}
	}
	if err := validateHeartbeat(c.HeartbeatInterval, c.HeartbeatTimeout); err != nil {
		return err
	}
	return validateWeb(c.WebEnabled, c.WebAddr, c.WebPort, c.ServerPort)
}

// validateHeartbeat 校验心跳参数合法性。
func validateHeartbeat(interval, timeout int) error {
	if interval < 1 {
		return fmt.Errorf("heartbeat_interval 必须大于 0")
	}
	if timeout <= interval {
		return fmt.Errorf("heartbeat_timeout 必须大于 heartbeat_interval")
	}
	return nil
}
