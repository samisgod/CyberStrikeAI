@echo off
setlocal
cd /d "%~dp0"

rem Portable Windows build for CyberStrikeAI.
rem No C compiler is needed: SQLite is pure Go (modernc.org/sqlite).
rem Use `python` (bundled) instead of `python3`: on Windows the latter is
rem often the Microsoft Store app-execution alias.

set "CYBERSTRIKE_ROOT=%~dp0"
if exist "%~dp0python\python.exe" set "CYBERSTRIKE_PYTHON=%~dp0python\python.exe"
if exist "%~dp0node\node.exe" set "CYBERSTRIKE_NODE=%~dp0node\node.exe"
set "PATH=%~dp0python;%~dp0python\Scripts;%~dp0node;%PATH%"
set "PYTHONUTF8=1"
set "PYTHONIOENCODING=utf-8"

where go >nul 2>nul
if errorlevel 1 (
  echo [ERROR] Go not found. Install Go 1.26.11+ and add it to PATH.
  exit /b 1
)

set "CGO_ENABLED=0"
echo Building cyberstrike-ai.exe ...
go build -trimpath -ldflags "-s -w" -o cyberstrike-ai.exe ./cmd/server
if errorlevel 1 (
  echo [ERROR] go build failed.
  exit /b 1
)

where node >nul 2>nul
if errorlevel 1 (
  echo [WARN] Node.js not found. The server can start only if runtime\pi\.builds is already present.
  echo [WARN] Put a portable Node 22.19+ in node\ or install it and re-run this script.
) else (
  echo Preparing Pi runtime ...
  go run ./cmd/build-runtime -root runtime/pi
  if errorlevel 1 (
    echo [ERROR] Pi runtime build failed.
    exit /b 1
  )
)

echo.
echo Build complete: %~dp0cyberstrike-ai.exe
echo Run: run.cmd --http
endlocal
