// nptunnel 是一个轻量级内网穿透工具（TCP/UDP），仅依赖 Go 标准库。
//
// 用法:
//
//	nptunnel server [-c server.json]   在公网机器上启动服务端
//	nptunnel client [-c client.json]   在内网机器上启动客户端
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"nptunnel/internal/client"
	"nptunnel/internal/config"
	"nptunnel/internal/logging"
	"nptunnel/internal/server"
)

const version = "0.1.0"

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
	case "version", "-v", "--version":
		fmt.Printf("nptunnel %s\n", version)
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
  nptunnel version                 显示版本号
  nptunnel help                    显示帮助

示例配置见 configs/ 目录。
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

	cfg := config.DefaultServer()
	if err := cfg.Load(*cfgPath); err != nil {
		fmt.Fprintf(os.Stderr, "加载配置失败: %v\n", err)
		return 1
	}
	logging.SetLevel(cfg.LogLevel)

	srv := server.New(cfg)
	runErr := make(chan error, 1)
	go func() { runErr <- srv.Run() }()

	waitSignal()
	srv.Shutdown()
	if err := <-runErr; err != nil {
		logging.Errorf("服务端退出: %v", err)
		return 1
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

	cfg := config.DefaultClient()
	if err := cfg.Load(*cfgPath); err != nil {
		fmt.Fprintf(os.Stderr, "加载配置失败: %v\n", err)
		return 1
	}
	logging.SetLevel(cfg.LogLevel)

	cli := client.New(cfg)
	go func() {
		if err := cli.Run(); err != nil {
			logging.Errorf("客户端退出: %v", err)
			os.Exit(1)
		}
	}()

	waitSignal()
	return 0
}

// waitSignal 阻塞直至收到中断或终止信号。
func waitSignal() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
}
