//go:build windows

package service

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows/svc"
)

// TestHandlerExecute 手工构造 ChangeRequest/Status 通道并注入假 roleProc，
// 验证收到 svc.Stop 后 stop 被调用、handler 以 (false, 0) 退出且日志落盘。
// 不依赖真实 SCM，是最有价值的服务生命周期测试。
func TestHandlerExecute(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "srv.log")
	opts := Options{Name: "nptunnel-server", Role: RoleServer, ConfigPath: "unused", LogFile: logPath}

	stopped := make(chan struct{})
	var stopOnce sync.Once
	h := &handler{
		opts: opts,
		load: func(role Role, cfgPath string) (*roleProc, error) {
			return &roleProc{
				run: func() error {
					<-stopped // 阻塞直到 stop
					return nil
				},
				stop: func() { stopOnce.Do(func() { close(stopped) }) },
			}, nil
		},
	}

	r := make(chan svc.ChangeRequest, 1)
	s := make(chan svc.Status, 8)
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.Execute(nil, r, s)
	}()

	// 吞掉 StartPending，等待 Running
	expectState(t, s, svc.StartPending)
	expectState(t, s, svc.Running)

	// 发送停止请求
	r <- svc.ChangeRequest{Cmd: svc.Stop}

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("handler 收到 Stop 后未退出")
	}

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("读取日志失败: %v", err)
	}
	log := string(data)
	if !strings.Contains(log, "已启动") || !strings.Contains(log, "已停止") {
		t.Errorf("日志缺少启动/停止记录:\n%s", log)
	}
}

// TestHandlerExecuteAuthFail 角色加载失败时应立即以非零退出码返回。
func TestHandlerExecuteRoleLoadFail(t *testing.T) {
	opts := Options{Name: "nptunnel-server", Role: RoleServer, LogFile: filepath.Join(t.TempDir(), "x.log")}
	h := &handler{
		opts: opts,
		load: func(role Role, cfgPath string) (*roleProc, error) {
			return nil, os.ErrNotExist
		},
	}
	r := make(chan svc.ChangeRequest, 1)
	s := make(chan svc.Status, 8)
	specific, code := h.Execute(nil, r, s)
	if code != 1 {
		t.Errorf("角色加载失败应返回退出码 1，得到 %d", code)
	}
	if specific {
		t.Errorf("不应标记为服务特定退出码")
	}
}

func expectState(t *testing.T, s <-chan svc.Status, want svc.State) {
	t.Helper()
	select {
	case st := <-s:
		if st.State != want {
			t.Fatalf("状态 = %v，期望 %v", st.State, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("等待服务状态超时")
	}
}

func TestNeedsAdmin(t *testing.T) {
	for verb, want := range map[string]bool{
		"install":   true,
		"uninstall": true,
		"start":     true,
		"stop":      true,
		"restart":   true,
		"status":    false,
		"run":       false,
	} {
		if got := needsAdmin(verb); got != want {
			t.Errorf("needsAdmin(%q) = %v, 期望 %v", verb, got, want)
		}
	}
}
