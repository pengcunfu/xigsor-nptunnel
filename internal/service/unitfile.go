package service

import "fmt"

// systemdUnit 生成 systemd unit 文件内容（纯函数，供 Linux 安装与跨平台单测）。
// ExecStart 直接指向 server / client 子命令，systemctl stop 发 SIGTERM，
// 由现有 waitSignal 接住并优雅停止。
func systemdUnit(role Role, binPath, cfgPath string) string {
	desc := roleDesc(role)
	return fmt.Sprintf(`[Unit]
Description=nptunnel %s (内网穿透%s)
After=network.target

[Service]
Type=simple
ExecStart=%s %s -c %s
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
`, role, desc, binPath, role, cfgPath)
}
