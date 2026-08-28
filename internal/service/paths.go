package service

import (
	"os"
	"path/filepath"
	"runtime"
)

// defaultDirs 计算默认配置/日志目录（纯函数，注入环境信息便于跨平台单测）。
// Linux 非 root 返回空 logDir（走 journald，不需要文件日志）。
func defaultDirs(home string, root, isWindows bool) (configDir, logDir string) {
	if isWindows {
		base := os.Getenv("ProgramData")
		if base == "" {
			base = home
		}
		return filepath.Join(base, "nptunnel"), filepath.Join(base, "nptunnel", "logs")
	}
	if root {
		return "/etc/nptunnel", ""
	}
	return filepath.Join(home, "nptunnel"), ""
}

// resolveConfigPath 返回 install / run 实际使用的配置文件路径：
// 显式 --config 转绝对路径（服务进程 CWD 不一定是期望目录），
// 缺省用平台默认路径（<role>.toml）。
func resolveConfigPath(opts Options) (string, error) {
	if opts.ConfigPath != "" {
		abs, err := filepath.Abs(opts.ConfigPath)
		if err != nil {
			return "", err
		}
		return abs, nil
	}
	if currentIsWindows() {
		// 配置与二进制放在同一目录，便于整体拷贝部署；
		// 安装/运行的服务进程也通过 os.Executable 指向该文件。
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		return filepath.Join(filepath.Dir(exe), string(opts.Role)+".toml"), nil
	}
	home, _ := os.UserHomeDir()
	cfgDir, _ := defaultDirs(home, currentIsRoot(), false)
	return filepath.Join(cfgDir, string(opts.Role)+".toml"), nil
}

// defaultLogPath 返回 Windows 服务模式的默认日志文件路径。
func defaultLogPath(opts Options) string {
	if opts.LogFile != "" {
		return opts.LogFile
	}
	home, _ := os.UserHomeDir()
	_, logDir := defaultDirs(home, false, true)
	return filepath.Join(logDir, "nptunnel-"+string(opts.Role)+".log")
}

// currentIsWindows 报告当前是否 Windows 平台。
func currentIsWindows() bool { return runtime.GOOS == "windows" }

// currentIsRoot 报告当前进程是否以 root 运行（Windows 恒为 false，管理员判断在 mgr 层）。
func currentIsRoot() bool { return os.Geteuid() == 0 }
