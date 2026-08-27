package service

import (
	"os"
	"os/exec"

	"nptunnel/internal/logging"
)

// RestartSelf 以相同参数重新启动当前进程（前台 / 交互式运行时的重启方式），
// 供配置保存后自动重启生效等场景调用。
func RestartSelf() { reexecWithArgs(os.Args[1:]) }

// RestartSelfNoArgs 以无参数方式重启当前进程：用于初始配置向导保存后重启进入
// 自动运行流程（读取统一配置文件直接运行），避免带上 setup 等子命令导致死循环。
func RestartSelfNoArgs() { reexecWithArgs(nil) }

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
