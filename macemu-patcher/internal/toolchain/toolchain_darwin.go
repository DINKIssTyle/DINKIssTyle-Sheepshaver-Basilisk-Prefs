//go:build darwin

package toolchain

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/DINKIssTyle/macemu-patcher/internal/model"
)

const sdl2MacDMGURL = "https://github.com/libsdl-org/SDL/releases/download/release-2.32.4/SDL2-2.32.4.dmg"

func checkOS(winArch, msys2Override string) model.ToolchainStatus {
	info := BasePlatformInfo()
	var checks []model.ToolCheck

	// 1. Git
	checks = append(checks, checkBinary("git", "Git", true, "git", []string{"--version"}, "xcode-select --install"))

	// 2. Xcode / xcodebuild
	xb := checkBinary("xcodebuild", "Xcode (xcodebuild)", true, "xcodebuild", []string{"-version"}, "Install Xcode from the App Store and run: sudo xcode-select -s /Applications/Xcode.app")
	if xb.Installed {
		info.XcodeVersion = xb.Version
	}
	checks = append(checks, xb)

	// 3. SDL2.framework (/Library/Frameworks or ~/Library/Frameworks)
	sdlCheck := model.ToolCheck{
		ID:         "sdl2_framework",
		Name:       "SDL2.framework",
		Required:   true,
		Hint:       "Install SDL2.framework into ~/Library/Frameworks or /Library/Frameworks",
		CanAutoFix: true,
	}
	home, _ := os.UserHomeDir()
	candidates := []string{
		"/Library/Frameworks/SDL2.framework",
		filepath.Join(home, "Library", "Frameworks", "SDL2.framework"),
	}
	for _, cand := range candidates {
		if fi, err := os.Stat(cand); err == nil && fi.IsDir() {
			sdlCheck.Installed = true
			sdlCheck.Path = cand
			sdlCheck.Version = "Installed"
			break
		}
	}
	checks = append(checks, sdlCheck)

	// 4. make (needed for SheepShaver `make links`)
	checks = append(checks, checkBinary("make", "Make", true, "make", []string{"--version"}, "xcode-select --install"))

	// 5. gmp & mpfr (required by BasiliskII macOS FPU / uae_cpu)
	gmpCheck := model.ToolCheck{
		ID:         "gmp_mpfr",
		Name:       "GMP & MPFR (BasiliskII)",
		Required:   true,
		Hint:       "brew install gmp mpfr",
		CanAutoFix: true,
	}
	for _, libDir := range []string{"/opt/homebrew/lib", "/usr/local/lib"} {
		_, errG := os.Stat(filepath.Join(libDir, "libgmp.dylib"))
		_, errM := os.Stat(filepath.Join(libDir, "libmpfr.dylib"))
		if errG == nil && errM == nil {
			gmpCheck.Installed = true
			gmpCheck.Path = libDir
			gmpCheck.Version = "Installed"
			break
		}
	}
	checks = append(checks, gmpCheck)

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
		InstallCommand: "xcode-select --install  # + SDL2.framework in ~/Library/Frameworks",
	}
}

func autoInstallOS(ctx context.Context, winArch, msys2Override string, logFn LogFn) error {
	status := checkOS(winArch, msys2Override)
	for _, c := range status.Checks {
		if c.Installed {
			continue
		}
		if c.ID == "sdl2_framework" {
			if err := installSDL2FrameworkMac(ctx, logFn); err != nil {
				return err
			}
		} else if c.ID == "gmp_mpfr" {
			brewPath, err := exec.LookPath("brew")
			if err != nil {
				return fmt.Errorf("Homebrew not found; please install gmp and mpfr manually")
			}
			logFn("info", "Installing gmp & mpfr via Homebrew...")
			cmd := exec.CommandContext(ctx, brewPath, "install", "gmp", "mpfr")
			if out, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("brew install gmp mpfr failed: %v (%s)", err, strings.TrimSpace(string(out)))
			}
			logFn("success", "gmp & mpfr installed via Homebrew.")
		} else if c.ID == "git" || c.ID == "make" {
			logFn("info", "Triggering macOS Command Line Tools installer (xcode-select --install)...")
			_ = exec.CommandContext(ctx, "xcode-select", "--install").Start()
		} else if c.ID == "xcodebuild" {
			logFn("warn", "Full Xcode is required for .app bundle builds. Please install Xcode from the Mac App Store.")
		}
	}
	return nil
}

func installSDL2FrameworkMac(ctx context.Context, logFn LogFn) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	destDir := filepath.Join(home, "Library", "Frameworks")
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}

	tmpDMG := filepath.Join(os.TempDir(), "SDL2-macemu-patcher.dmg")
	mountPoint := filepath.Join(os.TempDir(), "SDL2-macemu-mount")
	_ = os.Remove(tmpDMG)
	_ = os.MkdirAll(mountPoint, 0o755)

	logFn("info", "Downloading official SDL2.framework DMG from GitHub...")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sdl2MacDMGURL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("download SDL2 DMG failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("SDL2 download HTTP %d", resp.StatusCode)
	}

	f, err := os.Create(tmpDMG)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return err
	}
	f.Close()
	defer os.Remove(tmpDMG)

	logFn("info", "Mounting SDL2 DMG...")
	attach := exec.CommandContext(ctx, "hdiutil", "attach", "-nobrowse", "-quiet", "-mountpoint", mountPoint, tmpDMG)
	if out, err := attach.CombinedOutput(); err != nil {
		return fmt.Errorf("hdiutil attach failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	defer func() {
		_ = exec.Command("hdiutil", "detach", "-quiet", mountPoint).Run()
		_ = os.RemoveAll(mountPoint)
	}()

	srcFw := filepath.Join(mountPoint, "SDL2.framework")
	destFw := filepath.Join(destDir, "SDL2.framework")
	_ = os.RemoveAll(destFw)

	logFn("info", fmt.Sprintf("Copying SDL2.framework -> %s", destFw))
	cpCmd := exec.CommandContext(ctx, "ditto", srcFw, destFw)
	if out, err := cpCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("ditto SDL2.framework failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}

	logFn("success", "SDL2.framework installed to ~/Library/Frameworks/SDL2.framework")
	return nil
}
