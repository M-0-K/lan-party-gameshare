@echo off
setlocal
chcp 65001 >nul
title Eigene Keys anzeigen
echo Zeigt nur Keys, die auf diesem PC eingetragen sind.
echo Es wird nichts gespeichert und nichts gesendet.
echo.
call :zeige "Call of Duty 2" "SOFTWARE\Activision\Call of Duty 2" codkey
call :zeige "Call of Duty 4" "SOFTWARE\Activision\Call of Duty 4" codkey
call :zeige "World at War" "SOFTWARE\Activision\Call of Duty WAW" codkey
call :zeige "Battlefield 1942" "SOFTWARE\Electronic Arts\EA GAMES\Battlefield 1942\ergc" ""
echo.
pause
exit /b

:zeige
set "KEY="
set "REST=%~2"
set "REST=%REST:~9%"
if "%~3"=="" (set "WERT=/ve") else (set "WERT=/v %~3")
for /f "tokens=2,*" %%a in ('reg query "HKLM\%~2" %WERT% /reg:32 2^>nul ^| find "REG_SZ"') do set "KEY=%%b"
if not defined KEY for /f "tokens=2,*" %%a in ('reg query "HKCU\Software\Classes\VirtualStore\MACHINE\SOFTWARE\WOW6432Node\%REST%" %WERT% 2^>nul ^| find "REG_SZ"') do set "KEY=%%b"
if defined KEY (echo %~1: %KEY%) else (echo %~1: nicht gefunden)
exit /b
