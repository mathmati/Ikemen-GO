@echo off
setlocal
title Ikemen GO Quick Match
cd /d "%~dp0game" || goto failed
"..\bin\invite.exe" -interactive -addons "..\Add-ons"
if errorlevel 1 goto failed
exit /b 0
:failed
echo Check that you extracted the entire Quick Match ZIP to one folder.
pause
exit /b 1
