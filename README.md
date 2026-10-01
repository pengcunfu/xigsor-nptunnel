# nptunnel

一个用 Go 编写的**轻量级内网穿透工具**（TCP / UDP 转发），功能类似 frp，但更轻量、更简单——**仅依赖 golang.org/x/sys**（用于 Windows 服务）与 **go-toml**（TOML 配置解析），核心转发逻辑仍为纯标准库。

从 v0.4.0 起，**服务端与客户端拆分为两个独立二进制**：`nptunnel-server` 使用服务端配置 `server.toml`，`nptunnel-client` 使用客户端配置 `client.toml`，职责单一、互不耦合。配置文件使用 **TOML** 格式。

## 特性

- **轻量高效**：几乎纯标准库实现（唯一依赖 golang.org/x/sys 用于 Windows 服务）
- **拆分式二进制**：`nptunnel-server` / `nptunnel-client` 两个独立二进制，各自读取自己的配置（`server.toml` / `client.toml`），按需部署、互不携带
- **服务模式**：两个二进制各自内置 `service` 子命令（角色已固定，无需 `--role`），支持安装 / 卸载 / 启动 / 停止 / 重启 / 状态查询（Linux systemd / Windows 服务）
- **Web 监控面板**：服务端与客户端各内置监控面板，实时查看隧道流量 / 连接状态，表单化编辑配置并一键重启
- **TCP 转发**：任意 TCP 服务穿透（SSH、RDP、HTTP、数据库等）
- **UDP 转发**：任意 UDP 服务穿透（DNS、游戏、VoIP 等）
- **RDP 专项优化**：`rdp` 类型隧道针对 Windows 远程桌面做了低延迟调优（禁用 Nagle、短 keepalive、小缓冲），本地端口缺省 3389
- **Token 认证**：客户端需携带与服务端一致的令牌才能接入
- **断线自动重连**：客户端与服务端断开后自动重连并恢复隧道
- **心跳保活**：双向心跳检测，自动清理失效连接
- **跨平台**：Windows / Linux / macOS，支持交叉编译
- **TOML 配置**：配置文件使用 TOML 格式，简单直观

## 架构

```
公网用户 ──> [nptunnel-server] ──控制/数据连接──> [nptunnel-client] ──> 内网服务
             (公网 IP 机器, server.toml)            (内网机器, client.toml)
```

- **服务端**（`nptunnel-server`）：部署在具有公网 IP 的机器上，为每个隧道监听公网端口，使用 `server.toml`。
- **客户端**（`nptunnel-client`）：部署在内网机器上，连接服务端并注册隧道，将公网流量转发到本地服务，使用 `client.toml`。

## 快速开始

### 1. 构建（产物输出到 dist/）

```bash
# Windows
scripts\build.bat
# 或直接：
go build -trimpath -ldflags="-s -w" -o dist/nptunnel-server.exe ./cmd/nptunnel-server
go build -trimpath -ldflags="-s -w" -o dist/nptunnel-client.exe ./cmd/nptunnel-client

# 在仓库根目录执行（Linux / macOS / Git Bash / PowerShell / cmd 均可）
make build                  # 等价于 make server client，产物在 dist/
make                        # 不带目标时打印全部可用命令（help）
```

根目录 `Makefile` 汇总了构建、测试、本地运行、系统服务与远程部署等命令，`make` 后不带目标即可查看：

```bash
make help                   # 列出全部命令
make test                   # 运行全部测试
make cross-linux            # 交叉编译 Linux amd64 服务端 + 客户端
make deploy                 # 部署服务端到远程 Linux（读取 scripts/.env）
```

> 该 Makefile 同时兼容 POSIX shell 与 Windows `cmd.exe`：Windows 下若 PATH 中没有 `sh.exe`（例如直接从 PowerShell 调用 make），make 会退回 `cmd.exe`，此时 Makefile 会自动切换到 `if exist` / `rmdir /s /q` 等 cmd 语法。`scripts\build.bat` 仍可作为纯 Windows 构建入口。

