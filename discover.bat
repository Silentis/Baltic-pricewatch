@echo off
setlocal
cd /d "%~dp0"
if not exist reports mkdir reports
pricewatch.exe aggregators
if errorlevel 1 (
  echo Aggregator scan did not complete. Check config\stores\ and the product master.
  pause
  exit /b 1
)
pricewatch.exe discover
if errorlevel 1 (
  echo Discovery did not complete. Check the canary output and manifests.
  pause
  exit /b 1
)
pricewatch.exe report
echo.
echo Review reports\discovery-review.csv and reports\store-suggestions.csv.
pause
