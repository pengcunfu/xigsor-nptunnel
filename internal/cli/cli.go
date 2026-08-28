// Package cli 提供 nptunnel-server / nptunnel-client 两个独立二进制的命令行入口。
//
// 拆分后每个二进制只负责一个固定角色：服务端二进制使用服务端配置 server.toml，
// 客户端二进制使用客户端配置 client.toml，不再有统一配置与
// 初始配置向导。无参数运行时直接以前台方式启动固定角色。
package cli

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"nptunnel/internal/logging"
	"nptunnel/internal/service"
	"nptunnel/internal/version"
)

// Run 处理指定角色二进制的全部子命令，返回进程退出码。
func Run(role service.Role, args []string) int {
	if len(args) == 0 {
		return runRole(role, nil) // 无参数：以前台方式启动固定角色
	}
	switch args[0] {
	case "service":
		code := runService(role, args[1:])
		if os.Getenv(service.ElevatedEnv) != "" {
			waitForExitKey() // 自动提权后的控制台窗口，等待用户按键查看结果
		}
		return code
	case "version", "-v", "--version":
		fmt.Printf("%s %s\n", binName(role), version.Version)
		return 0
	case "help", "-h", "--help":
		usage(role)
		return 0
	default:
		if strings.HasPrefix(args[0], "-") {
			return runRole(role, args) // 如 -c <配置>
		}
		fmt.Fprintf(os.Stderr, "未知命令: %s\n", args[0])
		usage(role)
		return 2
	}
}

// binName 返回二进制名称（用于帮助文本与版本输出）。
func binName(role service.Role) string {
	return "nptunnel-" + string(role)
}

// defaultConfigFile 返回角色的默认配置文件（服务端 server.toml / 客户端 client.toml）。
func defaultConfigFile(role service.Role) string {
	return string(role) + ".toml"
}

// roleDesc 返回角色的中文描述。
func roleDesc(role service.Role) string {
	if role == service.RoleServer {
		return "服务端"
	}
	return "客户端"
}

// runRole 以前台方式运行固定角色并等待退出信号。
func runRole(role service.Role, args []string) int {
	fs := flag.NewFlagSet(binName(role), flag.ExitOnError)
	cfgPath := fs.String("c", defaultConfigFile(role), "配置文件路径")
	fs.Usage = func() {
		fmt.Printf("用法: %s [-c <配置文件>]\n", binName(role))
		fs.PrintDefaults()
	}
	fs.Parse(args)

	proc, err := service.NewRoleProc(role, *cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载配置失败: %v\n", err)
		return 1
	}
	return runRoleProc(proc, roleDesc(role))
}

// runRoleProc 运行角色进程并等待退出信号。
// 面板触发的重启：doRestart 会先置位 restarting 再停角色，Run() 返回 nil 时
// 若处于重启中则保持存活，等待 re-exec 的新进程接管（否则进程提前退出导致重启丢失）。
func runRoleProc(proc interface {
	Run() error
	Stop()
	Restarting() bool
}, name string) int {
	runErr := make(chan error, 1)
	go func() { runErr <- proc.Run() }()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	select {
	case <-sigCh:
		proc.Stop()
		if err := <-runErr; err != nil {
			logging.Errorf("%s 退出: %v", name, err)
			return 1
		}
	case err := <-runErr:
		if err != nil {
			logging.Errorf("%s 退出: %v", name, err)
			return 1
		}
		if proc.Restarting() {
			select {} // 等待 re-exec 的 os.Exit
		}
	}
	logging.Infof("%s已停止", name)
	return 0
}

