@echo off
setlocal
cd /d "%~dp0"
where go >nul 2>nul || (echo Go is required. Install it from https://go.dev/dl/ & exit /b 1)
go test ./...
if errorlevel 1 exit /b 1
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0
if not exist dist mkdir dist
go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist\VirtualBlend.exe .
if errorlevel 1 exit /b 1
echo Built dist\VirtualBlend.exe
endlocal
