@echo off
cd /d "%~dp0"
if not defined GATEWAY_MODE set GATEWAY_MODE=fixture
if exist bin\gateway-windows-amd64.exe (
  echo Starting local gateway. API http://127.0.0.1:8080 - health http://127.0.0.1:8081/readyz
  bin\gateway-windows-amd64.exe
  if errorlevel 1 pause
  exit /b
)
where go >nul 2>nul
if not errorlevel 1 (
  go run -buildvcs=false ./cmd/gateway
  if errorlevel 1 pause
  exit /b
)
echo Native binary unavailable. Install Go 1.26.11 or run docker compose up --build.
pause
exit /b 1
