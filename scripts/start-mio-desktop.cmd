@echo off
rem RoamBlocks / Mio: Windows one-click launcher for local Mio service and desktop workbench.
setlocal
set "SCRIPT_DIR=%~dp0"
if exist "%SCRIPT_DIR%mio-desktop-launcher.mjs" (
  set "LAUNCHER=%SCRIPT_DIR%mio-desktop-launcher.mjs"
  set "ROOT=%SCRIPT_DIR%.."
) else (
  set "LAUNCHER=%SCRIPT_DIR%scripts\mio-desktop-launcher.mjs"
  set "ROOT=%SCRIPT_DIR%"
)

if exist "%ROOT%\node\node.exe" (
  set "NODE_EXE=%ROOT%\node\node.exe"
) else if exist "%ROOT%\.local\node26\node.exe" (
  set "NODE_EXE=%ROOT%\.local\node26\node.exe"
) else if exist "%SCRIPT_DIR%node\node.exe" (
  set "NODE_EXE=%SCRIPT_DIR%node\node.exe"
) else (
  set "NODE_EXE=node.exe"
)

"%NODE_EXE%" "%LAUNCHER%" %*
set "EXIT_CODE=%ERRORLEVEL%"
endlocal & exit /b %EXIT_CODE%
