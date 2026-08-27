//go:build !windows

package service

import "os"

// RunningUnderSupervisor 检测是否运行在守护进程管理下。
// systemd 会为服务单元设置 INVOCATION_ID 环境变量。
func RunningUnderSupervisor() bool {
	return os.Getenv("INVOCATION_ID") != ""
}

// EnsureAdmin 在非 Windows 平台为无操作：Linux 服务安装无需提权
// （root 走系统级单元，非 root 走用户级单元）。
func EnsureAdmin(string) error { return nil }
