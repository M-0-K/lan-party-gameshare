@echo off
chcp 65001 >nul
net session >nul 2>&1
if errorlevel 1 (
  powershell -NoProfile -Command "Start-Process -FilePath '%~f0' -Verb RunAs"
  exit /b
)
dism /online /enable-feature /featurename:DirectPlay /all /limitaccess /norestart
if errorlevel 1 (
  if not errorlevel 3010 echo Das hat nicht geklappt. Meldung oben lesen.
  if errorlevel 3010 echo Fertig. Bitte Windows neu starten.
) else (
  echo Fertig.
)
pause
