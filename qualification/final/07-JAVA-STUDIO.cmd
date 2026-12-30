@echo off
setlocal DisableDelayedExpansion
pushd "%~dp0" || exit /b 1
set "DEVDOCTOR_JAVA21="
if not defined JAVA_HOME goto missing
if not exist "%JAVA_HOME%\bin\java.exe" goto missing
if not exist "%JAVA_HOME%\bin\javac.exe" goto missing
set "DEVDOCTOR_JAVA21=%JAVA_HOME%\bin\java.exe"
set "DEVDOCTOR_REMEMBER_LANGUAGE=1"
set "DEVDOCTOR_TYPESCRIPT_MODULE=%~dp0providers\typescript.js"
"%~dp0devdoctor.exe" studio-desktop
if errorlevel 1 goto failed
popd
exit /b 0
:missing
echo Definissez JAVA_HOME vers votre JDK 21 de confiance, puis relancez.
echo Set JAVA_HOME to a trusted JDK 21 and restart.
:failed
pause
popd
exit /b 1
