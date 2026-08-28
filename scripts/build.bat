@echo off
setlocal
REM 构建 nptunnel 服务端与客户端两个独立二进制（Windows），输出到 dist/
set SCRIPT_DIR=%~dp0
set ROOT=%SCRIPT_DIR%..
pushd "%ROOT%"
set DIST_DIR=%CD%\dist
if not exist "%DIST_DIR%" mkdir "%DIST_DIR%"

echo 构建 nptunnel-server...
go build -trimpath -ldflags="-s -w" -o "%DIST_DIR%\nptunnel-server.exe" ./cmd/nptunnel-server
if errorlevel 1 (
    echo 构建服务端失败
    popd
    exit /b 1
)
echo 构建 nptunnel-client...
go build -trimpath -ldflags="-s -w" -o "%DIST_DIR%\nptunnel-client.exe" ./cmd/nptunnel-client
if errorlevel 1 (
    echo 构建客户端失败
    popd
    exit /b 1
)
popd
echo 构建完成: %DIST_DIR%\nptunnel-server.exe / nptunnel-client.exe
