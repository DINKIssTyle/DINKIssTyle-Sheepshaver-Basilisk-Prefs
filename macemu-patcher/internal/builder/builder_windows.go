//go:build windows

package builder

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/DINKIssTyle/macemu-patcher/internal/model"
)

func buildOS(ctx context.Context, cfg model.BuildConfig, logFn LogFn) model.BuildResult {
	res := model.BuildResult{Success: true}
	msysRoot := cfg.MSYS2Path
	if msysRoot == "" {
		for _, c := range []string{`C:\msys64`, `D:\msys64`, `C:\tools\msys64`} {
			if _, err := os.Stat(filepath.Join(c, "usr", "bin", "bash.exe")); err == nil {
				msysRoot = c
				break
			}
		}
	}
	if msysRoot == "" {
		return model.BuildResult{Success: false, Error: "MSYS2 not found. Please install MSYS2 in Toolchain step first."}
	}

	envDir := "mingw64"
	if cfg.WinArch == "mingw32" {
		envDir = "mingw32"
	}
	bashExe := filepath.Join(msysRoot, "usr", "bin", "bash.exe")
	msysEnv := []string{"MSYSTEM=" + strings.ToUpper(envDir), "CHERE_INVOKING=1"}

	if cfg.BuildBasiliskII {
		art, err := buildWinTarget(ctx, cfg, bashExe, msysRoot, envDir, msysEnv, "BasiliskII", logFn)
		if err != nil {
			return model.BuildResult{Success: false, Error: "BasiliskII build failed: " + err.Error()}
		}
		res.Artifacts = append(res.Artifacts, art)
	}

	if cfg.BuildSheepShaver {
		ssRoot := toMSYSPath(filepath.Join(cfg.RepoPath, "SheepShaver"))
		logFn("info", "Running `make links` for SheepShaver in MSYS2...")
		if err := streamCommand(ctx, "", msysEnv, bashExe, []string{"-lc", fmt.Sprintf("cd %q && make links", ssRoot)}, logFn); err != nil {
			return model.BuildResult{Success: false, Error: "SheepShaver make links failed: " + err.Error()}
		}
		art, err := buildWinTarget(ctx, cfg, bashExe, msysRoot, envDir, msysEnv, "SheepShaver", logFn)
		if err != nil {
			return model.BuildResult{Success: false, Error: "SheepShaver build failed: " + err.Error()}
		}
		res.Artifacts = append(res.Artifacts, art)
	}

	// Copy common MinGW / SDL2 runtime DLLs into outputDir
	copyRuntimeDLLs(msysRoot, envDir, cfg.OutputDir, logFn)
	return res
}

func buildWinTarget(ctx context.Context, cfg model.BuildConfig, bashExe, msysRoot, envDir string, msysEnv []string, name string, logFn LogFn) (model.BuildArtifact, error) {
	winDir := filepath.Join(cfg.RepoPath, name, "src", "Windows")
	msysWinDir := toMSYSPath(winDir)

	jitFlag := "--enable-jit-compiler"
	if !cfg.EnableJIT {
		jitFlag = "--disable-jit-compiler"
	}
	cleanCmd := ""
	if cfg.CleanBuild {
		cleanCmd = "make distclean || true; "
	}

	script := fmt.Sprintf(
		"set -e; cd %q && %sNO_CONFIGURE=1 ../Unix/autogen.sh && ./configure --with-bincue --enable-sdl-video=yes --enable-sdl-audio=yes %s && make -j%d && strip %s.exe",
		msysWinDir, cleanCmd, jitFlag, cfg.Jobs, name,
	)

	logFn("info", fmt.Sprintf("[%s] Building Windows (%s) binary via MSYS2...", name, envDir))
	if err := streamCommand(ctx, "", msysEnv, bashExe, []string{"-lc", script}, logFn); err != nil {
		return model.BuildArtifact{}, err
	}

	exePath := filepath.Join(winDir, name+".exe")
	fi, err := os.Stat(exePath)
	if err != nil {
		return model.BuildArtifact{}, fmt.Errorf("expected binary not found: %s", exePath)
	}

	destPath := filepath.Join(cfg.OutputDir, name+".exe")
	if err := copyFile(exePath, destPath, 0o755); err != nil {
		return model.BuildArtifact{}, err
	}

	logFn("success", fmt.Sprintf("%s.exe built -> %s", name, destPath))
	return model.BuildArtifact{
		Emulator: name,
		Name:     name + ".exe",
		Path:     destPath,
		Size:     fi.Size(),
	}, nil
}

func copyRuntimeDLLs(msysRoot, envDir, outputDir string, logFn LogFn) {
	binDir := filepath.Join(msysRoot, envDir, "bin")
	dlls := []string{"SDL2.dll", "libstdc++-6.dll", "libwinpthread-1.dll", "libgcc_s_seh-1.dll", "libgcc_s_dw2-1.dll"}
	for _, dll := range dlls {
		src := filepath.Join(binDir, dll)
		if _, err := os.Stat(src); err == nil {
			if err := copyFile(src, filepath.Join(outputDir, dll), 0o644); err == nil {
				logFn("info", "Bundled runtime DLL: "+dll)
			}
		}
	}
}

func toMSYSPath(winPath string) string {
	p := filepath.ToSlash(winPath)
	if len(p) >= 2 && p[1] == ':' {
		drive := strings.ToLower(string(p[0]))
		return "/" + drive + p[2:]
	}
	return p
}
