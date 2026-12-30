#!/bin/bash
# Created by DINKIssTyle on 2025. Copyright (C) 2025 DINKI'ssTyle. All rights reserved.
# Build script for macOS (Universal Binary)

set -e

echo "=== Building Sheepshaver & Basilisk II Preferences Editor for macOS ==="

# Always work in the project folder
cd "$(dirname "${BASH_SOURCE[0]}")"

# Check for required tools
if ! command -v uv &> /dev/null && ! command -v python3 &> /dev/null; then
    echo "Error: neither uv nor python3 is installed"
    exit 1
fi

# Remove virtual environment if it is broken (e.g. its Python was removed)
if [ -d "venv" ] && ! venv/bin/python -m pip --version &> /dev/null; then
    echo "Virtual environment is broken, recreating..."
    rm -rf venv
fi

# Create virtual environment if not exists (prefer uv, fall back to python3)
# Note: "venv" is for builds only; ".venv" is left alone for development
if [ ! -d "venv" ]; then
    echo "Creating virtual environment..."
    if command -v uv &> /dev/null; then
        uv venv --seed --python 3.13 venv
    else
        python3 -m venv venv
    fi
fi

# Install dependencies
echo "Installing dependencies..."
venv/bin/python -m pip install --upgrade pip
venv/bin/python -m pip install --upgrade -r requirements.txt

# Convert icon to icns if needed (requires iconutil)
if [ -f "res/Appicon.png" ] && [ ! -f "res/Appicon.icns" ]; then
    echo "Converting icon to icns format..."
    mkdir -p res/Appicon.iconset
    sips -z 16 16 res/Appicon.png --out res/Appicon.iconset/icon_16x16.png
    sips -z 32 32 res/Appicon.png --out res/Appicon.iconset/icon_16x16@2x.png
    sips -z 32 32 res/Appicon.png --out res/Appicon.iconset/icon_32x32.png
    sips -z 64 64 res/Appicon.png --out res/Appicon.iconset/icon_32x32@2x.png
    sips -z 128 128 res/Appicon.png --out res/Appicon.iconset/icon_128x128.png
    sips -z 256 256 res/Appicon.png --out res/Appicon.iconset/icon_128x128@2x.png
    sips -z 256 256 res/Appicon.png --out res/Appicon.iconset/icon_256x256.png
    sips -z 512 512 res/Appicon.png --out res/Appicon.iconset/icon_256x256@2x.png
    sips -z 512 512 res/Appicon.png --out res/Appicon.iconset/icon_512x512.png
    sips -z 1024 1024 res/Appicon.png --out res/Appicon.iconset/icon_512x512@2x.png
    iconutil -c icns res/Appicon.iconset -o res/Appicon.icns
    rm -rf res/Appicon.iconset
fi

# Build icon option
ICON_OPT=""
if [ -f "res/Appicon.icns" ]; then
    ICON_OPT="--icon res/Appicon.icns"
fi

# Check if we can build universal binary
ARCH=$(uname -m)
echo "Current architecture: $ARCH"

# Build for current architecture (PyInstaller doesn't support cross-compilation)
# For true Universal Binary, you need to:
# 1. Build on Intel Mac (x86_64)
# 2. Build on Apple Silicon Mac (arm64)
# 3. Use 'lipo' to combine them

echo "Building application bundle..."
venv/bin/python -m PyInstaller --noconfirm --windowed \
    --name "EmulatorPrefs" \
    $ICON_OPT \
    --add-data "res:res" \
    --osx-bundle-identifier "com.dinkisstyle.emulatorprefs" \
    main.py

# Clean up standalone executable, keep only .app bundle
if [ -f "dist/EmulatorPrefs" ]; then
    rm -f "dist/EmulatorPrefs"
fi

echo ""
echo "=== Build Complete ==="
echo "Application: dist/EmulatorPrefs.app"
echo "Architecture: $ARCH"
echo ""
echo "Note: For Universal Binary, build on both Intel and Apple Silicon Macs,"
echo "      then combine using: lipo -create -output EmulatorPrefs EmulatorPrefs_x86 EmulatorPrefs_arm64"
echo ""
