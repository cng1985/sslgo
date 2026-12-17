@echo off
setlocal EnableExtensions DisableDelayedExpansion
where pwsh.exe >nul 2>&1
if errorlevel 1 goto legacy
pwsh.exe -NoLogo -NoProfile -NonInteractive -File "%~dp0build-platforms.ps1" %*
exit /b %errorlevel%
:legacy
powershell.exe -NoLogo -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "%~dp0build-platforms.ps1" %*
exit /b %errorlevel%
