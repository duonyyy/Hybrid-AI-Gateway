@echo off
cd /d "%~dp0"
if not defined GATEWAY_MODE set GATEWAY_MODE=fixture
where go >nul 2>nul
if not errorlevel 1 (
  go run -buildvcs=false ./cmd/gateway
  if errorlevel 1 pause
  exit /b
)
echo Install Go 1.26.11 or run docker compose up --build.
pause
exit /b 1
