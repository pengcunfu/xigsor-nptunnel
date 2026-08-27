//go:build !windows

package service

import "os"

// runningUnderSupervisor 检测是否运行在守护进程管理下。
// systemd 会为服务单元设置 INVOCATION_ID 环境变量。
func runningUnderSupervisor() bool {
	return os.Getenv("INVOCATION_ID") != ""
}
