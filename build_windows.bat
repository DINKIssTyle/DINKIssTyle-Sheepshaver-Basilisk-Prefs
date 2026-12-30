@echo off
REM Created by DINKIssTyle on 2025. Copyright (C) 2025 DINKI'ssTyle. All rights reserved.
REM Build script for Windows

setlocal
echo === Building Sheepshaver ^& Basilisk II Preferences Editor for Windows ===

REM Always work in the project folder
cd /d "%~dp0"

set "VENV_PY=venv\Scripts\python.exe"

REM Check for required tools (prefer uv, fall back to python)
set "HAS_UV="
uv --version >nul 2>nul
if not errorlevel 1 set "HAS_UV=1"
if defined HAS_UV goto tools_ok
python --version >nul 2>nul
if not errorlevel 1 goto tools_ok
echo Error: neither uv nor Python is installed or in PATH
goto fail
:tools_ok

REM Remove virtual environment if it is broken (e.g. its Python was removed)
if not exist "venv" goto create_venv
"%VENV_PY%" -m pip --version >nul 2>nul
if not errorlevel 1 goto venv_ok
echo Virtual environment is broken, recreating...
rmdir /s /q venv
if exist "venv" (
    echo Error: could not remove the venv folder. Close programs using it and try again.
    goto fail
)

REM Note: "venv" is for builds only; ".venv" is left alone for development
:create_venv
echo Creating virtual environment...
if defined HAS_UV (
    uv venv --seed --python 3.13 venv
) else (
    python -m venv venv
)
if errorlevel 1 goto fail
:venv_ok

REM Install dependencies
echo Installing dependencies...
"%VENV_PY%" -m pip install --upgrade pip
if errorlevel 1 goto fail
"%VENV_PY%" -m pip install --upgrade -r requirements.txt pillow
if errorlevel 1 goto fail

REM Convert PNG to ICO if needed
if not exist "res\Appicon.png" goto icon_ok
if exist "res\Appicon.ico" goto icon_ok
echo Converting icon to ICO format...
"%VENV_PY%" -c "from PIL import Image; img = Image.open('res/Appicon.png'); img.save('res/Appicon.ico', format='ICO', sizes=[(16,16), (32,32), (48,48), (64,64), (128,128), (256,256)])"
if errorlevel 1 goto fail
:icon_ok

REM Build with PyInstaller (no console, with icon)
echo Building executable...
set "ICON_OPT="
if exist "res\Appicon.ico" set "ICON_OPT=--icon res\Appicon.ico"
"%VENV_PY%" -m PyInstaller --noconfirm --onefile --windowed ^
    --name "EmulatorPrefs" ^
    %ICON_OPT% ^
    --add-data "res;res" ^
    main.py
if errorlevel 1 goto fail

echo.
echo === Build Complete ===
echo Executable: dist\EmulatorPrefs.exe
echo.
pause
exit /b 0

:fail
echo.
echo === Build Failed ===
echo.
pause
exit /b 1
