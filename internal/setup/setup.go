// Package setup 提供 nptunnel 的 Web 初始配置向导。
//
// 双击 / 无参数运行且未检测到有效配置（或 mode 缺失）时启动：监听回环地址，
// 自动打开系统浏览器，用户在页面中完成服务端或客户端的初始配置。保存成功后
// 写入统一配置文件（nptunnel.json），随后由调用方重启进程进入运行流程。
package setup

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"nptunnel/internal/config"
	"nptunnel/internal/logging"
	"nptunnel/internal/version"
)

// defaultPort 是初始配置向导的默认监听端口（仅绑定回环地址）。
const defaultPort = 7676

//go:embed setup.html
var setupHTML []byte

// setupRequest 是向导保存请求体：mode 为运行角色，config 为对应角色的扁平字段。
type setupRequest struct {
	Mode   string         `json:"mode"`
	Config map[string]any `json:"config"`
}

// Run 启动初始配置向导并阻塞，直至配置保存成功（返回 nil）或进程被中断。
// cfgPath 为统一配置文件路径；保存成功后由调用方调用 service.RestartSelf() 重启。
func Run(cfgPath string) error {
	ln, err := listenLoopback()
	if err != nil {
		return fmt.Errorf("启动配置向导失败: %w", err)
	}

	done := make(chan struct{}, 1)
	srv := &http.Server{
		Handler:           routes(cfgPath, done),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			logging.Errorf("配置向导服务异常退出: %v", err)
		}
	}()
	defer srv.Close()

	url := "http://" + ln.Addr().String()
	fmt.Printf("\n========================================\n")
	fmt.Printf("  nptunnel 初始配置向导\n")
	fmt.Printf("  请在浏览器中访问: %s\n", url)
	fmt.Printf("  完成配置保存后，本程序将自动开始运行。\n")
	fmt.Printf("========================================\n\n")
	openBrowser(url)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	select {
	case <-done:
		time.Sleep(300 * time.Millisecond) // 让 HTTP 响应先写回浏览器
		return nil
	case <-sig:
		return fmt.Errorf("配置向导被用户中断")
	}
}

// listenLoopback 监听回环地址；默认端口被占用时自动顺延到空闲端口。
func listenLoopback() (net.Listener, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(defaultPort))
	if err == nil {
		return ln, nil
	}
	return net.Listen("tcp", "127.0.0.1:0")
}

// routes 注册向导路由（仅回环监听，无需鉴权）。
func routes(cfgPath string, done chan<- struct{}) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", handlePage)
	mux.HandleFunc("GET /api/meta", handleMeta(cfgPath))
	mux.HandleFunc("POST /api/setup", handleSetup(cfgPath, done))
	return mux
}

// handlePage 返回内嵌向导页面。
func handlePage(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(setupHTML)
}

// handleMeta 返回版本号与现有统一配置（token 已掩码），供页面预填。
func handleMeta(cfgPath string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		cur := config.LoadUnifiedPartial(cfgPath)
		writeJSON(w, http.StatusOK, map[string]any{
			"version": version.Version,
			"mode":    cur.Mode,
			"server":  config.ServerConfigMap(&cur.Server),
			"client":  config.ClientConfigMap(&cur.Client),
		})
	}
}

// handleSetup 接收向导保存请求：校验并写入统一配置，成功后通知 Run 返回。
func handleSetup(cfgPath string, done chan<- struct{}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		var req setupRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式错误: " + err.Error()})
			return
		}
		if req.Mode != config.ModeServer && req.Mode != config.ModeClient {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请选择运行角色（服务端或客户端）"})
			return
		}
		data, err := json.Marshal(req.Config)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式错误: " + err.Error()})
			return
		}
		if _, err := config.SetupUnified(cfgPath, req.Mode, data); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "配置已保存，正在启动..."})
		done <- struct{}{}
	}
}

// writeJSON 以统一格式输出 JSON 响应。
func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// openBrowser 尝试用系统默认浏览器打开 URL（失败仅告警，不影响向导运行）。
func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		logging.Warnf("自动打开浏览器失败: %v（请手动访问 %s）", err, url)
	}
}
