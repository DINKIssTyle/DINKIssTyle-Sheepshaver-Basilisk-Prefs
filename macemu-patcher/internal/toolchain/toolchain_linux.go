//go:build linux

package toolchain

import (
	"bufio"
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/DINKIssTyle/macemu-patcher/internal/model"
)

func checkOS(winArch, msys2Override string) model.ToolchainStatus {
	info := BasePlatformInfo()
	pkgMgr, installCmd := detectLinuxPkgMgr()
	info.Distro = pkgMgr

	var checks []model.ToolCheck
	checks = append(checks,
		checkBinary("git", "Git", true, "git", []string{"--version"}, installCmd),
		checkBinary("g++", "G++ Compiler", true, "g++", []string{"--version"}, installCmd),
		checkBinary("make", "GNU Make", true, "make", []string{"--version"}, installCmd),
		checkBinary("autoconf", "Autoconf", true, "autoconf", []string{"--version"}, installCmd),
		checkBinary("automake", "Automake", true, "automake", []string{"--version"}, installCmd),
		checkBinary("pkg-config", "pkg-config", true, "pkg-config", []string{"--version"}, installCmd),
		checkPkgConfig("sdl2", "SDL2 Dev (sdl2)", true, "sdl2", installCmd),
		checkPkgConfig("gl", "OpenGL Dev (gl)", true, "gl", installCmd),
		checkPkgConfig("gtk3", "GTK3 Dev (optional GUI)", false, "gtk+-3.0", installCmd),
	)

	allReady := true
	for i := range checks {
		if !checks[i].Installed && pkgMgr != "unknown" {
			checks[i].CanAutoFix = true
		}
		if checks[i].Required && !checks[i].Installed {
			allReady = false
		}
	}

	return model.ToolchainStatus{
		Platform:       info,
		Checks:         checks,
		AllReady:       allReady,
		InstallCommand: installCmd,
	}
}

func checkPkgConfig(id, name string, required bool, pkg, hint string) model.ToolCheck {
	c := model.ToolCheck{ID: id, Name: name, Required: required, Hint: hint}
	out, err := exec.Command("pkg-config", "--modversion", pkg).Output()
	if err == nil {
		c.Installed = true
		c.Version = strings.TrimSpace(string(out))
		c.Path = "pkg-config:" + pkg
	}
	return c
}

func detectLinuxPkgMgr() (string, string) {
	if _, err := exec.LookPath("apt-get"); err == nil {
		return "apt", "sudo apt-get update && sudo apt-get install -y build-essential git autoconf automake pkg-config libsdl2-dev libgl1-mesa-dev libgtk-3-dev"
	}
	if _, err := exec.LookPath("dnf"); err == nil {
		return "dnf", "sudo dnf install -y gcc-c++ make git autoconf automake pkgconf-pkg-config SDL2-devel mesa-libGL-devel gtk3-devel"
	}
	if _, err := exec.LookPath("pacman"); err == nil {
		return "pacman", "sudo pacman -S --needed --noconfirm base-devel git autoconf automake pkgconf sdl2 mesa gtk3"
	}
	return "unknown", "Install g++, make, git, autoconf, automake, pkg-config, SDL2-dev, OpenGL-dev, GTK3-dev"
}

func autoInstallOS(ctx context.Context, winArch, msys2Override string, logFn LogFn) error {
	pkgMgr, installCmd := detectLinuxPkgMgr()
	if pkgMgr == "unknown" {
		return fmt.Errorf("unsupported package manager; please run: %s", installCmd)
	}
	pkexec, err := exec.LookPath("pkexec")
	if err != nil {
		return fmt.Errorf("pkexec not found; please run in terminal:\n%s", installCmd)
	}

	rawCmd := strings.ReplaceAll(installCmd, "sudo ", "")
	logFn("info", "Requesting privilege elevation via pkexec to install build dependencies...")
	cmd := exec.CommandContext(ctx, pkexec, "sh", "-c", rawCmd)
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
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("package installation failed: %w", err)
	}
	logFn("success", "Linux build dependencies installed.")
	return nil
}
