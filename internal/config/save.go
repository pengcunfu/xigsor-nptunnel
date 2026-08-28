package config

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"
)

// TokenMask 是敏感字段（token / web_token）在面板展示时的掩码。
// 面板保存配置时，值为 TokenMask 或空字符串表示"保留现有值"。
const TokenMask = "********"

// resolveToken 解析面板提交的 token：空或掩码表示保留现有值，否则采用新值。
func resolveToken(newVal, existing string) string {
	if newVal == "" || newVal == TokenMask {
		return existing
	}
	return newVal
}

// ValidateServerJSON 校验监控面板提交的服务端配置 JSON（缺失字段取默认值），
// token/web_token 按掩码规则对 existing 解析，校验通过后返回规范化配置。
// 面板表单与 /api/* 接口仍以 JSON 交互；落盘时由 WriteConfigAtomic 转为 TOML。
func ValidateServerJSON(existing *ServerConfig, data []byte) (*ServerConfig, error) {
	next := DefaultServer()
	if err := json.Unmarshal(data, next); err != nil {
		return nil, fmt.Errorf("解析配置失败: %w", err)
	}
	next.Token = resolveToken(next.Token, existing.Token)
	next.WebToken = resolveToken(next.WebToken, existing.WebToken)
	if err := next.validate(); err != nil {
		return nil, err
	}
	return next, nil
}

// ValidateClientJSON 校验监控面板提交的客户端配置 JSON（语义同 ValidateServerJSON）。
func ValidateClientJSON(existing *ClientConfig, data []byte) (*ClientConfig, error) {
	next := DefaultClient()
	if err := json.Unmarshal(data, next); err != nil {
		return nil, fmt.Errorf("解析配置失败: %w", err)
	}
	next.Token = resolveToken(next.Token, existing.Token)
	next.WebToken = resolveToken(next.WebToken, existing.WebToken)
	if err := next.validate(); err != nil {
		return nil, err
	}
	return next, nil
}

// ServerConfigMap 将服务端配置转为 map 供面板展示，敏感字段非空时置为掩码。
func ServerConfigMap(c *ServerConfig) map[string]any {
	m := structToMap(c)
	maskMap(m, "token", "web_token")
	return m
}

// ClientConfigMap 将客户端配置转为 map 供面板展示（语义同 ServerConfigMap）。
func ClientConfigMap(c *ClientConfig) map[string]any {
	m := structToMap(c)
	maskMap(m, "token", "web_token")
	return m
}

func structToMap(v any) map[string]any {
	b, err := json.Marshal(v)
	if err != nil {
		return map[string]any{}
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return map[string]any{}
	}
	return m
}

// maskMap 将指定的字符串字段掩码（非空值 -> TokenMask）。
func maskMap(m map[string]any, keys ...string) {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && v != "" {
			m[k] = TokenMask
		}
	}
}

// WriteConfigAtomic 将配置以 TOML 格式写入指定路径（先写临时文件再原子替换）。
func WriteConfigAtomic(path string, v any) error {
	data, err := toml.Marshal(v)
	if err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
