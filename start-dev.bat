@echo off
rem Start the tool management system in Wails dev mode.
rem Double-click this file or run it from any folder.
setlocal

rem Development data is kept in devdata\ so that real data is never touched.
rem Set CCTOOLS_DATA_DIR beforehand to use another folder.
if not defined CCTOOLS_DATA_DIR set "CCTOOLS_DATA_DIR=%~dp0devdata"
rem Open the public web page (http://127.0.0.1:8787/) in the browser at start.
if not defined CCTOOLS_OPEN_WEB set "CCTOOLS_OPEN_WEB=1"
rem Borrowers are read from ccgateman's database, which is never written.
rem In development the one in the folder next to this one is used.
rem The settings screen can choose another file.
set "CCGATE_DB=%~dp0..\ccgate\osuccgate\build\bin\osuccgate.db"
if not defined CCTOOLS_USER_DB if not defined OSUCCGATE_DB_PATH if exist "%CCGATE_DB%" set "CCTOOLS_USER_DB=%CCGATE_DB%"

rem Wails 2.17 answers 403 to the host name its own window uses in dev mode,
rem which leaves the window blank. Allow that one name (it is always this PC).
set "WAILS_DEV_ALLOWED_HOSTS=wails.localhost,%WAILS_DEV_ALLOWED_HOSTS%"

cd /d "%~dp0"

where go >nul 2>&1
if errorlevel 1 echo [ERROR] go command not found. Install Go from https://go.dev/dl/ & pause & exit /b 1
where npm >nul 2>&1
if errorlevel 1 echo [ERROR] npm command not found. Install Node.js from https://nodejs.org/ & pause & exit /b 1
where wails >nul 2>&1
if errorlevel 1 echo [ERROR] wails command not found. Install: go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.0 & pause & exit /b 1

echo CCTOOLS_DATA_DIR=%CCTOOLS_DATA_DIR%
echo CCTOOLS_USER_DB=%CCTOOLS_USER_DB%
echo Starting: wails dev
call wails dev
set "WAILS_EXIT=%ERRORLEVEL%"

if not "%WAILS_EXIT%"=="0" echo [ERROR] wails dev exited with code %WAILS_EXIT% & pause
endlocal & exit /b %WAILS_EXIT%
