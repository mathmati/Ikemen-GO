@echo off
setlocal
title Ikemen GO - Local tournament studio
cd /d "%~dp0game" || exit /b 1
"..\bin\invite.exe" -interactive -studio
exit /b %errorlevel%
