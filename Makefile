# ============================================================
# nptunnel Makefile
#   位置：仓库根目录，编译产物统一输出到 dist/
#   用法：在仓库根目录执行 make <目标>
#   直接执行 make（不带目标）会打印所有可用命令
#
#   跨 shell 说明：本 Makefile 同时兼容 POSIX shell（Linux / macOS / Git Bash）
#   与 Windows cmd.exe（PowerShell 直接调用 make 时，PATH 中若没有 sh.exe，
#   make 会退回 cmd.exe）。两者差异由下方「Shell 适配」自动处理，无需手动选择。
# ============================================================

ROOT := $(abspath $(dir $(lastword $(MAKEFILE_LIST))))
DIST := $(ROOT)/dist

# ------------------------------------------------------------
# Shell 适配
#   Windows 下 make 在 PATH 中找不到 sh.exe 时会退回 cmd.exe（例如从 PowerShell
#   直接调用 make）。此时 $(SHELL) 变量仍显示 sh.exe，不能作为判断依据，因此用
#   探针检测：cmd.exe 会把 `echo $0` 原样输出成 "$0"，POSIX shell 则展开为
#   shell 名（不含 $）。据此选择对应的目录操作与路径写法。
# ------------------------------------------------------------
ifeq ($(OS),Windows_NT)
  ifneq ($(findstring $$,$(shell echo $$0)),)
    USE_CMD_SHELL := 1
  endif
endif

ifeq ($(USE_CMD_SHELL),1)
  # cmd.exe：不认 `mkdir -p` / `rm -rf`，且路径需用反斜杠
  DIST_NATIVE := $(subst /,\,$(DIST))
  NATIVE       = $(subst /,\,$(1))
  MKDIR_DIST   = if not exist "$(DIST_NATIVE)" mkdir "$(DIST_NATIVE)"
  CLEAN_DIST   = if exist "$(DIST_NATIVE)" rmdir /s /q "$(DIST_NATIVE)"
  DEPLOY_DRY   = set "DEPLOY_DRY_RUN=true" && $(PYTHON) scripts/deploy_server.py
else
  NATIVE       = $(1)
  MKDIR_DIST   = mkdir -p "$(DIST)"
  CLEAN_DIST   = rm -rf "$(DIST)"
  DEPLOY_DRY   = DEPLOY_DRY_RUN=true $(PYTHON) scripts/deploy_server.py
endif

SERVER_NAME := nptunnels
CLIENT_NAME := nptunnelc
LDFLAGS    := -s -w
PKG_SERVER := ./cmd/nptunnels
PKG_CLIENT := ./cmd/nptunnelc

# Windows 下二进制带 .exe 后缀（Git Bash 中 OS=Windows_NT）
ifeq ($(OS),Windows_NT)
EXE := .exe
else
EXE :=
endif
SERVER_BIN := $(DIST)/$(SERVER_NAME)$(EXE)
CLIENT_BIN := $(DIST)/$(CLIENT_NAME)$(EXE)

# 前台运行 / 服务目标使用的配置文件，可用 CONFIG=... 覆盖
CONFIG        ?= server.toml
CLIENT_CONFIG ?= client.toml
# 系统服务使用的配置路径；留空则用程序默认位置（Linux root: /etc/nptunnel/server.toml，
# Windows: 二进制所在目录\server.toml）
SERVICE_CONFIG     ?=
SERVICE_CONFIG_ARG := $(if $(SERVICE_CONFIG),--config $(SERVICE_CONFIG),)

# 部署脚本解释器：Windows 通常为 python，Linux 常为 python3
PYTHON ?= python

.DEFAULT_GOAL := help

.PHONY: help all build server client \
        cross-linux cross-linux-arm64 tidy fmt vet clean \
        test test-v race cover \
        run-server run-client \
        service-install service-uninstall service-start service-stop \
        service-restart service-status \
        deploy deploy-dry

# ------------------------------------------------------------
# 帮助：列出全部可用命令
#   用 $(info) 直接输出，不经过 shell —— cmd.exe 的 `echo "x"` 会把引号原样打印
# ------------------------------------------------------------
define HELP_TEXT
nptunnel - available commands

Build
  make build                Build server + client (current platform) -> dist/
  make server               Build server only
  make client               Build client only
  make cross-linux          Cross-compile server + client for Linux amd64
  make cross-linux-arm64    Cross-compile server + client for Linux arm64
  make tidy                 Tidy go.mod / go.sum
  make clean                Remove everything in dist/

Quality and tests
  make test                 Run all tests
  make test-v               Run all tests (verbose)
  make race                 Race detector (go test -race)
  make cover                Write dist/coverage.out and print per-func coverage
  make vet                  Static checks (go vet)
  make fmt                  Format code (go fmt)

Run locally (foreground, Ctrl+C to quit)
  make run-server           Run server, reads $(CONFIG) by default
  make run-client           Run client, reads $(CLIENT_CONFIG) by default

System service (server role; Linux systemd / Windows service)
  make service-install      Install as a system service and start it (root/admin)
  make service-uninstall    Uninstall the system service
  make service-start        Start the service
  make service-stop         Stop the service
  make service-restart      Restart the service
  make service-status       Show service status

