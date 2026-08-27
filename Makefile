# nptunnel 构建脚本（Linux/macOS，或 Windows 使用 mingw32-make）
BINARY := nptunnel
LDFLAGS := -s -w

.PHONY: all build server client clean tidy cross

all: build

build:
	go build -trimpath -ldflags="$(LDFLAGS)" -o $(BINARY) .

# 整理 go.mod / go.sum（服务模式引入了 golang.org/x/sys）
tidy:
	go mod tidy

server:
	go build -trimpath -ldflags="$(LDFLAGS)" -o $(BINARY)-server .

client:
	go build -trimpath -ldflags="$(LDFLAGS)" -o $(BINARY)-client .

# 交叉编译示例：编译 Linux amd64 服务端
cross-linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BINARY)-linux-amd64 .

clean:
	rm -f $(BINARY) $(BINARY)-server $(BINARY)-client $(BINARY)-linux-amd64
