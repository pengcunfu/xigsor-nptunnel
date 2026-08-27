# nptunnel

一个用 Go 编写的**轻量级内网穿透工具**（TCP / UDP 转发），功能类似 frp，但更轻量、更简单——**仅依赖 golang.org/x/sys**（Go 官方扩展库，用于 Windows 服务；Linux 端仍零外部依赖），单文件二进制即可部署。

## 特性

- 🚀 **轻量高效**：几乎纯标准库实现（唯一依赖 golang.org/x/sys 用于 Windows 服务），单二进制（约 3MB）
- 🛠️ **服务模式**：内置 `service` 子命令，支持安装 / 卸载 / 启动 / 停止 / 重启 / 状态查询（Linux systemd / Windows 服务）
- ⚡ **双击即用**：无参数直接运行，自动读取统一配置；尚未配置时自动打开 Web 初始配置向导，浏览器中完成配置即可启动
- 📄 **统一配置**：服务端与客户端共用一份 `nptunnel.json`（`mode` 决定角色），免去手工指定配置文件
- 📊 **Web 监控面板**：服务端与客户端各内置监控面板，实时查看隧道流量 / 连接状态，表单化编辑配置并一键重启
- 🔀 **TCP 转发**：任意 TCP 服务穿透（SSH、RDP、HTTP、数据库等）
- 🌐 **UDP 转发**：任意 UDP 服务穿透（DNS、游戏、VoIP 等）
- 🔒 **Token 认证**：客户端需携带与服务端一致的令牌才能接入
- 🔄 **断线自动重连**：客户端与服务端断开后自动重连并恢复隧道
- 💓 **心跳保活**：双向心跳检测，自动清理失效连接
- 🖥️ **跨平台**：Windows / Linux / macOS，支持交叉编译
- 📄 **JSON 配置**：简单直观的配置文件

## 架构

```
公网用户 ──> [服务端 nptunnel server] ──控制/数据连接──> [客户端 nptunnel client] ──> 内网服务
             (公网 IP 机器)                                (内网机器)
```

- **服务端**（`nptunnel server`）：部署在具有公网 IP 的机器上，为每个隧道监听公网端口。
- **客户端**（`nptunnel client`）：部署在内网机器上，连接服务端并注册隧道，将公网流量转发到本地服务。

## 快速开始

### 1. 构建

```bash
# Windows
go build -trimpath -ldflags="-s -w" -o nptunnel.exe .
# 或直接运行 build.bat

# Linux / macOS
make build
```

### 2. 双击即用（推荐）

把 `nptunnel.exe` 放到任意目录，**双击运行**（无参数）即可：

1. 若 exe 同目录已有 `nptunnel.json`（服务端与客户端共用的一份配置，`mode` 决定角色）→ 自动读取并直接运行；
2. 若尚未配置 → 控制台显示 Web 初始配置向导地址（并自动打开浏览器，默认 `http://127.0.0.1:7676`），在页面中选择角色、填写表单、保存即自动启动；
3. 之后再次双击即可直接运行；随时执行 `nptunnel setup` 可重新打开向导修改配置。

> 提示：配置保存在 exe 同目录的 `nptunnel.json`，拷贝整个文件夹即可迁移；也可在监控面板（默认服务端 `7001` / 客户端 `7002` 端口）中表单化编辑并保存重启。

### 3. 准备配置（手动 / CLI 方式）

复制示例配置并修改：

```bash
cp configs/nptunnel.example.json nptunnel.json   # 统一配置（服务端 + 客户端）
# 或使用独立的单角色配置：
cp configs/server.example.json server.json   # 公网服务器上
cp configs/client.example.json client.json   # 内网机器上
```

`server.json`（服务端）：

```json
{
  "bind_addr": "0.0.0.0",
  "bind_port": 7000,
  "token": "请修改为强随机令牌",
  "heartbeat_interval": 10,
  "heartbeat_timeout": 30,
  "log_level": "info"
}
```

`client.json`（客户端）：

```json
{
  "server_addr": "你的公网服务器IP",
  "server_port": 7000,
  "token": "请修改为与服务端一致的令牌",
  "name": "my-pc",
  "reconnect_delay": 3,
  "tunnels": [
    {
      "name": "ssh",
      "type": "tcp",
      "local_ip": "127.0.0.1",
      "local_port": 22,
      "remote_port": 2222
    },
    {
      "name": "dns",
      "type": "udp",
      "local_ip": "127.0.0.1",
      "local_port": 53,
      "remote_port": 5353
    }
  ],
  "log_level": "info"
}
```

### 4. 启动

```bash
# 双击 / 无参数：按 nptunnel.json 的 mode 自动运行（推荐）
./nptunnel

# 或显式指定角色与独立配置文件
./nptunnel server -c server.json    # 公网服务器上启动服务端
./nptunnel client -c client.json    # 内网机器上启动客户端
```