### 2. 准备配置（两个独立文件）

```bash
cp configs/server.example.toml server.toml   # 公网服务器上（服务端配置）
cp configs/client.example.toml client.toml   # 内网机器上（客户端配置）
```

`server.toml`（服务端，公网机器）：

```toml
bind_addr = "0.0.0.0"
bind_port = 7000
token = "请修改为强随机令牌"
heartbeat_interval = 10
heartbeat_timeout = 30
log_level = "info"
```

`client.toml`（客户端，内网机器）：

```toml
server_addr = "你的公网服务器IP"
server_port = 7000
token = "请修改为与服务端一致的令牌"
name = "my-pc"
reconnect_delay = 3
heartbeat_interval = 10
heartbeat_timeout = 30
log_level = "info"

[[tunnels]]
name = "ssh"
type = "tcp"
local_ip = "127.0.0.1"
local_port = 22
remote_port = 2222

[[tunnels]]
name = "dns"
type = "udp"
local_ip = "127.0.0.1"
local_port = 53
remote_port = 5353
```

### 3. 启动

```bash
# 公网服务器上启动服务端（默认读取当前目录 server.toml）
./nptunnel-server
# 或指定配置文件
./nptunnel-server -c /etc/nptunnel/server.toml

# 内网机器上启动客户端（默认读取当前目录 client.toml）
./nptunnel-client
# 或指定配置文件
./nptunnel-client -c client.toml
```

启动后，公网用户通过 `服务器IP:2222` 即可访问内网机器的 SSH（22 端口），通过 `服务器IP:5353` 可访问内网的 DNS 服务（53 端口）。

### 4. 一键部署服务端到远程 Linux（测试用）

`scripts/deploy_server.py` 通过 SSH 密码认证把**服务端二进制 `nptunnel-server`** 部署到远程 Linux，自动完成交叉编译、上传、启动与校验（交叉编译产物保留在 `dist/`）。**配置读取 `scripts/.env` 文件**（模板见 `scripts/.env.example`，`.env` 不会提交到 git）：

```bash
# 依赖：Python 3.8+ 与 paramiko
pip install paramiko

# 1. 复制模板并填写远程 IP / 用户名 / 密码
cp scripts/.env.example scripts/.env

# 2. 直接运行（无需任何命令行参数）
python scripts/deploy_server.py
```

`.env` 支持字段：

| 键 | 必填 | 说明 |
|----|------|------|
| `DEPLOY_HOST` / `DEPLOY_USER` / `DEPLOY_PASSWORD` | 是 | 远程 IP、SSH 用户名、密码（缺省会交互输入） |
| `DEPLOY_PORT` | 否 | SSH 端口，默认 `22` |
| `DEPLOY_ARCH` | 否 | `amd64` / `arm64`，默认 `amd64` |
| `DEPLOY_TOKEN` | 否 | 指定 token；留空自动生成强随机令牌 |
| `DEPLOY_CONFIG` | 否 | 复用本地 `server.toml`；留空自动生成默认配置 |
| `DEPLOY_BINARY` | 否 | 使用已有的 Linux 服务端二进制，跳过编译 |
| `DEPLOY_INSTALL_DIR` / `DEPLOY_CONFIG_DIR` | 否 | 远程安装/配置目录（自动判断 root） |
| `DEPLOY_NO_SYSTEMD` | 否 | `true` 强制 nohup 启动 |
| `DEPLOY_DRY_RUN` | 否 | `true` 仅打印部署计划 |

- 部署位置：root + systemd 环境安装为 `nptunnel` 服务（开机自启）；否则 `nohup` 后台运行于 `~/nptunnel/`。
- 未指定 token 时自动生成强随机令牌，部署完成后会打印，供配置客户端使用。
- 已设置的环境变量优先级高于 `.env`（如 `export DEPLOY_PASSWORD=xxx` 后运行）。

## 服务模式（systemd / Windows 服务）

