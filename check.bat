@echo off
setlocal
cd /d "%~dp0"
pricewatch.exe check
echo.
pause
