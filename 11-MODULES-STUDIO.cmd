@echo off
setlocal DisableDelayedExpansion
pushd "%~dp0" || exit /b 1
where.exe node.exe >nul 2>nul
if errorlevel 1 (
    echo Node.js requis / Node.js required
    popd
    pause
    exit /b 1
)
set "DEVDOCTOR_COMPONENTS=1"
set "DEVDOCTOR_REMEMBER_LANGUAGE=1"
set "DEVDOCTOR_TYPESCRIPT_MODULE=%~dp0providers\typescript.js"
"%~dp0devdoctor.exe" studio-desktop
if errorlevel 1 (
    echo Demarrage impossible. / Studio could not start.
    popd
    pause
    exit /b 1
)
popd
