package service

import (
	"os"
	"os/exec"

	"nptunnel/internal/logging"
)

// reexecSelf 以相同参数重新启动当前进程（前台 / 交互式运行时的重启方式）。
// 仅在前台模式调用；受监督（systemd / Windows 服务）环境由守护进程负责拉起。
func reexecSelf() { reexecWithArgs(os.Args[1:]) }

func reexecWithArgs(args []string) {
	exe, err := os.Executable()
	if err != nil {
		logging.Errorf("重启失败：无法定位可执行文件: %v", err)
		os.Exit(1)
	}
	cmd := exec.Command(exe, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		logging.Errorf("重启失败：启动新进程失败: %v", err)
		os.Exit(1)
	}
	logging.Infof("已重启（新进程 pid=%d），当前进程退出", cmd.Process.Pid)
	os.Exit(0)
}
