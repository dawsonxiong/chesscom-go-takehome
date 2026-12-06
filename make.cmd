@echo off
rem Windows entry point, mirroring the Makefile. From this folder, in cmd or
rem PowerShell:  .\make up      (see ARCHITECTURE.md > Windows tooling)
rem Bypass applies to this one script only; it does not change any setting.
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\make.ps1" %*
exit /b %ERRORLEVEL%
