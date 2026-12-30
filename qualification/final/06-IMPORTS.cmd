@echo off
setlocal DisableDelayedExpansion
pushd "%~dp0" || exit /b 1
choice /c 12 /n /m "1. Francais  2. English ? "
if errorlevel 3 goto fail
if errorlevel 2 (set "LANGUAGE=en") else (set "LANGUAGE=fr")
where.exe py.exe >nul 2>nul
if errorlevel 1 (set "PY=python.exe") else (set "PY=py.exe -3.13")
%PY% -I -c "import sys,struct;assert sys.version_info[:2]==(3,13) and struct.calcsize('P')==8" || goto fail
%PY% -I phase05\offline.py %LANGUAGE% || goto fail
popd
exit /b 0
:fail
echo Echec / Failed. Python 3.13 x64 + pip + Tk.
pause
popd
exit /b 1
