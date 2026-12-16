@echo off
setlocal
cd /d "%~dp0"

rem Builds and runs bin\operagram-ctl.exe (cmd\operagram-ctl) -- Go is the only
rem prerequisite. operagram-ctl stays in this window and runs the server and its
rem admin panel until it is stopped (Ctrl+C or closing the window); everything
rem else is set up in the admin panel, whose address it prints.
rem
rem   operagram-server.bat           run the server and the admin panel.
rem   operagram-server.bat stop      stop a running one (from another window).
rem   operagram-server.bat status    show what is running.
rem   operagram-server.bat restart   restart the server and the admin panel.
rem   operagram-server.bat update    git pull, rebuild, restart.
rem   operagram-server.bat logs      print the current run's startup log.

where go >nul 2>&1
if errorlevel 1 (
  echo [ERROR] Go is not installed ^(needed to build operagram-server / operagram-admin-panel^)
  echo         Install it from: https://go.dev/dl/ and re-run this script
  pause
  exit /b 1
)
for /f "delims=" %%v in ('go version') do echo [ok] Go found: %%v

echo [cfg] Building operagram-ctl...
go build -o bin\operagram-ctl.exe .\cmd\operagram-ctl
if errorlevel 1 (
  echo.
  echo [ERROR] failed to build operagram-ctl -- see the messages above
  pause
  exit /b 1
)

echo.
bin\operagram-ctl.exe %*
set "EXITCODE=%errorlevel%"
if not "%EXITCODE%"=="0" pause
exit /b %EXITCODE%
