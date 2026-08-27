//go:build linux

package service

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// newManager 返回 Linux systemd 服务管理器；无 systemd 环境返回明确错误。
// root 用系统级单元（/etc/systemd/system），非 root 用用户级单元（~/.config/systemd/user）。
func newManager(opts Options) (Manager, error) {
	if err := validRole(opts.Role); err != nil {
		return nil, err
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return nil, fmt.Errorf("未检测到 systemctl，当前环境无 systemd（可改用 nohup 或前台运行）")
	}
	return &linuxManager{opts: opts, user: !currentIsRoot()}, nil
}

// Run 在 Linux 上以前台方式运行角色（与 server / client 子命令等价），
// 供 service run 交互调试；systemd 的 ExecStart 直接指向 server / client 子命令。
func Run(opts Options) error {
	if err := validRole(opts.Role); err != nil {
		return err
	}
	cfgPath, err := resolveConfigPath(opts)
	if err != nil {
		return err
	}
	return RunRoleForeground(opts.Role, cfgPath)
}

type linuxManager struct {
	opts Options
	user bool // true 时用用户级单元 + systemctl --user
}

// unitPath 返回 systemd 单元文件路径。
func (m *linuxManager) unitPath() string {
	if m.user {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".config", "systemd", "user", m.opts.Name+".service")
	}
	return filepath.Join("/etc", "systemd", "system", m.opts.Name+".service")
}

// systemctlArgs 构造 systemctl 参数（纯函数便于单测）。
// name 为空（如 daemon-reload）时不追加单元名。
func systemctlArgs(user bool, action, name string) []string {
	args := []string{}
	if user {
		args = append(args, "--user")
	}
	if name == "" {
		return append(args, action)
	}
	return append(args, action, name)
}

func (m *linuxManager) runSystemctl(action string) error {
	name := m.opts.Name
	if action == "daemon-reload" {
		name = "" // daemon-reload 不接受单元名
	}
	cmd := exec.Command("systemctl", systemctlArgs(m.user, action, name)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return m.wrapBusErr(fmt.Errorf("systemctl %s 失败: %v: %s", action, err, strings.TrimSpace(string(out))))
	}
	return nil
}

func (m *linuxManager) systemctlOutput(action string) string {
	cmd := exec.Command("systemctl", systemctlArgs(m.user, action, m.opts.Name)...)
	out, _ := cmd.Output() // is-active/is-enabled 对非预期状态返回非零退出码，属正常
	return strings.TrimSpace(string(out))
}

// wrapBusErr 给用户级单元的报错补充排查提示。
func (m *linuxManager) wrapBusErr(err error) error {
	if m.user && strings.Contains(err.Error(), "bus") {
		return fmt.Errorf("%w（用户级服务需要可用的用户会话总线：请在登录会话中执行，"+
			"或先运行 loginctl enable-linger $USER 开启常驻，或改用 root 安装系统级服务）", err)
	}
	return err
}

func (m *linuxManager) Install() error {
	binPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取可执行文件路径失败: %w", err)
	}
	cfgPath, err := resolveConfigPath(m.opts)
	if err != nil {
		return err
	}
	token, generated, err := writeDefaultConfig(m.opts, cfgPath)
	if err != nil {
		return err
	}
	if generated {
		if m.opts.Role == RoleServer {
			fmt.Printf("已自动生成服务端配置 %s\n  token: %s\n", cfgPath, token)
			fmt.Println("请将该 token 同步到所有客户端。")
		} else {
			fmt.Printf("已生成客户端配置模板 %s\n  ⚠ 请编辑 server_addr / token / tunnels 后再启用服务。\n", cfgPath)
		}
	}

	unitPath := m.unitPath()
	if err := os.MkdirAll(filepath.Dir(unitPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(unitPath, []byte(systemdUnit(m.opts.Role, binPath, cfgPath)), 0o644); err != nil {
		return err
	}
	if err := m.runSystemctl("daemon-reload"); err != nil {
		return err
	}
	if err := m.runSystemctl("enable"); err != nil {
		return err
	}
	if m.opts.Start {
		if err := m.runSystemctl("start"); err != nil {
			return err
		}
		fmt.Printf("服务 %s 已启动（开机自启已启用）\n", m.opts.Name)
	} else {
		fmt.Printf("服务 %s 已安装（开机自启已启用），可用 service start 启动\n", m.opts.Name)
	}
	if m.user {
		fmt.Println("已安装为用户级服务。若希望重启后自动随用户启动，请执行: loginctl enable-linger $USER")
	}
	return nil
}

func (m *linuxManager) Uninstall() error {
	// 未安装/未运行时的 stop/disable 报错属正常，忽略
	_ = m.runSystemctl("stop")
	_ = m.runSystemctl("disable")
	unitPath := m.unitPath()
	if err := os.Remove(unitPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := m.runSystemctl("daemon-reload"); err != nil {
		return err
	}
	fmt.Printf("服务 %s 已卸载\n", m.opts.Name)
	return nil
}

func (m *linuxManager) Start() error {
	if err := m.runSystemctl("start"); err != nil {
		return err
	}
	fmt.Printf("服务 %s 已启动\n", m.opts.Name)
	return nil
}

func (m *linuxManager) Stop() error {
	if err := m.runSystemctl("stop"); err != nil {
		return err
	}
	fmt.Printf("服务 %s 已停止\n", m.opts.Name)
	return nil
}

func (m *linuxManager) Restart() error {
	if err := m.runSystemctl("restart"); err != nil {
		return err
	}
	fmt.Printf("服务 %s 已重启\n", m.opts.Name)
	return nil
}

func (m *linuxManager) Status() (*Status, error) {
	st := &Status{Name: m.opts.Name}
	if _, err := os.Stat(m.unitPath()); os.IsNotExist(err) {
		return st, nil // 未安装
	}
	st.Installed = true
	st.Running = m.systemctlOutput("is-active") == "active"
	st.Enabled = m.systemctlOutput("is-enabled") == "enabled"
	st.Details = fmt.Sprintf("unit: %s", m.unitPath())
	return st, nil
}