两个二进制都内置服务模式，把**各自的固定角色**注册为系统服务，开机自启，由系统守护进程（systemd / SCM）管理崩溃重启。角色已由二进制决定，因此不再需要 `--role` 选项。

```bash
# 服务端（nptunnel-server）：
nptunnel-server service install    [--config <路径>] [--name <服务名>] [--start] [--force]
nptunnel-server service uninstall  [--config <路径>] [--name <服务名>]
nptunnel-server service start|stop|restart [--config <路径>] [--name <服务名>]
nptunnel-server service status     [--config <路径>] [--name <服务名>]
nptunnel-server service run        [--config <路径>] [--name <服务名>]

# 客户端（nptunnel-client）：命令完全相同，只是角色固定为客户端。
```

- **Linux**：安装为 systemd 服务（root 用系统级单元 `/etc/systemd/system/`，非 root 用用户级单元 `~/.config/systemd/user/`），日志进 journald（`journalctl -u nptunnel-server -f`）。
- **Windows**：安装为 SCM 服务（**需要管理员权限**），日志写入 `%ProgramData%\nptunnel\logs\nptunnel-<role>.log`。

默认服务名 `nptunnel-server` / `nptunnel-client`；默认配置路径：Linux root `/etc/nptunnel/<role>.toml`、非 root `~/nptunnel/<role>.toml`、Windows `<程序所在目录>\<role>.toml`（配置与二进制同目录，便于整体拷贝部署）。

`install` 时若配置文件不存在会自动生成：

- **服务端**：生成默认配置 + 随机强 token（打印出来，需同步到所有客户端）；
- **客户端**：生成占位模板（请编辑 `server_addr` / `token` / `tunnels` 后再启用）。

注意：

- 服务注册使用安装时的**二进制绝对路径**，移动二进制后需 `uninstall` 再重新 `install`（`status` 会提示路径不一致）。
- Linux 非 root 的用户级服务，重启后若不随用户启动，需执行 `loginctl enable-linger $USER` 开启常驻。
- Windows 下全部 `service` 子命令需要管理员权限；未以管理员身份运行时会提示需要管理员权限，请以管理员身份重新运行（不自动提权）。
- `service run` 在交互会话中以前台方式运行（等价于直接运行二进制），便于调试。

**Windows 验证清单（管理员 PowerShell）**：

```powershell
.\nptunnel-server.exe service install          # 自动生成 <程序所在目录>\server.toml + token
sc query nptunnel-server                       # RUNNING / AUTO_START
.\nptunnel-server.exe service status
.\nptunnel-server.exe service restart
Get-Content "$env:ProgramData\nptunnel\logs\nptunnel-server.log"
.\nptunnel-server.exe service stop
.\nptunnel-server.exe service uninstall
```

**Linux 验证清单**：

```bash
sudo ./nptunnel-server service install         # 自动生成 /etc/nptunnel/server.toml + token
systemctl status nptunnel-server && journalctl -u nptunnel-server -f
sudo ./nptunnel-server service restart
sudo ./nptunnel-server service stop
sudo ./nptunnel-server service uninstall
# 非 root 客户端：./nptunnel-client service install && systemctl --user status nptunnel-client
```

## 监控面板（Web 面板）

服务端与客户端各内置一个 Web 监控面板（默认开启，纯静态页面 + JSON API，无外部依赖）：

- **服务端面板**：`http://<服务器IP>:7001/`
- **客户端面板**：`http://127.0.0.1:7002/`（默认仅本机可访问）

面板提供：

- **概览**：角色、版本、运行时长、Go 运行时信息、PID、主机名、配置路径。
- **客户端 / 隧道**：在线客户端列表、每隧道实时流量（下行=公网用户->内网服务，上行=内网服务->公网用户）、活跃连接数、UDP 会话数。
- **配置**：表单化编辑本端配置（服务端 / 客户端字段，客户端含动态隧道列表），**保存后自动重启进程生效**。
- **重启**：一键重启（systemd / Windows 服务模式下由守护进程自动拉起；前台运行自动以相同参数重新执行）。

