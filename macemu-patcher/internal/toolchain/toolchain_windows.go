//go:build windows

package toolchain

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/DINKIssTyle/macemu-patcher/internal/model"
)

func detectMSYS2(override string) string {
	candidates := []string{override, `C:\msys64`, `D:\msys64`, `C:\tools\msys64`}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(c, "usr", "bin", "bash.exe")); err == nil {
			return c
		}
	}
	return ""
}

func normalizeWinArch(winArch string) (envDir, pkgPrefix string) {
	if winArch == "mingw32" {
		return "mingw32", "mingw-w64-i686"
	}
	return "mingw64", "mingw-w64-x86_64"
}

func checkOS(winArch, msys2Override string) model.ToolchainStatus {
	info := BasePlatformInfo()
	envDir, pkgPrefix := normalizeWinArch(winArch)
	msysRoot := detectMSYS2(msys2Override)
	info.MSYS2Path = msysRoot

	pacmanCmd := fmt.Sprintf("pacman -S --needed --noconfirm base-devel git autoconf automake %s-toolchain %s-SDL2 %s-glib2", pkgPrefix, pkgPrefix, pkgPrefix)

	var checks []model.ToolCheck

	// 1. Git (host or MSYS2)
	gitCheck := checkBinary("git", "Git", true, "git", []string{"--version"}, "winget install Git.Git (or MSYS2 git)")
	if !gitCheck.Installed && msysRoot != "" {
		if _, err := os.Stat(filepath.Join(msysRoot, "usr", "bin", "git.exe")); err == nil {
			gitCheck.Installed = true
			gitCheck.Path = filepath.Join(msysRoot, "usr", "bin", "git.exe")
			gitCheck.Version = "MSYS2 git"
		}
	}
	gitCheck.CanAutoFix = true
	checks = append(checks, gitCheck)

	// 2. MSYS2 root
	msysCheck := model.ToolCheck{
		ID:         "msys2",
		Name:       "MSYS2 (" + envDir + ")",
		Required:   true,
		Installed:  msysRoot != "",
		Path:       msysRoot,
		Hint:       "winget install -e --id MSYS2.MSYS2",
		CanAutoFix: true,
	}
	if msysRoot != "" {
		msysCheck.Version = "Detected"
	}
	checks = append(checks, msysCheck)

	// 3. MinGW G++ & SDL2 & Autoconf inside MSYS2
	checks = append(checks,
		checkMSYS2File("mingw_gpp", fmt.Sprintf("MinGW G++ (%s)", envDir), msysRoot, filepath.Join(envDir, "bin", "g++.exe"), pacmanCmd),
		checkMSYS2File("autoconf", "MSYS2 Autoconf/Automake", msysRoot, filepath.Join("usr", "bin", "autoconf"), pacmanCmd),
		checkMSYS2File("sdl2", fmt.Sprintf("MinGW SDL2 (%s)", envDir), msysRoot, filepath.Join(envDir, "include", "SDL2", "SDL.h"), pacmanCmd),
	)

	allReady := true
	for _, c := range checks {
		if c.Required && !c.Installed {
			allReady = false
			break
		}
	}

	return model.ToolchainStatus{
		Platform:       info,
		Checks:         checks,
		AllReady:       allReady,
		InstallCommand: pacmanCmd,
		WinArch:        envDir,
	}
}

func checkMSYS2File(id, name, msysRoot, rel, hint string) model.ToolCheck {
	c := model.ToolCheck{ID: id, Name: name, Required: true, Hint: hint, CanAutoFix: true}
	if msysRoot == "" {
		return c
	}
	full := filepath.Join(msysRoot, rel)
	if _, err := os.Stat(full); err == nil {
		c.Installed = true
		c.Path = full
		c.Version = "Installed"
	}
	return c
}

func autoInstallOS(ctx context.Context, winArch, msys2Override string, logFn LogFn) error {
	envDir, pkgPrefix := normalizeWinArch(winArch)
	msysRoot := detectMSYS2(msys2Override)

	if msysRoot == "" {
		logFn("info", "MSYS2 not found. Attempting installation via winget...")
		cmd := exec.CommandContext(ctx, "winget", "install", "-e", "--id", "MSYS2.MSYS2", "--accept-package-agreements", "--accept-source-agreements")
		if err := streamCmd(cmd, logFn); err != nil {
			return fmt.Errorf("winget MSYS2 install failed (please install MSYS2 from https://www.msys2.org/): %w", err)
		}
		msysRoot = detectMSYS2(msys2Override)
		if msysRoot == "" {
			return fmt.Errorf("MSYS2 installed but not detected in C:\\msys64; please specify its path")
		}
	}

	bashExe := filepath.Join(msysRoot, "usr", "bin", "bash.exe")
	pacmanCmd := fmt.Sprintf("pacman -S --needed --noconfirm base-devel git autoconf automake %s-toolchain %s-SDL2 %s-glib2", pkgPrefix, pkgPrefix, pkgPrefix)
	logFn("info", fmt.Sprintf("Installing %s toolchain packages via MSYS2 pacman...", envDir))

	cmd := exec.CommandContext(ctx, bashExe, "-lc", pacmanCmd)
	cmd.Env = append(os.Environ(), "MSYSTEM="+strings.ToUpper(envDir), "CHERE_INVOKING=1")
	if err := streamCmd(cmd, logFn); err != nil {
		return fmt.Errorf("MSYS2 pacman install failed: %w", err)
	}
	logFn("success", fmt.Sprintf("MSYS2 (%s) toolchain ready!", envDir))
	return nil
}

func streamCmd(cmd *exec.Cmd, logFn LogFn) error {
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		logFn("info", sc.Text())
	}
	return cmd.Wait()
}
