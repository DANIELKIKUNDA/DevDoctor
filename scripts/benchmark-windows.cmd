@echo off
setlocal DisableDelayedExpansion
python -I -S "%~dp0benchmark-approved.py" --interactive
if errorlevel 1 (
    echo La mesure n'a pas pu se terminer. Verifiez que Python 3 est disponible.
    pause
)
