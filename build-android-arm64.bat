@echo off
setlocal

echo Building Wi-Fi chat for Android (arm64)...

set GOOS=android
set GOARCH=arm64
set CGO_ENABLED=0

go build -o chat .

if %ERRORLEVEL% NEQ 0 (
    echo Build failed.
    exit /b %ERRORLEVEL%
) else (
    echo Build succeeded: wifi-chat-android-arm64
    echo Note: you will need to package and sign this binary appropriately to run it on an Android device.
)

endlocal
