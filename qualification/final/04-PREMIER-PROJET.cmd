@echo off
setlocal DisableDelayedExpansion
pushd "%~dp0" || exit /b 1
set "DEVDOCTOR_TYPESCRIPT_MODULE=%~dp0providers\typescript.js"
"%~dp0devdoctor.exe" --lang fr blueprint
if errorlevel 1 pause
popd
