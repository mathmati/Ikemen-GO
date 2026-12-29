@echo off
setlocal
cd /d "%~dp0"
powershell.exe -NoProfile -STA -File "%~dp0Choose-Zips.ps1"
if errorlevel 1 (
  echo You can also copy your trusted ZIPs to Add-ons manually.
  pause
)
