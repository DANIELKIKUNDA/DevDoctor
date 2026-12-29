@echo off
setlocal DisableDelayedExpansion
pushd "%~dp0" || exit /b 1
choice /c 12 /n /m "1. Francais  2. English ? "
if errorlevel 3 exit /b 1
if errorlevel 2 (set "DD_LANGUAGE=en") else (set "DD_LANGUAGE=fr")
set "DD_DEMO=qualification\ecole.py"
if not exist "%DD_DEMO%" set "DD_DEMO=scripts\qualification\ecole.py"
where.exe py.exe >nul 2>nul || goto python
py.exe -3 -I "%DD_DEMO%" %DD_LANGUAGE%
goto done
:python
python.exe -I "%DD_DEMO%" %DD_LANGUAGE%
:done
set "RC=%ERRORLEVEL%"
if not "%RC%"=="0" echo Echec - Python 3.10+ requis / Check failed - Python 3.10+ required
popd
pause
exit /b %RC%
