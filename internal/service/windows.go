//go:build windows

package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"nptunnel/internal/logging"
)

// needsAdmin 报告 service 子命令是否需要管理员权限（status/run 无需，普通用户可查询）。
func needsAdmin(verb string) bool {
	switch verb {
	case "install", "uninstall", "start", "stop", "restart":
		return true
	}
	return false
}

// EnsureAdmin 确保执行需要管理员权限的 service 子命令时拥有管理员权限。
// 当前进程未提权时，自动以 runas 方式重新启动自身（触发 UAC 确认）并退出；
// 用户在确认弹窗同意后，提权进程重新执行同一命令。非 Windows 平台为无操作。
func EnsureAdmin(verb string) error {
	if !needsAdmin(verb) {
		return nil
	}
	elevated, err := isElevated()
	if err != nil {
		return fmt.Errorf("检测管理员权限失败: %w", err)
	}
	if elevated {
		return nil
	}
	fmt.Println("当前未以管理员身份运行，正在请求管理员权限...")
	return relaunchElevated()
}

// isElevated 报告当前进程令牌是否已提权（管理员 / SYSTEM 账户）。
func isElevated() (bool, error) {
	tok := windows.GetCurrentProcessToken()
	defer tok.Close()
	return tok.IsElevated(), nil
}

// relaunchElevated 以管理员身份重新启动当前进程（ShellExecute runas 触发 UAC）。
// 启动成功后当前进程退出；用户取消确认或失败时返回错误。
func relaunchElevated() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("定位可执行文件失败: %w", err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		cwd = filepath.Dir(exe)
	}
	// 置位提权标记供子进程继承，用于在操作完成后等待用户阅读输出。
	_ = os.Setenv(ElevatedEnv, "1")

	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exe)
	args, _ := windows.UTF16PtrFromString(windows.ComposeCommandLine(os.Args[1:]))
	dir, _ := windows.UTF16PtrFromString(cwd)

	if err := windows.ShellExecute(0, verb, file, args, dir, windows.SW_SHOWNORMAL); err != nil {
		return fmt.Errorf("请求管理员权限失败（若已取消 UAC，请手动以管理员身份运行）: %w", err)
	}
	os.Exit(0) // 提权进程已接管，本进程退出
	return nil
}

// newManager 返回 Windows 服务控制管理器（SCM）管理器。
func newManager(opts Options) (Manager, error) {
	if err := validRole(opts.Role); err != nil {
		return nil, err
	}
	return &winManager{opts: opts}, nil
}

// Run 是服务进程入口：被 SCM 拉起时进入 svc.Run 服务循环；
// 交互会话中执行则前台运行（行为与 server / client 子命令等价），便于调试。
func Run(opts Options) error {
	if err := validRole(opts.Role); err != nil {
		return err
	}
	if opts.Name == "" {
		opts.Name = DefaultName(opts.Role)
	}
	isSvc, err := svc.IsWindowsService()
	if err == nil && !isSvc {
		cfgPath, err := resolveConfigPath(opts)
		if err != nil {
			return err
		}
		return RunRoleForeground(opts.Role, cfgPath)
	}
	return svc.Run(opts.Name, &handler{opts: opts})
}

type winManager struct {
	opts Options
}

// connect 连接服务控制管理器（非管理员会失败，给出明确提示）。
func (m *winManager) connect() (*mgr.Mgr, error) {
	mm, err := mgr.Connect()
	if err != nil {
		return nil, fmt.Errorf("连接服务控制管理器失败（请以管理员身份运行）: %w", err)
	}
	return mm, nil
}

