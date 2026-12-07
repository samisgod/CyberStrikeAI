@echo off
setlocal
cd /d "%~dp0"

rem Portable Windows launcher. Everything (config, data, log, python, node)
rem stays inside this directory; no WSL and no global Python venv is used.
rem Use `python` (bundled) instead of `python3`: on Windows the latter is
rem often the Microsoft Store app-execution alias.

set "CYBERSTRIKE_ROOT=%~dp0"
if exist "%~dp0python\python.exe" set "CYBERSTRIKE_PYTHON=%~dp0python\python.exe"
if exist "%~dp0node\node.exe" set "CYBERSTRIKE_NODE=%~dp0node\node.exe"
set "PATH=%~dp0python;%~dp0python\Scripts;%~dp0node;%PATH%"
set "PYTHONUTF8=1"
set "PYTHONIOENCODING=utf-8"

if not exist "config.yaml" if exist "config.example.yaml" (
  copy /Y "config.example.yaml" "config.yaml" >nul
)
if not exist "config.yaml" (
  echo [ERROR] config.yaml not found, and config.example.yaml is missing.
  echo [ERROR] Put config.yaml next to cyberstrike-ai.exe.
  exit /b 1
)

if not exist "cyberstrike-ai.exe" (
  echo cyberstrike-ai.exe not found; building first ...
  call "%~dp0build-windows.cmd"
  if errorlevel 1 exit /b 1
)

"%~dp0cyberstrike-ai.exe" %*
set "EXITCODE=%ERRORLEVEL%"
endlocal & exit /b %EXITCODE%
