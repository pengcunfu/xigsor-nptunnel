package service

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"nptunnel/internal/config"
)

// writeDefaultConfig 在配置文件不存在时自动生成默认配置，绝不覆盖已有文件。
// 返回 (token, generated)：generated 表示本次确实新建了配置；
// server 生成随机 token 供打印同步到客户端，client 生成占位模板（需用户编辑）。
func writeDefaultConfig(opts Options, cfgPath string) (token string, generated bool, err error) {
	if _, err := os.Stat(cfgPath); err == nil {
		return "", false, nil // 已存在，保留用户配置
	} else if !os.IsNotExist(err) {
		return "", false, err
	}
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		return "", false, err
	}
	switch opts.Role {
	case RoleServer:
		tok := config.RandomToken()
		cfg := config.DefaultServer()
		cfg.Token = tok
		if err := writeJSON(cfgPath, cfg); err != nil {
			return "", false, err
		}
		return tok, true, nil
	case RoleClient:
		cfg := config.DefaultClient()
		cfg.Tunnels = []config.TunnelConfig{}
		if err := writeJSON(cfgPath, cfg); err != nil {
			return "", false, err
		}
		return "", true, nil
	}
	return "", false, fmt.Errorf("未知角色: %s", opts.Role)
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
