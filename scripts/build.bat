@echo off
setlocal
REM Build nptunnels and nptunnelc (Windows). Output goes to dist/.
set SCRIPT_DIR=%~dp0
set ROOT=%SCRIPT_DIR%..
pushd "%ROOT%"
set DIST_DIR=%CD%\dist
if not exist "%DIST_DIR%" mkdir "%DIST_DIR%"

echo Building nptunnels...
go build -trimpath -ldflags="-s -w" -o "%DIST_DIR%\nptunnels.exe" ./cmd/nptunnels
if errorlevel 1 (
    echo Failed to build nptunnels
    popd
    exit /b 1
)
echo Building nptunnelc...
go build -trimpath -ldflags="-s -w" -o "%DIST_DIR%\nptunnelc.exe" ./cmd/nptunnelc
if errorlevel 1 (
    echo Failed to build nptunnelc
    popd
    exit /b 1
)
popd
echo Build complete: %DIST_DIR%\nptunnels.exe / nptunnelc.exe
