# nptunnel

一个用 Go 编写的**轻量级内网穿透工具**（TCP / UDP 转发），功能类似 frp，但更轻量、更简单——**零第三方依赖**，仅使用 Go 标准库实现，单文件二进制即可部署。

## 特性

- 🚀 **轻量高效**：纯标准库实现，单二进制（约 3MB），无任何外部依赖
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

### 2. 准备配置

复制示例配置并修改：

```bash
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

### 3. 启动

```bash
# 公网服务器上启动服务端
./nptunnel server -c server.json

# 内网机器上启动客户端
./nptunnel client -c client.json
```

启动后，公网用户通过 `服务器IP:2222` 即可访问内网机器的 SSH（22 端口），通过 `服务器IP:5353` 可访问内网的 DNS 服务（53 端口）。

### 4. 一键部署服务端到远程 Linux（测试用）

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

## 配置说明

### 服务端 `server.json`

| 字段 | 默认值 | 说明 |
|------|--------|------|
| `bind_addr` | `0.0.0.0` | 控制连接监听地址 |
| `bind_port` | `7000` | 控制连接监听端口 |
| `token` | — | 认证令牌，**必须设置**，客户端需一致 |
| `heartbeat_interval` | `10` | 心跳间隔（秒） |
| `heartbeat_timeout` | `30` | 心跳超时（秒），超过则判定连接失效 |
| `log_level` | `info` | 日志级别：`debug` / `info` / `warn` / `error` |

### 客户端 `client.json`

| 字段 | 默认值 | 说明 |
|------|--------|------|
| `server_addr` | — | 服务端地址（IP 或域名） |
| `server_port` | `7000` | 服务端控制端口 |
| `token` | — | 认证令牌，须与服务端一致 |
| `name` | `default` | 客户端名称（服务端日志中显示） |
| `reconnect_delay` | `3` | 断线重连间隔（秒） |
| `tunnels` | — | 隧道列表，见下表 |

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
├── main.go                    # 入口：server / client 子命令分发
├── internal/
│   ├── protocol/              # 通信协议（帧格式、消息类型、心跳、双向管道）
│   ├── config/                # JSON 配置加载与校验
│   ├── server/                # 服务端实现（TCP 代理、UDP 中继）
│   └── client/                # 客户端实现（自动重连、隧道转发）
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

### v0.1.0 (2026-08-27)
- 首次发布：TCP / UDP 穿透、Token 认证、自动重连、心跳保活
- 纯 Go 标准库实现，零第三方依赖
