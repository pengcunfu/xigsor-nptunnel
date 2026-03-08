@echo off
set SERVICE_NAME=FrpcClient
set FRP_DIR=%~dp0
set NSSM=%FRP_DIR%nssm.exe

if "%1"=="install" goto install
if "%1"=="uninstall" goto uninstall
if "%1"=="start" goto start
if "%1"=="stop" goto stop
if "%1"=="restart" goto restart
if "%1"=="status" goto status
goto help

:install
if not exist "%FRP_DIR%logs" mkdir "%FRP_DIR%logs"
"%NSSM%" stop "%SERVICE_NAME%" >nul 2>&1
"%NSSM%" remove "%SERVICE_NAME%" confirm >nul 2>&1
"%NSSM%" install "%SERVICE_NAME%" "%FRP_DIR%frpc.exe" -c "%FRP_DIR%frpc.toml"
"%NSSM%" set "%SERVICE_NAME%" Start SERVICE_AUTO_START
"%NSSM%" set "%SERVICE_NAME%" AppStdout "%FRP_DIR%logs\frpc.log"
"%NSSM%" set "%SERVICE_NAME%" AppStderr "%FRP_DIR%logs\frpc_error.log"
"%NSSM%" set "%SERVICE_NAME%" AppRotateFiles 1
"%NSSM%" set "%SERVICE_NAME%" AppExit Default Restart
"%NSSM%" start "%SERVICE_NAME%"
goto status

:uninstall
"%NSSM%" stop "%SERVICE_NAME%"
"%NSSM%" remove "%SERVICE_NAME%" confirm
goto :eof

:start
"%NSSM%" start "%SERVICE_NAME%"
goto :eof

:stop
"%NSSM%" stop "%SERVICE_NAME%"
goto :eof

:restart
"%NSSM%" restart "%SERVICE_NAME%"
goto :eof

:status
sc query "%SERVICE_NAME%"
goto :eof

:help
echo Usage: %~nx0 {install^|uninstall^|start^|stop^|restart^|status}
