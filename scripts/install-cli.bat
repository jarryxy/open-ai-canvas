@echo off
setlocal
if "%~1"=="" (
  echo Usage: install-yingce.bat https://your-site
  exit /b 1
)
set "YINGCE_INSTALL_SERVER=%~1"
powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "$s=$env:YINGCE_INSTALL_SERVER; & ([scriptblock]::Create((Invoke-WebRequest -UseBasicParsing ($s.TrimEnd('/') + '/cli/install.ps1')).Content)) -Server $s"
exit /b %ERRORLEVEL%
