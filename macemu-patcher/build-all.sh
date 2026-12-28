#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

APP_NAME="macemu-patcher"
OUT_ROOT="${SCRIPT_DIR}/bin/dist"
HOST_OS="$(uname -s)"

echo "========================================"
echo "  ${APP_NAME} Cross-Platform Build"
echo "  Host OS: ${HOST_OS}"
echo "========================================"

# 1. Build frontend production bundle
echo ""
echo "[1/5] Building Svelte + TypeScript frontend..."
(cd frontend && [ -d node_modules ] || npm install)
(cd frontend && npm run build)

rm -rf "$OUT_ROOT"
mkdir -p "$OUT_ROOT"

# 2. Windows amd64 (.exe)
echo ""
echo "[2/5] Building Windows (amd64)..."
mkdir -p "${OUT_ROOT}/windows-amd64"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -tags production -ldflags "-s -w -H windowsgui" \
  -o "${OUT_ROOT}/windows-amd64/${APP_NAME}.exe" .

# 3. Linux amd64 (purego, zero CGO cross-compiler needed)
echo ""
echo "[3/5] Building Linux (amd64, purego)..."
mkdir -p "${OUT_ROOT}/linux-amd64"
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 \
  go build -tags "production,purego" -ldflags "-s -w" \
  -o "${OUT_ROOT}/linux-amd64/${APP_NAME}" .

# 4. Linux arm64 (purego)
echo ""
echo "[4/5] Building Linux (arm64, purego)..."
mkdir -p "${OUT_ROOT}/linux-arm64"
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
  go build -tags "production,purego" -ldflags "-s -w" \
  -o "${OUT_ROOT}/linux-arm64/${APP_NAME}" .

# 5. macOS Universal .app bundle (requires macOS host for AppKit/WebKit CGO)
echo ""
if [[ "$HOST_OS" == "Darwin" ]]; then
  echo "[5/5] Building macOS Universal (arm64 + amd64) .app bundle..."
  MAC_OUT="${OUT_ROOT}/macos-universal"
  APP_BUNDLE="${MAC_OUT}/${APP_NAME}.app"
  mkdir -p "${APP_BUNDLE}/Contents/MacOS" "${APP_BUNDLE}/Contents/Resources"

  GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 \
    go build -tags production -ldflags "-s -w" \
    -o "${MAC_OUT}/${APP_NAME}-arm64" .

  GOOS=darwin GOARCH=amd64 CGO_ENABLED=1 \
    go build -tags production -ldflags "-s -w" \
    -o "${MAC_OUT}/${APP_NAME}-amd64" .

  lipo -create \
    "${MAC_OUT}/${APP_NAME}-arm64" \
    "${MAC_OUT}/${APP_NAME}-amd64" \
    -output "${APP_BUNDLE}/Contents/MacOS/${APP_NAME}"
  rm -f "${MAC_OUT}/${APP_NAME}-arm64" "${MAC_OUT}/${APP_NAME}-amd64"

  if [[ -f "build/darwin/Info.plist" ]]; then
    cp "build/darwin/Info.plist" "${APP_BUNDLE}/Contents/Info.plist"
  fi
  if [[ -f "build/darwin/icons.icns" ]]; then
    cp "build/darwin/icons.icns" "${APP_BUNDLE}/Contents/Resources/icons.icns"
  fi
  if [[ -f "build/darwin/Assets.car" ]]; then
    cp "build/darwin/Assets.car" "${APP_BUNDLE}/Contents/Resources/Assets.car"
  fi

  codesign --force --deep --sign - "${APP_BUNDLE}" >/dev/null 2>&1 || true
else
  echo "[5/5] Skipping macOS .app bundle (must be built on macOS host)."
fi

echo ""
echo "========================================"
echo "  Build Complete! Outputs in: ${OUT_ROOT}"
echo "========================================"
ls -lh "${OUT_ROOT}/windows-amd64/${APP_NAME}.exe"
ls -lh "${OUT_ROOT}/linux-amd64/${APP_NAME}"
ls -lh "${OUT_ROOT}/linux-arm64/${APP_NAME}"
if [[ "$HOST_OS" == "Darwin" ]]; then
  ls -lh "${OUT_ROOT}/macos-universal/${APP_NAME}.app/Contents/MacOS/${APP_NAME}"
  lipo -info "${OUT_ROOT}/macos-universal/${APP_NAME}.app/Contents/MacOS/${APP_NAME}"
fi
