@echo off
setlocal

echo Building Wi-Fi chat for Windows (amd64)...

set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0

go build -o wifi-chat.exe .

if %ERRORLEVEL% NEQ 0 (
    echo Build failed.
    exit /b %ERRORLEVEL%
) else (
    echo Build succeeded: wifi-chat.exe
)

endlocal
