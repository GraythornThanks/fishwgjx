@echo off
setlocal DisableDelayedExpansion
title Office Market
"%~dp0wgjx.exe" -admin 127.0.0.1:17841 -db "%~dp0data\market.db"
if errorlevel 1 (
  pause
  exit /b 1
)
