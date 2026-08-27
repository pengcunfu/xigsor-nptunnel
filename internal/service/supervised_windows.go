//go:build windows

package service

import (
	"os"

	"golang.org/x/sys/windows/svc"
)

// runningUnderSupervisor 检测是否运行在守护进程管理下（Windows 服务或 systemd）。
func runningUnderSupervisor() bool {
	if os.Getenv("INVOCATION_ID") != "" {
		return true
	}
	if s, err := svc.IsWindowsService(); err == nil && s {
		return true
	}
	return false
}
