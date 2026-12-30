#!/bin/bash
# Created by DINKIssTyle on 2025. Copyright (C) 2025 DINKI'ssTyle. All rights reserved.
# Build script for Ubuntu/Linux

set -e

echo "=== Building Sheepshaver & Basilisk II Preferences Editor for Linux ==="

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

# Build with PyInstaller (no console, with icon)
echo "Building executable..."
venv/bin/python -m PyInstaller --noconfirm --onefile --windowed \
    --name "EmulatorPrefs" \
    --add-data "res:res" \
    main.py

echo ""
echo "=== Build Complete ==="
echo "Executable: dist/EmulatorPrefs"
echo ""
