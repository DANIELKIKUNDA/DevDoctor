@echo off
setlocal DisableDelayedExpansion
pushd "%~dp0" || exit /b 1
where.exe py.exe >nul 2>nul
if errorlevel 1 goto fallback
py.exe -3.13 -I phase05\multi_studio.py
goto finish
:fallback
python.exe -I phase05\multi_studio.py
:finish
if errorlevel 1 (
  echo Verifiez Python 3.13 x64 et pip. / Check Python 3.13 x64 and pip.
  pause
  popd
  exit /b 1
)
popd
exit /b 0
