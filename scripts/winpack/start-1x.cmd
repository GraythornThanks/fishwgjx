@echo off
setlocal DisableDelayedExpansion
title WGJX - 1x
"%~dp0wgjx.exe" -require-code -speed 1 -db "%~dp0data\long-term.db"
if errorlevel 1 (
  pause
  exit /b 1
)