**鉴权**：通过配置文件设置 `web_token` 后，面板首页与所有 `/api/*` 接口都需要访问令牌。未通过鉴权时，首页只显示一个最小登录页（不含任何面板内容），输入令牌后（或 URL 追加 `?token=<令牌>`、请求头 `X-Panel-Token`）才加载完整面板。首次登录成功后服务端会种下 `HttpOnly` 令牌 Cookie（30 天有效），此后浏览器自动携带，**无需每次输入**；令牌同时保存在浏览器 localStorage（`history.replaceState` 会从地址栏移除 `?token=`，避免残留于历史记录 / Referer）。

> 服务端面板默认监听 `0.0.0.0`（公网可达）。当面板监听非回环地址且未设置 `web_token` 时，程序会在启动时自动生成一个强随机令牌（日志中打印，保存一次面板配置后持久化到文件），杜绝面板默认无鉴权；`deploy_server.py` 部署时也会自动生成并写入 `server.toml`。

## 配置说明

### 服务端 `server.toml`

| 字段 | 默认值 | 说明 |
|------|--------|------|
| `bind_addr` | `0.0.0.0` | 控制连接监听地址 |
| `bind_port` | `7000` | 控制连接监听端口 |
| `token` | — | 认证令牌，**必须设置**，客户端需一致 |
| `heartbeat_interval` | `10` | 心跳间隔（秒） |
| `heartbeat_timeout` | `30` | 心跳超时（秒），超过则判定连接失效 |
| `log_level` | `info` | 日志级别：`debug` / `info` / `warn` / `error` |
| `web_enabled` | `true` | 是否启用监控面板 |
| `web_addr` | `0.0.0.0` | 面板监听地址 |
| `web_port` | `7001` | 面板端口 |
| `web_token` | `` | 面板访问令牌（空 = 无鉴权） |

### 客户端 `client.toml`

| 字段 | 默认值 | 说明 |
|------|--------|------|
| `server_addr` | — | 服务端地址（IP 或域名） |
| `server_port` | `7000` | 服务端控制端口 |
| `token` | — | 认证令牌，须与服务端一致 |
| `name` | `default` | 客户端名称（服务端日志中显示） |
| `reconnect_delay` | `3` | 断线重连间隔（秒） |
| `tunnels` | — | 隧道列表，见下表 |
| `web_enabled` | `true` | 是否启用监控面板 |
| `web_addr` | `127.0.0.1` | 面板监听地址 |
| `web_port` | `7002` | 面板端口 |
| `web_token` | `` | 面板访问令牌（空 = 无鉴权） |

### 隧道 `tunnels[]`

| 字段 | 说明 |
|------|------|
| `name` | 隧道名称（唯一） |
| `type` | `tcp`、`udp` 或 `rdp`（rdp 为 Windows 远程桌面专项优化，等价 TCP 但采用低延迟调优） |
| `local_ip` | 本地服务地址（默认 `127.0.0.1`） |
| `local_port` | 本地服务端口 |
| `remote_port` | 服务端对外监听端口（公网用户访问的端口） |

## 测试

```bash
go test ./...
```

包含：

- **协议层单元测试**：帧编码/解码、粘包处理、超限保护
- **配置 / 服务 / 面板单元测试**：配置校验与掩码、systemd 单元模板、Windows 服务 handler 生命周期、面板鉴权与 API
- **端到端集成测试**（`internal/e2e`）：真实起服务端 + 客户端 + 本地回显服务，验证 TCP / UDP 隧道转发

## 项目结构

