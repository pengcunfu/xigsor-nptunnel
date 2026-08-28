package service

import "fmt"

// systemdUnit 生成 systemd unit 文件内容（纯函数，供 Linux 安装与跨平台单测）。
// 拆分后每个角色是独立二进制（nptunnel-server / nptunnel-client），
// ExecStart 直接指向该二进制与配置文件，systemctl stop 发 SIGTERM，
// 由现有 waitSignal 接住并优雅停止。
func systemdUnit(role Role, binPath, cfgPath string) string {
	desc := roleDesc(role)
	return fmt.Sprintf(`[Unit]
Description=nptunnel %s (内网穿透%s)
After=network.target

[Service]
Type=simple
ExecStart=%s -c %s
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
`, role, desc, binPath, cfgPath)
}
