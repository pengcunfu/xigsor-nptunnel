// nptunnel 是一个轻量级内网穿透工具（TCP/UDP），仅依赖 Go 标准库与
// golang.org/x/sys（后者用于 Windows 服务模式）。
//
// 用法:
//
//	nptunnel server [-c server.json]   在公网机器上启动服务端
//	nptunnel client [-c client.json]   在内网机器上启动客户端
//	nptunnel service <install|uninstall|start|stop|restart|status|run> [选项]
//	                                   服务模式管理（Linux systemd / Windows 服务）
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"nptunnel/internal/logging"
	"nptunnel/internal/service"
	"nptunnel/internal/version"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "server":
		os.Exit(runServer(os.Args[2:]))
	case "client":
		os.Exit(runClient(os.Args[2:]))
	case "service":
		os.Exit(runService(os.Args[2:]))
	case "version", "-v", "--version":
		fmt.Printf("nptunnel %s\n", version.Version)
	case "help", "-h", "--help":
		usage()
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Print(`nptunnel - 轻量级内网穿透工具 (TCP/UDP)

用法:
  nptunnel server [-c <配置文件>]   启动服务端（部署在公网服务器）
  nptunnel client [-c <配置文件>]   启动客户端（部署在内网机器）
  nptunnel service <install|uninstall|start|stop|restart|status|run> [选项]
                                  服务模式管理（Linux systemd / Windows 服务）
  nptunnel version                 显示版本号
  nptunnel help                    显示帮助

service 常用选项: --role server|client  --config <路径>  --name <服务名>  --start  --force
示例配置见 configs/ 目录。
`)
}

// serviceUsage 打印 service 子命令帮助。
func serviceUsage() {
	fmt.Print(`nptunnel service - 服务模式管理（Linux systemd / Windows 服务）

用法:
  nptunnel service install    [--role server|client] [--config <路径>] [--name <服务名>] [--start] [--force]
  nptunnel service uninstall  [--role server|client] [--name <服务名>]
  nptunnel service start|stop|restart [--role server|client] [--name <服务名>]
  nptunnel service status     [--role server|client] [--name <服务名>]
  nptunnel service run        [--role server|client] [--config <路径>] [--name <服务名>]

选项:
  --role <server|client>   运行角色（默认 server）
  --config <路径>           配置文件（缺省用平台默认路径，缺失时 install 自动生成）
  --name <服务名>           服务名（默认 nptunnel-<role>）
  --start                    install 后是否立即启动（默认 true）
  --force                    install 时服务已存在则覆盖重建
  --log <路径>              日志文件（Windows 服务模式）

默认配置路径: Linux root /etc/nptunnel/<role>.json，非 root ~/nptunnel/<role>.json，Windows %ProgramData%\nptunnel\<role>.json
`)
}

// runServer 启动服务端并等待退出信号。
func runServer(args []string) int {
	fs := flag.NewFlagSet("server", flag.ExitOnError)
	cfgPath := fs.String("c", "server.json", "配置文件路径")
	fs.Usage = func() {
		fmt.Println("用法: nptunnel server [-c <配置文件>]")
		fs.PrintDefaults()
	}
	fs.Parse(args)

	proc, err := service.NewRoleProc(service.RoleServer, *cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载配置失败: %v\n", err)
		return 1
	}
	runErr := make(chan error, 1)
	go func() { runErr <- proc.Run() }()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	select {
	case <-sigCh:
		proc.Stop()
		if err := <-runErr; err != nil {
			logging.Errorf("服务端退出: %v", err)
			return 1
		}
	case err := <-runErr:
		if err != nil {
			logging.Errorf("服务端退出: %v", err)
			return 1
		}
	}
	logging.Infof("服务端已停止")
	return 0
}

// runClient 启动客户端并等待退出信号。
func runClient(args []string) int {
	fs := flag.NewFlagSet("client", flag.ExitOnError)
	cfgPath := fs.String("c", "client.json", "配置文件路径")
	fs.Usage = func() {
		fmt.Println("用法: nptunnel client [-c <配置文件>]")
		fs.PrintDefaults()
	}
	fs.Parse(args)

	proc, err := service.NewRoleProc(service.RoleClient, *cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载配置失败: %v\n", err)
		return 1
	}
	runErr := make(chan error, 1)
	go func() { runErr <- proc.Run() }()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	select {
	case <-sigCh:
		proc.Stop()
		<-runErr
	case err := <-runErr:
		if err != nil {
			logging.Errorf("客户端退出: %v", err)
			return 1
		}
	}
	return 0
}

// runService 处理 service 子命令：安装、卸载、启停、重启与状态查询。
func runService(args []string) int {
	if len(args) < 1 {
		serviceUsage()
		return 2
	}
	verb := args[0]
	switch verb {
	case "install", "uninstall", "start", "stop", "restart", "status", "run":
	default:
		serviceUsage()
		return 2
	}

	fs := flag.NewFlagSet("service "+verb, flag.ExitOnError)
	role := fs.String("role", "server", "角色: server | client")
	name := fs.String("name", "", "服务名（默认 nptunnel-<role>）")
	cfgPath := fs.String("config", "", "配置文件路径（空则用平台默认路径，缺失自动生成）")
	logFile := fs.String("log", "", "日志文件（Windows 服务模式）")
	start := fs.Bool("start", true, "install 后是否立即启动")
	force := fs.Bool("force", false, "install 时服务已存在则覆盖重建")
	fs.Usage = func() {
		fmt.Printf("用法: nptunnel service %s [选项]\n", verb)
		fs.PrintDefaults()
	}
	fs.Parse(args[1:])

	opts := service.Options{
		Name:       *name,
		Role:       service.Role(*role),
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

