package service

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"nptunnel/internal/client"
	"nptunnel/internal/config"
	"nptunnel/internal/logging"
	"nptunnel/internal/server"
	"nptunnel/internal/version"
	"nptunnel/internal/web"
)

// roleProc 统一 server / client 的启动与停止方式，
// 使 Windows 服务 handler 与前台运行共用同一套生命周期。
type roleProc struct {
	run  func() error
	stop func() // 幂等
}

// Run 运行角色（阻塞直至退出）。
func (p *roleProc) Run() error { return p.run() }

// Stop 停止角色（幂等）。
func (p *roleProc) Stop() { p.stop() }

// NewRoleProc 加载配置并构造带监控面板的角色实例。
func NewRoleProc(role Role, cfgPath string) (*roleProc, error) {
	return buildRoleProc(role, cfgPath)
}

// loadRole 加载配置文件并构造指定角色（委托给 buildRoleProc）。
func loadRole(role Role, cfgPath string) (*roleProc, error) {
	return buildRoleProc(role, cfgPath)
}

// buildRoleProc 构造角色：加载配置、创建服务端/客户端、启动 Web 面板并接线重启。
func buildRoleProc(role Role, cfgPath string) (*roleProc, error) {
	if abs, err := filepath.Abs(cfgPath); err == nil {
		cfgPath = abs
	}

	var roleRun func() error
	var roleStop func()
	var stats func() any
	var getCfg func() (map[string]any, error)
	var saveCfg func([]byte) error
	var wc web.WebConfig
	var cfgName string

	switch role {
	case RoleServer:
		cfg := config.DefaultServer()
		if err := cfg.Load(cfgPath); err != nil {
			return nil, err
		}
		logging.SetLevel(cfg.LogLevel)
		srv := server.New(cfg)
		srv.SetConfigPath(cfgPath)
		roleRun, roleStop = srv.Run, srv.Shutdown
		stats = func() any { return srv.Stats() }
		getCfg = func() (map[string]any, error) { return config.ServerConfigMap(cfg), nil }
		saveCfg = func(data []byte) error {
			next, err := config.ValidateServerJSON(cfg, data)
			if err != nil {
				return err
			}
			return config.WriteConfigAtomic(cfgPath, next)
		}
		wc = web.WebConfig{Enabled: cfg.WebEnabled, Addr: cfg.WebAddr, Port: cfg.WebPort, Token: cfg.WebToken}
		cfgName = "服务端"
	case RoleClient:
		cfg := config.DefaultClient()
		if err := cfg.Load(cfgPath); err != nil {
			return nil, err
		}
		logging.SetLevel(cfg.LogLevel)
		cli := client.New(cfg)
		cli.SetConfigPath(cfgPath)
		roleRun, roleStop = cli.Run, cli.Stop
		stats = func() any { return cli.Stats() }
		getCfg = func() (map[string]any, error) { return config.ClientConfigMap(cfg), nil }
		saveCfg = func(data []byte) error {
			next, err := config.ValidateClientJSON(cfg, data)
			if err != nil {
				return err
			}
			return config.WriteConfigAtomic(cfgPath, next)
		}
		wc = web.WebConfig{Enabled: cfg.WebEnabled, Addr: cfg.WebAddr, Port: cfg.WebPort, Token: cfg.WebToken}
		cfgName = "客户端"
	default:
		return nil, fmt.Errorf("未知角色: %s", role)
	}

	// 重启接线：先声明 doRestart，web.Start 返回后再赋值，解决循环依赖。
	var webSrv *web.Server
	var doRestart func()
	var doRestartOnce sync.Once
	triggerRestart := func() { go doRestart() }

	saveCfgWithRestart := func(data []byte) error {
		if err := saveCfg(data); err != nil {
			return err
		}
		triggerRestart()
		return nil
	}

	proc := &roleProc{
		run: roleRun,
		stop: func() {
			if webSrv != nil {
				webSrv.Shutdown()
			}
			roleStop()
		},
	}

	doRestart = func() {
		doRestartOnce.Do(func() {
			time.Sleep(300 * time.Millisecond) // 让 HTTP 响应先写回浏览器
			if webSrv != nil {
				webSrv.Shutdown()
			}
			roleStop()
			if runningUnderSupervisor() {
				logging.Infof("受监督环境（systemd/Windows 服务），退出进程由守护进程重启")
				os.Exit(0)
			}
			time.Sleep(500 * time.Millisecond) // 等待隧道监听器异步关闭，避免 EADDRINUSE
			reexecSelf()
		})
	}

	var err error
	webSrv, err = web.Start(web.Handlers{
		Role:       string(role),
		Version:    version.Version,
		Stats:      stats,
		GetConfig:  getCfg,
		SaveConfig: saveCfgWithRestart,
		Restart:    triggerRestart,
	}, wc)
	if err != nil {
		logging.Warnf("%s Web 面板启动失败（角色继续运行）: %v", cfgName, err)
		webSrv = nil
	} else if webSrv != nil {
		logging.Infof("%s Web 面板已启动: http://%s", cfgName, webSrv.Addr())
		if wc.Enabled && wc.Token == "" && !isLoopback(wc.Addr) {
			logging.Warnf("面板未设置访问令牌（web_token），且监听在非回环地址 %s，请注意安全", wc.Addr)
		}
	}
	return proc, nil
}

// isLoopback 判断监听地址是否为回环地址。
func isLoopback(addr string) bool {
	switch addr {
	case "127.0.0.1", "::1", "localhost":
		return true
	}
	return false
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