启动后，公网用户通过 `服务器IP:2222` 即可访问内网机器的 SSH（22 端口），通过 `服务器IP:5353` 可访问内网的 DNS 服务（53 端口）。

### 5. 一键部署服务端到远程 Linux（测试用）

`deploy_server.py` 通过 SSH 密码认证把服务端部署到远程 Linux，自动完成交叉编译、上传、启动与校验。**配置读取 `.env` 文件**（模板见 `.env.example`，`.env` 不会提交到 git）：

```bash
# 依赖：Python 3.8+ 与 paramiko
pip install paramiko

# 1. 复制模板并填写远程 IP / 用户名 / 密码
cp .env.example .env

# 2. 直接运行（无需任何命令行参数）
python deploy_server.py
```

`.env` 支持字段：

| 键 | 必填 | 说明 |
|----|------|------|
| `NP_HOST` / `NP_USER` / `NP_PASSWORD` | 是 | 远程 IP、SSH 用户名、密码（缺省会交互输入） |
| `NP_PORT` | 否 | SSH 端口，默认 `22` |
| `NP_ARCH` | 否 | `amd64` / `arm64`，默认 `amd64` |
| `NP_TOKEN` | 否 | 指定 token；留空自动生成强随机令牌 |
| `NP_CONFIG` | 否 | 复用本地 `server.json`；留空自动生成默认配置 |
| `NP_BINARY` | 否 | 使用已有 Linux 二进制，跳过编译 |
| `NP_INSTALL_DIR` / `NP_CONFIG_DIR` | 否 | 远程安装/配置目录（自动判断 root） |
| `NP_NO_SYSTEMD` | 否 | `true` 强制 nohup 启动 |
| `NP_DRY_RUN` | 否 | `true` 仅打印部署计划 |

- 部署位置：root + systemd 环境安装为 `nptunnel` 服务（开机自启）；否则 `nohup` 后台运行于 `~/nptunnel/`。
- 未指定 token 时自动生成强随机令牌，部署完成后会打印，供配置客户端使用。
- 已设置的环境变量优先级高于 `.env`（如 `set NP_PASSWORD=xxx` 后运行）。

## 服务模式（systemd / Windows 服务）

nptunnel 内置服务模式，可把 `server` / `client` 注册为系统服务，开机自启，由系统守护进程（systemd / SCM）管理崩溃重启。

```bash
nptunnel service install    [--role server|client] [--config <路径>] [--name <服务名>] [--start] [--force]
nptunnel service uninstall  [--role server|client] [--name <服务名>]
nptunnel service start|stop|restart [--role server|client] [--name <服务名>]
nptunnel service status     [--role server|client] [--name <服务名>]
nptunnel service run        [--role server|client] [--config <路径>] [--name <服务名>]
```

- **Linux**：安装为 systemd 服务（root 用系统级单元 `/etc/systemd/system/`，非 root 用用户级单元 `~/.config/systemd/user/`），日志进 journald（`journalctl -u nptunnel-server -f`）。
- **Windows**：安装为 SCM 服务（**需要管理员权限**），日志写入 `%ProgramData%\nptunnel\logs\nptunnel-<role>.log`。

默认服务名 `nptunnel-<role>`；默认配置路径：Linux root `/etc/nptunnel/<role>.json`、非 root `~/nptunnel/<role>.json`、Windows `%ProgramData%\nptunnel\<role>.json`。

`install` 时若配置文件不存在会自动生成：

- **server**：生成默认配置 + 随机强 token（打印出来，需同步到所有客户端）；
- **client**：生成占位模板（请编辑 `server_addr` / `token` / `tunnels` 后再启用）。

注意：

- 服务注册使用安装时的**二进制绝对路径**，移动二进制后需 `uninstall` 再重新 `install`（`status` 会提示路径不一致）。
- Linux 非 root 的用户级服务，重启后若不随用户启动，需执行 `loginctl enable-linger $USER` 开启常驻。
- Windows 下 `service` 的 install / uninstall / start / stop / restart 需要管理员权限；未以管理员身份运行时，程序会自动请求 UAC 提权并以管理员身份重新执行（`status` / `run` 无需提权）。
- `service run` 在交互会话中以前台方式运行（等价于 `server` / `client` 子命令），便于调试。

**Windows 验证清单（管理员 PowerShell）**：

```powershell
.\nptunnel.exe service install --role server          # 自动生成 %ProgramData%\nptunnel\server.json + token
sc query nptunnel-server                               # RUNNING / AUTO_START
.\nptunnel.exe service status --role server
.\nptunnel.exe service restart --role server
Get-Content "$env:ProgramData\nptunnel\logs\nptunnel-server.log"
.\nptunnel.exe service stop --role server
.\nptunnel.exe service uninstall --role server
```

