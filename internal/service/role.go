package service

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"nptunnel/internal/client"
	"nptunnel/internal/config"
	"nptunnel/internal/logging"
	"nptunnel/internal/server"
)

// roleProc 统一 server / client 的启动与停止方式，
// 使 Windows 服务 handler 与前台运行共用同一套生命周期。
type roleProc struct {
	run  func() error
	stop func() // 幂等
}

// loadRole 加载配置文件并构造指定角色。
func loadRole(role Role, cfgPath string) (*roleProc, error) {
	switch role {
	case RoleServer:
		cfg := config.DefaultServer()
		if err := cfg.Load(cfgPath); err != nil {
			return nil, err
		}
		logging.SetLevel(cfg.LogLevel)
		srv := server.New(cfg)
		return &roleProc{run: srv.Run, stop: srv.Shutdown}, nil
	case RoleClient:
		cfg := config.DefaultClient()
		if err := cfg.Load(cfgPath); err != nil {
			return nil, err
		}
		logging.SetLevel(cfg.LogLevel)
		cli := client.New(cfg)
		return &roleProc{run: cli.Run, stop: cli.Stop}, nil
	}
	return nil, fmt.Errorf("未知角色: %s", role)
}

// RunRoleForeground 前台运行指定角色（与 server / client 子命令等价），
// 等待中断/终止信号后优雅停止。供 service run 的交互会话调试与测试使用。
func RunRoleForeground(role Role, cfgPath string) error {
	p, err := loadRole(role, cfgPath)
	if err != nil {
		return err
	}
	runErr := make(chan error, 1)
	go func() { runErr <- p.run() }()
	waitSignal()
	p.stop()
	if err := <-runErr; err != nil {
		return err
	}
	return nil
}

// waitSignal 阻塞直至收到中断或终止信号。
func waitSignal() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
}
