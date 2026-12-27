@echo off
setlocal DisableDelayedExpansion
"%~dp0devdoctor.exe" studio-desktop
if errorlevel 1 (
    echo.
    echo DevDoctor Studio n'a pas pu demarrer.
    pause
)
