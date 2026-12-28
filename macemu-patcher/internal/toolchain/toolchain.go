package toolchain

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/DINKIssTyle/macemu-patcher/internal/model"
)

type LogFn func(level, msg string)

// DefaultWorkspace returns a sensible default directory to store the macemu clone.
func DefaultWorkspace() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "macemu-work"
	}
	return filepath.Join(home, "macemu-patcher-work", "macemu")
}

// BasePlatformInfo populates OS-independent platform fields.
func BasePlatformInfo() model.PlatformInfo {
	return model.PlatformInfo{
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		DefaultWork: DefaultWorkspace(),
		CPUCount:    runtime.NumCPU(),
	}
}

func checkBinary(id, name string, required bool, bin string, verArgs []string, hint string) model.ToolCheck {
	c := model.ToolCheck{
		ID:       id,
		Name:     name,
		Required: required,
		Hint:     hint,
	}
	p, err := exec.LookPath(bin)
	if err != nil {
		return c
	}
	c.Installed = true
	c.Path = p
	if len(verArgs) > 0 {
		out, err := exec.Command(p, verArgs...).CombinedOutput()
		if err == nil {
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			if len(lines) > 0 {
				c.Version = strings.TrimSpace(lines[0])
			}
		}
	}
	return c
}

// Check inspects the host OS compiler and library toolchain.
func Check(winArch, msys2Override string) model.ToolchainStatus {
	return checkOS(winArch, msys2Override)
}

// AutoInstall attempts to install missing dependencies on the host OS.
func AutoInstall(ctx context.Context, winArch, msys2Override string, logFn LogFn) error {
	return autoInstallOS(ctx, winArch, msys2Override, logFn)
}
