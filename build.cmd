@echo off
setlocal
cd /d "%~dp0"
where go >nul 2>nul || (echo Go is required. Install it from https://go.dev/dl/ & exit /b 1)
if not exist camera_payload\VirtualBlendCamera32.dll exit /b 1
if not exist camera_payload\VirtualBlendCamera64.dll exit /b 1
if not exist camera_payload\UPSTREAM-NOTICES.txt exit /b 1
go test ./...
if errorlevel 1 exit /b 1
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0
if not exist dist mkdir dist
go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist\VirtualBlend.exe .
if errorlevel 1 exit /b 1
copy /y camera_payload\UPSTREAM-NOTICES.txt dist\CAMERA-THIRD-PARTY-NOTICES.txt >nul
echo Built dist\VirtualBlend.exe with both camera filters embedded.
endlocal
