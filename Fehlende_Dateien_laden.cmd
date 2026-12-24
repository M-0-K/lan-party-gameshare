@echo off
chcp 65001 >nul
cd /d "%~dp0"
title Fehlende Dateien laden
.\lanparty.exe laden
pause
