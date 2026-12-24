@echo off
chcp 65001 >nul
cd /d "%~dp0"
title LANPARTY aktualisieren
.\lanparty.exe bauen
pause