**Linux 验证清单**：

```bash
sudo ./nptunnel service install --role server         # 自动生成 /etc/nptunnel/server.json + token
systemctl status nptunnel-server && journalctl -u nptunnel-server -f
sudo ./nptunnel service restart --role server
sudo ./nptunnel service stop --role server
sudo ./nptunnel service uninstall --role server
# 非 root 客户端：./nptunnel service install --role client && systemctl --user status nptunnel-client
```

## 监控面板（Web 面板）

服务端与客户端各内置一个 Web 监控面板（默认开启，纯静态页面 + JSON API，无外部依赖）：

- **服务端面板**：`http://<服务器IP>:7001/`
- **客户端面板**：`http://127.0.0.1:7002/`（默认仅本机可访问）

面板提供：

- **概览**：角色、版本、运行时长、Go 运行时信息、PID、主机名、配置路径。
- **客户端 / 隧道**：在线客户端列表、每隧道实时流量（下行=公网用户→内网服务，上行=内网服务→公网用户）、活跃连接数、UDP 会话数。
- **配置**：表单化编辑配置（服务端 / 客户端字段，客户端含动态隧道列表），**保存后自动重启进程生效**。
- **重启**：一键重启（systemd / Windows 服务模式下由守护进程自动拉起；前台运行自动以相同参数重新执行）。

**鉴权**：通过配置文件设置 `web_token` 后，所有 `/api/*` 接口需要访问令牌（页面打开后按提示输入，或 URL 追加 `?token=<令牌>`）。

> ⚠️ 服务端面板默认监听 `0.0.0.0`（公网可达）。**强烈建议设置 `web_token`**，否则任何能访问该端口的人都可以查看统计、修改配置并触发重启。

## 配置说明

### 统一配置 `nptunnel.json`（推荐）

双击 / 无参数运行时读取**exe 同目录**的 `nptunnel.json`，服务端与客户端共用一份，`mode` 决定运行角色：

| 字段 | 说明 |
|------|------|
| `mode` | `server` 或 `client`，决定本次运行角色；未配置时自动打开 Web 初始配置向导 |
| `server` | 服务端配置对象，字段同下方 `server.json` 表 |
| `client` | 客户端配置对象，字段同下方 `client.json` 表（含 `tunnels`） |

运行中的监控面板编辑配置时，只会写回本文件**对应角色的分片**，另一分片与 `mode` 保持不变。示例见 `configs/nptunnel.example.json`。

### 服务端 `server.json`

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

### 客户端 `client.json`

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
| `type` | `tcp` 或 `udp` |
| `local_ip` | 本地服务地址（默认 `127.0.0.1`） |
| `local_port` | 本地服务端口 |
| `remote_port` | 服务端对外监听端口（公网用户访问的端口） |

## 测试

```bash
go test ./...
```

包含：
- **协议层单元测试**：帧编码/解码、粘包处理、超限保护
- **端到端集成测试**：真实起服务端 + 客户端 + 本地回显服务，验证 TCP / UDP 隧道转发

## 项目结构

```
nptunnel/
├── main.go                    # 入口：双击/无参数自动运行、server / client / setup / service 子命令分发
├── internal/
│   ├── protocol/              # 通信协议（帧格式、消息类型、心跳、双向管道）
│   ├── config/                # JSON 配置加载与校验（含统一配置 nptunnel.json）
│   ├── server/                # 服务端实现（TCP 代理、UDP 中继）
│   ├── client/                # 客户端实现（自动重连、隧道转发）
│   ├── service/               # 服务模式（systemd / Windows 服务管理）
│   ├── setup/                 # Web 初始配置向导（首次配置）
│   ├── web/                   # 内置 Web 监控面板（API + 嵌入页面）
│   ├── version/               # 版本号常量
│   └── logging/               # 分级日志（支持重定向到文件）
├── configs/                   # 示例配置
├── build.bat                  # Windows 构建脚本
├── Makefile                   # Linux/macOS 构建脚本
└── e2e_test.go                # 端到端集成测试
```

## 安全说明

- 请务必设置强随机 `token`，防止未授权连接。
- 服务端防火墙只需开放控制端口和所需隧道端口。
- 本工具用于合法用途（个人 NAS 访问、远程办公等），请遵守相关法律法规。

## 更新日志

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
- 新增服务模式：`nptunnel service install|uninstall|start|stop|restart|status|run`，支持 Linux systemd 与 Windows 服务，配置缺失自动生成
- 引入 golang.org/x/sys（用于 Windows 服务；Linux 仍零外部依赖）

### v0.1.0 (2026-08-27)
- 首次发布：TCP / UDP 穿透、Token 认证、自动重连、心跳保活
- 纯 Go 标准库实现，零第三方依赖
