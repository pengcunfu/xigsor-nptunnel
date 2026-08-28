// nptunnel-server 是内网穿透工具的服务端独立二进制。
//
// 使用服务端配置 server.toml（可用 -c 指定），并可通过 service 子命令把
// 服务端安装为 Linux systemd / Windows 服务。
package main

import (
	"os"

	"nptunnel/internal/cli"
	"nptunnel/internal/service"
)

func main() {
	os.Exit(cli.Run(service.RoleServer, os.Args[1:]))
}
