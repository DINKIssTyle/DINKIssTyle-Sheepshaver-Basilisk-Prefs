# macemu Patcher & Builder

Cross-platform **Go + Wails3 (Svelte 5 + TypeScript)** desktop utility for actively analyzing, patching, and building **Basilisk II** and **SheepShaver** from upstream [`kanjitalk755/macemu`](https://github.com/kanjitalk755/macemu) on **Windows, macOS, and Linux**.

---

## Features

1. **Toolchain Inspection & Auto-Setup**
   - **macOS**: Checks `git`, `xcodebuild`, `make`, `SDL2.framework` (auto-downloads to `~/Library/Frameworks` without `sudo`), and Homebrew `gmp`/`mpfr`.
   - **Windows**: Detects/installs MSYS2 (`winget`), supports both **64-bit (`mingw64`)** and **32-bit (`mingw32`)** toolchains via `pacman`.
   - **Linux**: Detects `apt` / `dnf` / `pacman` and checks/installs `g++`, `autoconf`, `automake`, `pkg-config`, `SDL2`, `OpenGL`, and `GTK3`.
2. **Upstream Source Management**
   - Clone, fetch/pull, inspect status, and reset `kanjitalk755/macemu` to a clean upstream tree.
3. **Active Semantic Patch Engine**
   - Uses a C/C++ comment/string-aware scope scanner instead of brittle line-number `.patch` diffs.
   - Previews **Unified Diff** and match confidence (`EXACT` / `FUZZY` / `CREATE_NEW` / `ALREADY_APPLIED` / `CONFLICT`) before writing.
   - Automatic `.macemu-patcher-backup` snapshots with one-click rollback.
   - **GLSL Shader Patch (Linux · macOS · Windows)**:
     - Injects `video_shader.h` / `video_shader.cpp` (with built-in `SDL_GL_GetProcAddress` OpenGL 2.0/FBO loader for Windows & macOS).
     - Forces OpenGL SDL2 renderer when a shader is configured, adds `shader`, `shader_params`, `key_shader_toggle` (default `F6`), and expands `prefs.cpp` line buffer (`256 → 4096`).
     - Automatically patches `Unix/configure.ac` (Linux), `Windows/Makefile.in` (Windows), and `BasiliskII.xcodeproj` / `SheepShaver_Xcode8.xcodeproj` (macOS).
   - **SDL Multi-Encoding Clipboard Patch**:
     - Basilisk II bidirectional (`name_encoding`: Korean EUC-KR, Japanese, Chinese, etc.) for Linux (default) & Windows (optional; uses native Win32 codepage APIs).
     - SheepShaver Mac → Host unidirectional clipboard for Linux.
     - macOS preserves its native Cocoa multi-language clipboard.
4. **Automated Build & Packaging**
   - Real-time build log streaming, cancellation, and automatic bundling of sample `.glsl` shaders (and MinGW/SDL2 runtime DLLs on Windows).

---

## Quick Start

### Prerequisites
- Go 1.25+ (1.26+ recommended)
- Node.js 20+ & npm
- Wails v3 CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@latest`)

### Build & Run

```bash
cd macemu-patcher

# 1. Build frontend
cd frontend && npm install && npm run build && cd ..

# 2. Build native binary
go build -o bin/macemu-patcher .

# 3. Run
./bin/macemu-patcher
```

Or build all platforms (Windows amd64, Linux amd64/arm64, macOS Universal `.app`) at once:
```bash
./build-all.sh
# Outputs in bin/dist/
```

Or run in development mode with live reload:
```bash
wails3 dev
```

### Run Tests

```bash
go test -v ./...
```

---

## License

Copyright (C) 2026 DINKIssTyle. All rights reserved.
