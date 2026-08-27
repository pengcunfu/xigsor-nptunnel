package service

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"sync/atomic"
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
	run        func() error
	stop       func()      // 幂等
	restarting atomic.Bool // doRestart 置位：Run 返回后调用方应等待 re-exec，而非退出进程
}

// Run 运行角色（阻塞直至退出）。
func (p *roleProc) Run() error { return p.run() }

// Stop 停止角色（幂等）。
func (p *roleProc) Stop() { p.stop() }

// Restarting 报告是否处于面板触发的重启流程中。
// 前台模式下 doRestart 会先置位再停角色，随后由 re-exec 的新进程接管；
// 调用方收到 Run() 返回 nil 时应据此等待，而不是直接退出进程导致重启丢失。
func (p *roleProc) Restarting() bool { return p.restarting.Load() }

// roleSection 描述一个已解析好的角色运行分片：既包含角色实例的启停与统计，
// 也包含配置的读取 / 保存入口与 Web 面板设置，供统一的接线函数使用。
// 独立配置文件（server.json / client.json）与统一配置文件（nptunnel.json）
// 都构造 roleSection 后复用同一套 Web 面板接线。
type roleSection struct {
	cfgName string
	run     func() error
	stop    func()
	stats   func() any
	getCfg  func() (map[string]any, error)
	saveCfg func(data []byte) error // 保存后由接线层触发重启
	wc      web.WebConfig
}

// newServerSection 从已加载的服务端配置构造角色分片。
func newServerSection(cfg *config.ServerConfig, cfgPath string, saveCfg func([]byte) error) roleSection {
	logging.SetLevel(cfg.LogLevel)
	srv := server.New(cfg)
	srv.SetConfigPath(cfgPath)
	return roleSection{
		cfgName: "服务端",
		run:     srv.Run,
		stop:    srv.Shutdown,
		stats:   func() any { return srv.Stats() },
		getCfg:  func() (map[string]any, error) { return config.ServerConfigMap(cfg), nil },
		saveCfg: saveCfg,
		wc:      web.WebConfig{Enabled: cfg.WebEnabled, Addr: cfg.WebAddr, Port: cfg.WebPort, Token: cfg.WebToken},
	}
}

// newClientSection 从已加载的客户端配置构造角色分片。
func newClientSection(cfg *config.ClientConfig, cfgPath string, saveCfg func([]byte) error) roleSection {
	logging.SetLevel(cfg.LogLevel)
	cli := client.New(cfg)
	cli.SetConfigPath(cfgPath)
	return roleSection{
		cfgName: "客户端",
		run:     cli.Run,
		stop:    cli.Stop,
		stats:   func() any { return cli.Stats() },
		getCfg:  func() (map[string]any, error) { return config.ClientConfigMap(cfg), nil },
		saveCfg: saveCfg,
		wc:      web.WebConfig{Enabled: cfg.WebEnabled, Addr: cfg.WebAddr, Port: cfg.WebPort, Token: cfg.WebToken},
	}
}

// NewRoleProc 加载独立配置文件（server.json / client.json）并构造带监控面板的角色实例。
func NewRoleProc(role Role, cfgPath string) (*roleProc, error) {
	return buildRoleProc(role, cfgPath)
}

// NewRoleProcUnified 加载统一配置文件（nptunnel.json）并按 mode 构造角色实例。
func NewRoleProcUnified(cfgPath string) (*roleProc, error) {
	return buildRoleProcUnified(cfgPath)
}

// loadRole 加载配置文件并构造指定角色（委托给 buildRoleProc）。
func loadRole(role Role, cfgPath string) (*roleProc, error) {
	return buildRoleProc(role, cfgPath)
}

