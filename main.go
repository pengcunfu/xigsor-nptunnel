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
	"path/filepath"
	"syscall"

	"nptunnel/internal/logging"
	"nptunnel/internal/service"
	"nptunnel/internal/setup"
	"nptunnel/internal/version"
)

func main() {
	if len(os.Args) < 2 {
		os.Exit(runAuto()) // 双击 / 无参数：自动读取统一配置运行，或进入 Web 初始配置向导
	}
	switch os.Args[1] {
	case "server":
		os.Exit(runServer(os.Args[2:]))
	case "client":
		os.Exit(runClient(os.Args[2:]))
	case "service":
		code := runService(os.Args[2:])
		if os.Getenv(service.ElevatedEnv) != "" {
			waitForExitKey() // 自动提权后的控制台窗口，等待用户按键查看结果
		}
		os.Exit(code)
	case "setup":
		os.Exit(runSetupCmd(os.Args[2:]))
	case "version", "-v", "--version":
		fmt.Printf("nptunnel %s\n", version.Version)
	case "help", "-h", "--help":
		usage()
	default:
		usage()
		os.Exit(2)
	}
}

// configFile 是服务端与客户端共用的统一配置文件（位于 exe 同目录或当前目录）。
const configFile = "nptunnel.json"

// runAuto 处理无参数（双击）运行：自动读取统一配置文件 nptunnel.json。
// 配置存在且可运行则直接启动对应角色；否则启动 Web 初始配置向导，保存后自动重启进入运行。
func runAuto() int {
	cfgPath := autoConfigPath()
	if _, err := os.Stat(cfgPath); err != nil {
		fmt.Printf("未检测到配置文件 %s，正在启动 Web 初始配置向导...\n", cfgPath)
		return runSetupWizard(cfgPath)
	}
	proc, err := service.NewRoleProcUnified(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "现有配置无法启动（%v），正在启动 Web 初始配置向导重新配置...\n", err)
		return runSetupWizard(cfgPath)
	}
	return runRoleProc(proc, "nptunnel")
}

// runSetupCmd 处理 setup 子命令：强制打开 Web 初始配置向导（重新配置时使用）。
func runSetupCmd(args []string) int {
	fs := flag.NewFlagSet("setup", flag.ExitOnError)
	cfgPath := fs.String("c", autoConfigPath(), "统一配置文件路径")
	fs.Usage = func() {
		fmt.Println("用法: nptunnel setup [-c <配置文件>]")
		fs.PrintDefaults()
	}
	fs.Parse(args)
	return runSetupWizard(*cfgPath)
}

// runSetupWizard 启动 Web 初始配置向导；保存成功后以无参数方式重启进程，
// 由新进程读取统一配置直接进入运行流程。
func runSetupWizard(cfgPath string) int {
	if err := setup.Run(cfgPath); err != nil {
		fmt.Fprintf(os.Stderr, "配置向导退出: %v\n", err)
		return 1
	}
	fmt.Println("配置已保存，正在启动 nptunnel ...")
	service.RestartSelfNoArgs()
	return 0 // 不可达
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

// autoConfigPath 返回统一配置文件路径：优先 exe 同目录的 nptunnel.json
// （双击便携场景），其次当前工作目录；均不存在时默认返回 exe 同目录（用于创建）。
func autoConfigPath() string {
	exeDir := executableDir()
	candidates := []string{
		filepath.Join(exeDir, configFile),
		filepath.Join(".", configFile),
	}
	for _, c := range candidates {
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			return c
		}
	}
	return filepath.Join(exeDir, configFile)
}

func executableDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

// waitForExitKey 等待用户按键后返回（供自动提权后的控制台窗口保持可见，
// 让用户能读完 install/start/stop 等命令的输出）。
func waitForExitKey() {
	fmt.Print("按任意键退出...")
	var b [1]byte
	_, _ = os.Stdin.Read(b[:])
}

func usage() {
	fmt.Print(`nptunnel - 轻量级内网穿透工具 (TCP/UDP)

双击 / 直接运行（无参数）:
  自动读取 exe 同目录的 nptunnel.json（服务端与客户端共用一份配置，mode 决定角色）；
  尚未配置时自动打开 Web 初始配置向导，保存后自动启动。

用法:
  nptunnel setup [-c <配置文件>]   打开 Web 初始配置向导（重新配置时使用）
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
	return runRoleProc(proc, "服务端")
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
	return runRoleProc(proc, "客户端")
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

	// Windows 下 install/uninstall/start/stop/restart 需要管理员权限；
	// 未提权时自动请求 UAC 并以管理员身份重新执行（status/run 无需）。
	if err := service.EnsureAdmin(verb); err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		return 1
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
