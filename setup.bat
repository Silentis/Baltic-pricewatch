@echo off
setlocal
cd /d "%~dp0"
if not exist config\app.yaml (
  pricewatch.exe init
  if errorlevel 1 goto failed
) else (
  if not exist config\stores mkdir config\stores
  if not exist data mkdir data
  if not exist reports mkdir reports
)
echo.
echo Baltic PriceWatch workspace is ready.
echo Edit config\app.yaml and add real store manifests under config\stores\.
echo See START-HERE.txt for the first-run checklist.
pause
exit /b 0
:failed
echo Setup failed. Check that pricewatch.exe is in this folder.
pause
exit /b 1
