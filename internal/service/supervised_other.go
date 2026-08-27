//go:build !windows

package service

import "os"

// RunningUnderSupervisor 检测是否运行在守护进程管理下。
// systemd 会为服务单元设置 INVOCATION_ID 环境变量。
func RunningUnderSupervisor() bool {
	return os.Getenv("INVOCATION_ID") != ""
}
