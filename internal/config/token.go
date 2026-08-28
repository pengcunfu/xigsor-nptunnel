package config

import (
	"crypto/rand"
	"encoding/base64"
)

// RandomToken 生成一个强随机认证令牌（24 字节 -> URL 安全的 base64），
// 等价于 Python 部署脚本的 secrets.token_urlsafe(24)，用于 install 时自动生成配置。
func RandomToken() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