```
nptunnel/
├── cmd/
│   ├── nptunnel-server/           # 服务端二进制入口（固定角色，读 server.toml）
│   └── nptunnel-client/           # 客户端二进制入口（固定角色，读 client.toml）
├── internal/
│   ├── cli/                       # 两个二进制的共享命令行入口（角色固定、无 --role）
│   ├── protocol/                  # 通信协议（帧格式、消息类型、心跳、双向管道）
│   ├── config/                    # TOML 配置加载与校验（server.toml / client.toml）
│   ├── server/                    # 服务端实现（TCP 代理、UDP 中继）
│   ├── client/                    # 客户端实现（自动重连、隧道转发）
│   ├── service/                   # 服务模式（systemd / Windows 服务管理）
│   ├── web/                       # 内置 Web 监控面板（API + 嵌入页面）
│   ├── e2e/                       # 端到端集成测试
│   ├── version/                   # 版本号常量
│   └── logging/                   # 分级日志（支持重定向到文件）
├── configs/                       # 示例配置（server.example.toml / client.example.toml）
├── Makefile                       # 构建 / 测试 / 运行 / 服务 / 部署 命令（make help 查看）
├── scripts/                       # 构建与部署脚本
│   ├── build.bat                  # Windows 构建脚本（输出到 dist/）
│   ├── deploy_server.py           # 服务端一键部署脚本（SSH）
│   └── .env.example               # 部署脚本配置模板
└── dist/                          # 编译产物（git 忽略）
```

## 安全说明

- 请务必设置强随机 `token`，防止未授权连接。
- 服务端防火墙只需开放控制端口和所需隧道端口。
- 本工具用于合法用途（个人 NAS 访问、远程办公等），请遵守相关法律法规。

## 更新日志

### v0.4.0 (2026-08-28)
- **拆分二进制**：服务端与客户端从单一 `nptunnel` 二进制拆分为 `nptunnel-server` / `nptunnel-client` 两个独立二进制，各自只读自己的配置（`server.toml` / `client.toml`）
- 移除统一配置 `nptunnel.json`、双击自动选角色与 Web 初始配置向导（`setup` 子命令），清理对应代码与示例
- `service` 子命令不再需要 `--role`（角色由二进制固定）；systemd 单元 `ExecStart` 直接指向独立二进制
- 项目结构改为 `cmd/nptunnel-server`、`cmd/nptunnel-client` 双入口，新增共享 `internal/cli` 命令行包
- 编译产物统一输出到 `dist/`；构建与部署脚本（`build.bat` / `Makefile` / `deploy_server.py` / `.env.example`）集中到 `scripts/`
- 配置文件改用 **TOML** 格式（`server.toml` / `client.toml`，引入 go-toml 依赖）；监控面板表单仍以 JSON 交互

### v0.3.0 (2026-08-27)
- 新增统一配置文件 `nptunnel.json`：服务端与客户端共用一份，`mode` 决定运行角色；监控面板编辑配置只写回对应分片
- 新增双击即用：无参数运行自动读取 exe 同目录的统一配置并直接启动；尚未配置时自动打开 Web 初始配置向导（`127.0.0.1:7676`）并唤起浏览器
- 新增 `nptunnel setup` 子命令：随时重新打开初始配置向导
- 修复前台模式下监控面板"保存/重启"可能丢失的竞态（角色停止后进程提前退出，未完成 re-exec）

### v0.2.1 (2026-08-27)
- 新增内置 Web 监控面板：服务端 / 客户端各一个，实时监控隧道流量、连接状态与运行信息，表单化编辑配置并保存后自动重启，支持一键重启
- 面板鉴权：`web_token` 可选的访问令牌（服务端面板默认 `0.0.0.0:7001`，客户端 `127.0.0.1:7002`）
- 隧道流量 / 连接 / UDP 会话计数与统计接口

### v0.2.0 (2026-08-27)
- 新增服务模式：`service install|uninstall|start|stop|restart|status|run`，支持 Linux systemd 与 Windows 服务，配置缺失自动生成
- 引入 golang.org/x/sys（用于 Windows 服务；Linux 仍零外部依赖）

### v0.1.0 (2026-08-27)
- 首次发布：TCP / UDP 穿透、Token 认证、自动重连、心跳保活
- 纯 Go 标准库实现，零第三方依赖




