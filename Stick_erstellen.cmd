@echo off
chcp 65001 >nul
cd /d "%~dp0"
title LANPARTY-Stick
set /p LW=Laufwerksbuchstabe des Sticks, zum Beispiel E: 
set LW=%LW:~0,1%
.\lanparty.exe stick %LW%:/
pause