// buildRoleProc 加载独立配置文件并构造角色：解析对应角色分片后复用公共接线。
func buildRoleProc(role Role, cfgPath string) (*roleProc, error) {
	cfgPath = absConfigPath(cfgPath)
	var sec roleSection
	switch role {
	case RoleServer:
		cfg := config.DefaultServer()
		if err := cfg.Load(cfgPath); err != nil {
			return nil, err
		}
		sec = newServerSection(cfg, cfgPath, func(data []byte) error {
			next, err := config.ValidateServerJSON(cfg, data)
			if err != nil {
				return err
			}
			return config.WriteConfigAtomic(cfgPath, next)
		})
	case RoleClient:
		cfg := config.DefaultClient()
		if err := cfg.Load(cfgPath); err != nil {
			return nil, err
		}
		sec = newClientSection(cfg, cfgPath, func(data []byte) error {
			next, err := config.ValidateClientJSON(cfg, data)
			if err != nil {
				return err
			}
			return config.WriteConfigAtomic(cfgPath, next)
		})
	default:
		return nil, fmt.Errorf("未知角色: %s", role)
	}
	return buildRoleProcFromSection(role, cfgPath, sec)
}

// buildRoleProcUnified 加载统一配置文件并按 mode 构造角色；
// 面板保存配置时写回统一文件的对应分片，保留另一分片。
func buildRoleProcUnified(cfgPath string) (*roleProc, error) {
	cfgPath = absConfigPath(cfgPath)
	cfg := config.DefaultUnified()
	if err := cfg.Load(cfgPath); err != nil {
		return nil, err
	}
	roleName, err := cfg.Role()
	if err != nil {
		return nil, err
	}
	role := Role(roleName)
	var sec roleSection
	switch role {
	case RoleServer:
		sec = newServerSection(&cfg.Server, cfgPath, func(data []byte) error {
			return config.UpdateUnifiedRole(cfgPath, config.ModeServer, data)
		})
	case RoleClient:
		sec = newClientSection(&cfg.Client, cfgPath, func(data []byte) error {
			return config.UpdateUnifiedRole(cfgPath, config.ModeClient, data)
		})
	default:
		return nil, fmt.Errorf("未知角色: %s", role)
	}
	return buildRoleProcFromSection(role, cfgPath, sec)
}

// absConfigPath 将配置路径转为绝对路径（服务进程 CWD 不一定是期望目录）。
func absConfigPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// buildRoleProcFromSection 基于已构造的角色分片接线 Web 监控面板并返回角色实例。
func buildRoleProcFromSection(role Role, cfgPath string, sec roleSection) (*roleProc, error) {
	// 重启接线：先声明 doRestart，web.Start 返回后再赋值，解决循环依赖。
	var webSrv *web.Server
	var doRestart func()
	var doRestartOnce sync.Once
	triggerRestart := func() { go doRestart() }

	saveCfgWithRestart := func(data []byte) error {
		if err := sec.saveCfg(data); err != nil {
			return err
		}
		triggerRestart()
		return nil
	}

	proc := &roleProc{
		run: sec.run,
		stop: func() {
			if webSrv != nil {
				webSrv.Shutdown()
			}
			sec.stop()
		},
	}

	doRestart = func() {
		doRestartOnce.Do(func() {
			time.Sleep(300 * time.Millisecond) // 让 HTTP 响应先写回浏览器
			proc.restarting.Store(true)        // 先置位：sec.stop() 会让 Run() 同步返回，调用方据此等待 re-exec
			if webSrv != nil {
				webSrv.Shutdown()
			}
			sec.stop()
			if RunningUnderSupervisor() {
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
		Stats:      sec.stats,
		GetConfig:  sec.getCfg,
		SaveConfig: saveCfgWithRestart,
		Restart:    triggerRestart,
	}, sec.wc)
	if err != nil {
		logging.Warnf("%s Web 面板启动失败（角色继续运行）: %v", sec.cfgName, err)
		webSrv = nil
	} else if webSrv != nil {
		logging.Infof("%s Web 面板已启动: http://%s", sec.cfgName, webSrv.Addr())
		if sec.wc.Enabled && sec.wc.Token == "" && !isLoopback(sec.wc.Addr) {
			logging.Warnf("面板未设置访问令牌（web_token），且监听在非回环地址 %s，请注意安全", sec.wc.Addr)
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
