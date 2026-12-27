@echo off
rem RoamBlocks: start the local Pi Roam (loopback 127.0.0.1:8788) or print its address.
setlocal
set "ROOT=%~dp0.."
set "PATH=%ROOT%\.local\node26;%PATH%"
set "PI_ROAM_JS=%ROOT%\.local\roam\node_modules\@earendil-works\pi-roam\dist\pi-roam.js"
if not exist "%PI_ROAM_JS%" (
  echo [error] isolated Pi Roam not found: %PI_ROAM_JS%
  echo See README.md section "Environment".
  exit /b 1
)
pushd "%ROOT%"
node "%PI_ROAM_JS%" --dir "%ROOT%\.local\pi-roam"
popd
endlocal
