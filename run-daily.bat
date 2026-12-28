@echo off
setlocal
cd /d "%~dp0"
if not exist logs mkdir logs
pricewatch.exe check > logs\latest-run.log 2>&1
if errorlevel 1 goto failed
pricewatch.exe track >> logs\latest-run.log 2>&1
if errorlevel 1 goto failed
pricewatch.exe report >> logs\latest-run.log 2>&1
if errorlevel 1 goto failed
echo Daily tracking and report completed. See logs\latest-run.log.
exit /b 0
:failed
echo PriceWatch run stopped. Review logs\latest-run.log before retrying.
exit /b 1
