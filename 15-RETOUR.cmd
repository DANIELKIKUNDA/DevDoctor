@echo off
setlocal DisableDelayedExpansion
cd /d "%SystemRoot%" || exit /b 1
where.exe py.exe >nul 2>nul
if errorlevel 1 (
 python.exe -I -B "%~dp0qualifier.py" rollback
) else (
 py.exe -3 -I -B "%~dp0qualifier.py" rollback
)
set "rc=%errorlevel%"
pause
exit /b %rc%
