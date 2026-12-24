@echo off
chcp 65001 >nul
cd /d "%~dp0"
title LANPARTY-Server
.\lanparty.exe start
pause
