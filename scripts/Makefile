# nptunnel 构建脚本（Linux/macOS，或 Windows 使用 build.bat / mingw32-make）
# 本 Makefile 位于 scripts/ 下，编译产物统一输出到仓库根目录的 dist/
ROOT := $(abspath $(dir $(lastword $(MAKEFILE_LIST)))..)
DIST := $(ROOT)/dist

BINARY := nptunnel
LDFLAGS := -s -w

.PHONY: all build server client clean tidy cross

all: build

# 拆分后：服务端与客户端是两个独立二进制，各自使用自己的配置（server.toml / client.toml）
build: server client

server:
	mkdir -p $(DIST)
	cd $(ROOT) && go build -trimpath -ldflags="$(LDFLAGS)" -o $(DIST)/$(BINARY)-server ./cmd/nptunnel-server

client:
	mkdir -p $(DIST)
	cd $(ROOT) && go build -trimpath -ldflags="$(LDFLAGS)" -o $(DIST)/$(BINARY)-client ./cmd/nptunnel-client

# 整理 go.mod / go.sum（服务模式引入了 golang.org/x/sys）
tidy:
	cd $(ROOT) && go mod tidy

# 交叉编译示例：编译 Linux amd64 服务端与客户端
cross-linux:
	mkdir -p $(DIST)
	cd $(ROOT) && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o $(DIST)/$(BINARY)-server-linux-amd64 ./cmd/nptunnel-server
	cd $(ROOT) && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o $(DIST)/$(BINARY)-client-linux-amd64 ./cmd/nptunnel-client

clean:
	rm -rf $(DIST)