// runService 处理 service 子命令：安装、卸载、启停、重启与状态查询。
// 二进制角色已固定，因此不再提供 --role 选项。
func runService(role service.Role, args []string) int {
	if len(args) < 1 {
		serviceUsage(role)
		return 2
	}
	verb := args[0]
	switch verb {
	case "install", "uninstall", "start", "stop", "restart", "status", "run":
	default:
		serviceUsage(role)
		return 2
	}

	// Windows 下 install/uninstall/start/stop/restart 需要管理员权限；
	// 未提权时自动请求 UAC 并以管理员身份重新执行（status/run 无需）。
	if err := service.EnsureAdmin(verb); err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		return 1
	}

	fs := flag.NewFlagSet("service "+verb, flag.ExitOnError)
	name := fs.String("name", "", "服务名（默认 "+service.DefaultName(role)+"）")
	cfgPath := fs.String("config", "", "配置文件路径（空则用平台默认路径，缺失自动生成）")
	logFile := fs.String("log", "", "日志文件（Windows 服务模式）")
	start := fs.Bool("start", true, "install 后是否立即启动")
	force := fs.Bool("force", false, "install 时服务已存在则覆盖重建")
	fs.Usage = func() {
		fmt.Printf("用法: %s service %s [选项]\n", binName(role), verb)
		fs.PrintDefaults()
	}
	fs.Parse(args[1:])

	opts := service.Options{
		Name:       *name,
		Role:       role,
		ConfigPath: *cfgPath,
		LogFile:    *logFile,
		Start:      *start,
		Force:      *force,
	}

	var err error
	var st *service.Status
	switch verb {
	case "install":
		err = service.Install(opts)
	case "uninstall":
		err = service.Uninstall(opts)
	case "start":
		err = service.Start(opts)
	case "stop":
		err = service.Stop(opts)
	case "restart":
		err = service.Restart(opts)
	case "status":
		st, err = service.GetStatus(opts)
	case "run":
		err = service.Run(opts)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		return 1
	}
	if st != nil {
		printStatus(st)
	}
	return 0
}

// printStatus 打印服务状态。
func printStatus(st *service.Status) {
	if !st.Installed {
		fmt.Printf("服务 %s 未安装\n", st.Name)
		return
	}
	state := "已停止"
	if st.Running {
		state = "运行中"
	}
	enabled := ""
	if st.Enabled {
		enabled = "，开机自启"
	}
	fmt.Printf("服务 %s: %s%s\n", st.Name, state, enabled)
	if st.Details != "" {
		fmt.Println("  " + st.Details)
	}
}

// usage 打印主帮助。
func usage(role service.Role) {
	name := binName(role)
	cfg := defaultConfigFile(role)
	fmt.Printf(`%s - 内网穿透%s (TCP/UDP)

用法:
  %s [-c <配置文件>]        以前台方式启动%s（默认配置 %s）
  %s service <install|uninstall|start|stop|restart|status|run> [选项]
                                   服务模式管理（Linux systemd / Windows 服务）
  %s version                 显示版本号
  %s help                    显示帮助

service 常用选项: --config <路径>  --name <服务名>  --start  --force
示例配置见 configs/ 目录。
`, name, roleDesc(role), name, roleDesc(role), cfg, name, name, name)
}

// serviceUsage 打印 service 子命令帮助。
func serviceUsage(role service.Role) {
	name := binName(role)
	fmt.Printf(`%s service - 服务模式管理（Linux systemd / Windows 服务）

用法:
  %s service install    [--config <路径>] [--name <服务名>] [--start] [--force]
  %s service uninstall  [--config <路径>] [--name <服务名>]
  %s service start|stop|restart [--config <路径>] [--name <服务名>]
  %s service status     [--config <路径>] [--name <服务名>]
  %s service run        [--config <路径>] [--name <服务名>]

选项:
  --config <路径>           配置文件（缺省用平台默认路径，缺失时 install 自动生成）
  --name <服务名>           服务名（默认 %s）
  --start                    install 后是否立即启动（默认 true）
  --force                    install 时服务已存在则覆盖重建
  --log <路径>              日志文件（Windows 服务模式）

默认配置路径: Linux root /etc/nptunnel/%s，非 root ~/nptunnel/%s，Windows %%ProgramData%%\nptunnel\%s
`, name, name, name, name, name, name, service.DefaultName(role), string(role)+".toml", string(role)+".toml", string(role)+".toml")
}

// waitForExitKey 等待用户按键后返回（供自动提权后的控制台窗口保持可见，
// 让用户能读完 install/start/stop 等命令的输出）。
func waitForExitKey() {
	fmt.Print("按任意键退出...")
	var b [1]byte
	_, _ = os.Stdin.Read(b[:])
}
