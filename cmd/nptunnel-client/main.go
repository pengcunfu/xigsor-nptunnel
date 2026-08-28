// nptunnel-client 是内网穿透工具的客户端独立二进制。
//
// 使用客户端配置 client.toml（可用 -c 指定），并可通过 service 子命令把
// 客户端安装为 Linux systemd / Windows 服务。
package main

import (
	"os"

	"nptunnel/internal/cli"
	"nptunnel/internal/service"
)

func main() {
	os.Exit(cli.Run(service.RoleClient, os.Args[1:]))
}