Deploy to a remote Linux host (reads scripts/.env)
  make deploy               Cross-compile and deploy the server remotely
  make deploy-dry           Print the deploy plan only, no connection

Variable overrides:
  make run-server CONFIG=/etc/nptunnel/server.toml
  make run-client CLIENT_CONFIG=/etc/nptunnel/client.toml
  make service-install SERVICE_CONFIG=/etc/nptunnel/server.toml
  make deploy PYTHON=python3
endef

help:
	$(info $(HELP_TEXT))
	@:

# ------------------------------------------------------------
# 构建：服务端与客户端是两个独立二进制，各自使用自己的配置
#       （server.toml / client.toml）
# ------------------------------------------------------------
all: build

build: server client

server:
	@$(MKDIR_DIST)
	cd "$(ROOT)" && go build -trimpath -ldflags="$(LDFLAGS)" -o "$(SERVER_BIN)" $(PKG_SERVER)

client:
	@$(MKDIR_DIST)
	cd "$(ROOT)" && go build -trimpath -ldflags="$(LDFLAGS)" -o "$(CLIENT_BIN)" $(PKG_CLIENT)

# 交叉编译：Linux amd64
#   用 target-specific export 注入环境变量，避免 `VAR=值 命令` 这种 cmd.exe 不支持的写法
cross-linux: export CGO_ENABLED := 0
cross-linux: export GOOS        := linux
cross-linux: export GOARCH      := amd64
cross-linux:
	@$(MKDIR_DIST)
	cd "$(ROOT)" && go build -trimpath -ldflags="$(LDFLAGS)" -o "$(DIST)/$(SERVER_NAME)-linux-amd64" $(PKG_SERVER)
	cd "$(ROOT)" && go build -trimpath -ldflags="$(LDFLAGS)" -o "$(DIST)/$(CLIENT_NAME)-linux-amd64" $(PKG_CLIENT)

# 交叉编译：Linux arm64
cross-linux-arm64: export CGO_ENABLED := 0
cross-linux-arm64: export GOOS        := linux
cross-linux-arm64: export GOARCH      := arm64
cross-linux-arm64:
	@$(MKDIR_DIST)
	cd "$(ROOT)" && go build -trimpath -ldflags="$(LDFLAGS)" -o "$(DIST)/$(SERVER_NAME)-linux-arm64" $(PKG_SERVER)
	cd "$(ROOT)" && go build -trimpath -ldflags="$(LDFLAGS)" -o "$(DIST)/$(CLIENT_NAME)-linux-arm64" $(PKG_CLIENT)

# 整理 go.mod / go.sum（服务模式引入了 golang.org/x/sys）
tidy:
	cd "$(ROOT)" && go mod tidy

# 格式化 / 静态检查
fmt:
	cd "$(ROOT)" && go fmt ./...

vet:
	cd "$(ROOT)" && go vet ./...

clean:
	@$(CLEAN_DIST)

# ------------------------------------------------------------
# 测试
# ------------------------------------------------------------
test:
	cd "$(ROOT)" && go test ./...

test-v:
	cd "$(ROOT)" && go test -v ./...

race:
	cd "$(ROOT)" && go test -race ./...

cover:
	@$(MKDIR_DIST)
	cd "$(ROOT)" && go test -coverprofile="$(DIST)/coverage.out" ./...
	cd "$(ROOT)" && go tool cover -func="$(DIST)/coverage.out"

# ------------------------------------------------------------
# 本地前台运行（调试用）
# ------------------------------------------------------------
run-server:
	cd "$(ROOT)" && go run $(PKG_SERVER) -c $(CONFIG)

run-client:
	cd "$(ROOT)" && go run $(PKG_CLIENT) -c $(CLIENT_CONFIG)

# ------------------------------------------------------------
# 系统服务（服务端角色）
#   角色由二进制固定，无需 --role；Linux 用 systemd，Windows 用 SCM
# ------------------------------------------------------------
service-install: server
	cd "$(ROOT)" && $(call NATIVE,$(SERVER_BIN)) service install --start $(SERVICE_CONFIG_ARG)

service-uninstall:
	cd "$(ROOT)" && $(call NATIVE,$(SERVER_BIN)) service uninstall $(SERVICE_CONFIG_ARG)

service-start:
	cd "$(ROOT)" && $(call NATIVE,$(SERVER_BIN)) service start $(SERVICE_CONFIG_ARG)

service-stop:
	cd "$(ROOT)" && $(call NATIVE,$(SERVER_BIN)) service stop $(SERVICE_CONFIG_ARG)

service-restart:
	cd "$(ROOT)" && $(call NATIVE,$(SERVER_BIN)) service restart $(SERVICE_CONFIG_ARG)

service-status:
	cd "$(ROOT)" && $(call NATIVE,$(SERVER_BIN)) service status $(SERVICE_CONFIG_ARG)

# ------------------------------------------------------------
# 部署到远程 Linux（依赖 paramiko，配置见 scripts/.env）
# ------------------------------------------------------------
deploy:
	cd "$(ROOT)" && $(PYTHON) scripts/deploy_server.py

deploy-dry:
	cd "$(ROOT)" && $(DEPLOY_DRY)
