// Package service 提供 nptunnel 的服务模式：把 server / client 注册为系统服务
// （Linux systemd / Windows SCM），支持安装、卸载、启动、停止、重启与状态查询。
//
// 平台无关逻辑（角色加载、路径、unit 模板、配置生成）都在本包共享文件里，
// 平台实现（systemd_linux.go / windows.go）只提供 newManager 与 Run 两个构造点。
package service

import (
	"errors"
	"fmt"
)

// Role 表示注册为服务的运行角色。
type Role string

const (
	RoleServer Role = "server"
	RoleClient Role = "client"
)

// ErrUnsupported 表示当前平台不支持服务模式。
var ErrUnsupported = errors.New("当前平台不支持服务模式（仅支持 Linux / Windows）")
// Options 是 service 子命令的通用入参。
type Options struct {
	Name       string // 服务名，空则默认与二进制同名（nptunnels / nptunnelc）
	Role       Role
	ConfigPath string // 配置文件；空则用平台默认路径，install 时缺失会自动生成
	LogFile    string // 日志文件（仅 Windows 服务模式有意义，空则用默认）
	Start      bool   // install 后是否立即启动（默认 true）
	Force      bool   // install 时服务已存在是否覆盖重建
}

// Status 描述一个已注册服务（或未注册时 Installed=false）的状态。
type Status struct {
	Name      string
	Installed bool
	Running   bool
	Enabled   bool // 是否开机自启（systemd enable）
	Details   string
}

// Manager 抽象平台的服务管理能力。
type Manager interface {
	Install() error
	Uninstall() error
	Start() error
	Stop() error
	Restart() error
	Status() (*Status, error)
}

// BinaryName 返回角色对应的二进制名（也是默认服务名）。
func BinaryName(role Role) string {
	switch role {
	case RoleServer:
		return "nptunnels"
	case RoleClient:
		return "nptunnelc"
	}
	return "nptunnel-" + string(role)
}

// DefaultName 返回角色的默认服务名。
func DefaultName(role Role) string { return BinaryName(role) }

// roleDesc 返回角色的中文描述。
func roleDesc(role Role) string {
	return map[Role]string{RoleServer: "服务端", RoleClient: "客户端"}[role]
}

// withName 为 opts 补上默认服务名。
func withName(opts Options) Options {
	if opts.Name == "" {
		opts.Name = DefaultName(opts.Role)
	}
	return opts
}

// validRole 校验角色合法性。
func validRole(role Role) error {
	if role != RoleServer && role != RoleClient {
		return fmt.Errorf("无效角色 %q（仅支持 server / client）", role)
	}
	return nil
}

// Install 安装服务（平台分发）。
func Install(opts Options) error {
	m, err := newManager(withName(opts))
	if err != nil {
		return err
	}
	return m.Install()
}

// Uninstall 卸载服务（平台分发）。
func Uninstall(opts Options) error {
	m, err := newManager(withName(opts))
	if err != nil {
		return err
	}
	return m.Uninstall()
}

// Start 启动服务（平台分发）。
func Start(opts Options) error {
	m, err := newManager(withName(opts))
	if err != nil {
		return err
	}
	return m.Start()
}

// Stop 停止服务（平台分发）。
func Stop(opts Options) error {
	m, err := newManager(withName(opts))
	if err != nil {
		return err
	}
	return m.Stop()
}

// Restart 重启服务（平台分发）。
func Restart(opts Options) error {
	m, err := newManager(withName(opts))
	if err != nil {
		return err
	}
	return m.Restart()
}

// GetStatus 查询服务状态（平台分发）。
func GetStatus(opts Options) (*Status, error) {
	m, err := newManager(withName(opts))
	if err != nil {
		return nil, err
	}
	return m.Status()
}
