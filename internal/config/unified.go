package config

import (
	"encoding/json"
	"fmt"
	"os"
)

// 统一配置文件（nptunnel.json）的角色取值，与服务端 service.Role 保持一致
// （config 不 import service 以避免循环依赖）。
const (
	ModeServer = "server"
	ModeClient = "client"
)

// Config 是统一配置文件（nptunnel.json）的结构：一个文件同时承载服务端与客户端
// 配置，Mode 决定本次运行采用哪个角色（服务端 / 客户端）。
// 双击 / 无参数运行时自动读取本文件；尚未配置时通过 Web 向导写入。
type Config struct {
	Mode   string       `json:"mode"` // "server" | "client"；空 = 尚未完成初始配置
	Server ServerConfig `json:"server"`
	Client ClientConfig `json:"client"`
}

// DefaultUnified 返回统一配置默认值（两端均取各自默认，Mode 为空）。
func DefaultUnified() *Config {
	return &Config{
		Server: *DefaultServer(),
		Client: *DefaultClient(),
	}
}

// Load 从 JSON 文件加载统一配置。Mode 非空时仅校验对应角色分片；
// Mode 为空表示尚未初始配置，跳过严格校验（允许向导写半成品）。
func (c *Config) Load(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取配置失败: %w", err)
	}
	def := DefaultUnified()
	if err := json.Unmarshal(data, def); err != nil {
		return fmt.Errorf("解析配置失败: %w", err)
	}
	*c = *def
	if def.Mode == "" {
		return nil
	}
	switch def.Mode {
	case ModeServer:
		return def.Server.validate()
	case ModeClient:
		return def.Client.validate()
	default:
		return fmt.Errorf("未知的 mode %q（应为 server 或 client）", def.Mode)
	}
}

// Role 返回运行角色；Mode 为空或非法时报错。
func (c *Config) Role() (string, error) {
	switch c.Mode {
	case ModeServer:
		return ModeServer, nil
	case ModeClient:
		return ModeClient, nil
	case "":
		return "", fmt.Errorf("尚未完成初始配置（nptunnel.json 缺少 mode），请先通过 Web 配置向导设置")
	default:
		return "", fmt.Errorf("未知的 mode %q（应为 server 或 client）", c.Mode)
	}
}

// LoadUnifiedPartial 从文件加载统一配置；文件不存在、缺失或 mode 非法时仍返回
// 可用的默认配置（尽量沿用现有值），供配置向导预填与更新使用。
func LoadUnifiedPartial(path string) *Config {
	cur := DefaultUnified()
	if _, err := os.Stat(path); err == nil {
		_ = cur.Load(path) // 尽力加载，错误回退到默认值
	}
	return cur
}

// UpdateUnifiedRole 校验并替换统一配置文件中指定角色的分片（token/web_token 按
// 掩码规则保留现有值），保留另一分片与 mode，原子写回磁盘。
// 供运行中的监控面板保存配置使用。
func UpdateUnifiedRole(path, section string, data []byte) error {
	cur := LoadUnifiedPartial(path)
	if err := applySection(cur, section, data); err != nil {
		return err
	}
	return WriteConfigAtomic(path, cur)
}

// SetupUnified 供初始配置向导使用：写入指定角色分片并设置 mode，原子写回磁盘。
func SetupUnified(path, role string, data []byte) (*Config, error) {
	cur := LoadUnifiedPartial(path)
	if err := applySection(cur, role, data); err != nil {
		return nil, err
	}
	cur.Mode = role
	if err := WriteConfigAtomic(path, cur); err != nil {
		return nil, err
	}
	return cur, nil
}

// applySection 校验并应用 data 到 cur 的指定角色分片。
func applySection(cur *Config, section string, data []byte) error {
	switch section {
	case ModeServer:
		next, err := ValidateServerJSON(&cur.Server, data)
		if err != nil {
			return err
		}
		cur.Server = *next
	case ModeClient:
		next, err := ValidateClientJSON(&cur.Client, data)
		if err != nil {
			return err
		}
		cur.Client = *next
	default:
		return fmt.Errorf("未知配置分片 %q（应为 server 或 client）", section)
	}
	return nil
}