func (m *winManager) Install() error {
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
	// 预创建日志目录
	if dir := filepath.Dir(defaultLogPath(m.opts)); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}

	mm, err := m.connect()
	if err != nil {
		return err
	}
	defer mm.Disconnect()

	if existing, err := mm.OpenService(m.opts.Name); err == nil {
		existing.Close()
		if !m.opts.Force {
			return fmt.Errorf("服务 %s 已存在（用 --force 覆盖重建，或先 uninstall）", m.opts.Name)
		}
		if err := m.deleteService(mm); err != nil {
			return err
		}
	}

	// args 逐段交给 mgr.CreateService（内部用 windows.EscapeArg 转义），
	// 路径含空格安全；切勿手动 strconv.Quote。
	s, err := mm.CreateService(m.opts.Name, binPath, mgr.Config{
		DisplayName: "nptunnel " + string(m.opts.Role),
		Description: fmt.Sprintf("nptunnel 内网穿透%s（%s）", roleDesc(m.opts.Role), m.opts.Name),
		StartType:   mgr.StartAutomatic,
	},
		"service", "run",
		"--role", string(m.opts.Role),
		"--config", cfgPath,
		"--name", m.opts.Name,
	)
	if err != nil {
		return fmt.Errorf("创建服务失败: %w", err)
	}
	s.Close()

	if generated {
		if m.opts.Role == RoleServer {
			fmt.Printf("已自动生成服务端配置 %s\n  token: %s\n", cfgPath, token)
			fmt.Println("请将该 token 同步到所有客户端。")
		} else {
			fmt.Printf("已生成客户端配置模板 %s\n  ⚠ 请编辑 server_addr / token / tunnels 后再启用服务。\n", cfgPath)
		}
	}
	if m.opts.Start {
		if err := m.Start(); err != nil {
			return err
		}
	} else {
		fmt.Printf("服务 %s 已安装（开机自启），可用 service start 启动\n", m.opts.Name)
	}
	return nil
}

func (m *winManager) Uninstall() error {
	mm, err := m.connect()
	if err != nil {
		return err
	}
	defer mm.Disconnect()
	s, err := mm.OpenService(m.opts.Name)
	if err != nil {
		return fmt.Errorf("服务 %s 未安装", m.opts.Name)
	}
	defer s.Close()
	if err := m.stopAndWait(s); err != nil {
		return err
	}
	if err := s.Delete(); err != nil {
		return fmt.Errorf("删除服务失败: %w", err)
	}
	fmt.Printf("服务 %s 已卸载\n", m.opts.Name)
	return nil
}

func (m *winManager) Start() error {
	mm, err := m.connect()
	if err != nil {
		return err
	}
	defer mm.Disconnect()
	s, err := mm.OpenService(m.opts.Name)
	if err != nil {
		return fmt.Errorf("服务 %s 未安装", m.opts.Name)
	}
	defer s.Close()
	if st, err := s.Query(); err == nil && st.State == svc.Running {
		fmt.Printf("服务 %s 已在运行\n", m.opts.Name)
		return nil
	}
	if err := s.Start(); err != nil {
		return fmt.Errorf("启动服务失败: %w", err)
	}
	fmt.Printf("服务 %s 已启动\n", m.opts.Name)
	return nil
}

func (m *winManager) Stop() error {
	mm, err := m.connect()
	if err != nil {
		return err
	}
	defer mm.Disconnect()
	s, err := mm.OpenService(m.opts.Name)
	if err != nil {
		return fmt.Errorf("服务 %s 未安装", m.opts.Name)
	}
	defer s.Close()
	if st, err := s.Query(); err == nil && st.State != svc.Running {
		fmt.Printf("服务 %s 未在运行\n", m.opts.Name)
		return nil
	}
	if err := m.stopAndWait(s); err != nil {
		return err
	}
	fmt.Printf("服务 %s 已停止\n", m.opts.Name)
	return nil
}

func (m *winManager) Restart() error {
	mm, err := m.connect()
	if err != nil {
		return err
	}
	defer mm.Disconnect()
	s, err := mm.OpenService(m.opts.Name)
	if err != nil {
		return fmt.Errorf("服务 %s 未安装", m.opts.Name)
	}
	defer s.Close()
	if err := m.stopAndWait(s); err != nil {
		return err
	}
	if err := s.Start(); err != nil {
		return fmt.Errorf("重启服务失败: %w", err)
	}
	fmt.Printf("服务 %s 已重启\n", m.opts.Name)
	return nil
}

