@echo off
setlocal
REM Build nptunnel-server and nptunnel-client (Windows). Output goes to dist/.
set SCRIPT_DIR=%~dp0
set ROOT=%SCRIPT_DIR%..
pushd "%ROOT%"
set DIST_DIR=%CD%\dist
if not exist "%DIST_DIR%" mkdir "%DIST_DIR%"

echo Building nptunnel-server...
go build -trimpath -ldflags="-s -w" -o "%DIST_DIR%\nptunnel-server.exe" ./cmd/nptunnel-server
if errorlevel 1 (
    echo Failed to build nptunnel-server
    popd
    exit /b 1
)
echo Building nptunnel-client...
go build -trimpath -ldflags="-s -w" -o "%DIST_DIR%\nptunnel-client.exe" ./cmd/nptunnel-client
if errorlevel 1 (
    echo Failed to build nptunnel-client
    popd
    exit /b 1
)
popd
echo Build complete: %DIST_DIR%\nptunnel-server.exe / nptunnel-client.exe
