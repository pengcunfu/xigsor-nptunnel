@echo off
setlocal
REM 构建 nptunnel 单文件二进制（Windows）
echo 构建 nptunnel...
go build -trimpath -ldflags="-s -w" -o nptunnel.exe .
if %errorlevel% neq 0 (
    echo 构建失败
    exit /b %errorlevel%
)
echo 构建完成: nptunnel.exe