func (m *winManager) Status() (*Status, error) {
	mm, err := m.connect()
	if err != nil {
		return nil, err
	}
	defer mm.Disconnect()
	st := &Status{Name: m.opts.Name}
	s, err := mm.OpenService(m.opts.Name)
	if err != nil {
		return st, nil // 未安装
	}
	defer s.Close()
	st.Installed = true
	if q, err := s.Query(); err == nil {
		st.Running = q.State == svc.Running
	}
	if cfg, err := s.Config(); err == nil {
		st.Details = fmt.Sprintf("ImagePath: %s", cfg.BinaryPathName)
		if exe, err := os.Executable(); err == nil && !strings.Contains(cfg.BinaryPathName, filepath.Base(exe)) {
			st.Details += "（⚠ 注册路径与当前二进制不一致，服务可能无法启动，请重新 install）"
		}
	}
	return st, nil
}

// deleteService 停止（若在运行）并删除服务，供 --force 覆盖安装使用。
func (m *winManager) deleteService(mm *mgr.Mgr) error {
	s, err := mm.OpenService(m.opts.Name)
	if err != nil {
		return err
	}
	defer s.Close()
	if err := m.stopAndWait(s); err != nil {
		return err
	}
	return s.Delete()
}

// stopAndWait 若服务在运行则发送停止请求并轮询等待进入 STOPPED（超时 30s）。
func (m *winManager) stopAndWait(s *mgr.Service) error {
	st, err := s.Query()
	if err != nil {
		return err
	}
	if st.State != svc.Running {
		return nil
	}
	if _, err := s.Control(svc.Stop); err != nil {
		// 停止请求未被接受也继续等待，避免竞态
		logging.Warnf("发送停止请求失败: %v", err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		cur, err := s.Query()
		if err != nil {
			return err
		}
		if cur.State == svc.Stopped {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("等待服务 %s 停止超时", m.opts.Name)
}

// handler 是 svc.Handler 实现：在 Execute 内跑角色，响应 SCM 的停止/关机请求。
type handler struct {
	opts Options
	load func(role Role, cfgPath string) (*roleProc, error) // 可注入用于单测，默认 loadRole
}

func (h *handler) loadRole(role Role, cfgPath string) (*roleProc, error) {
	if h.load != nil {
		return h.load(role, cfgPath)
	}
	return loadRole(role, cfgPath)
}

func (h *handler) Execute(_ []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32) {
	// 服务无控制台：先把日志重定向到文件（打开失败不阻断启动，best-effort）
	logFile := defaultLogPath(h.opts)
	if f, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
		logging.SetOutput(f)
		defer f.Close()
	} else {
		logging.Warnf("打开日志文件 %s 失败，日志将输出到 stdout（服务模式下不可见）: %v", logFile, err)
	}

	p, err := h.loadRole(h.opts.Role, h.opts.ConfigPath)
	if err != nil {
		logging.Errorf("加载配置/角色失败: %v", err)
		return false, 1
	}

	s <- svc.Status{State: svc.StartPending, WaitHint: 30000}
	errCh := make(chan error, 1)
	go func() { errCh <- p.run() }()
	s <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	logging.Infof("nptunnel %s 服务已启动", h.opts.Role)

	for {
		select {
		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				s <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				logging.Infof("收到停止请求，正在优雅停止...")
				s <- svc.Status{State: svc.StopPending, WaitHint: 30000}
				p.stop()
				if err := <-errCh; err != nil {
					logging.Errorf("角色退出异常: %v", err)
					return false, 1
				}
				logging.Infof("nptunnel %s 服务已停止", h.opts.Role)
				return false, 0
			default:
				// 忽略其它控制请求
			}
		case err := <-errCh:
			// 角色自行退出（如客户端认证失败）→ 非零退出码让 SCM / 恢复策略感知
			s <- svc.Status{State: svc.Stopped}
			if err != nil {
				logging.Errorf("nptunnel %s 进程异常退出: %v", h.opts.Role, err)
				return false, 1
			}
			return false, 0
		}
	}
}
