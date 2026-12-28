package services

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"sync"

	"github.com/DINKIssTyle/macemu-patcher/internal/builder"
	"github.com/DINKIssTyle/macemu-patcher/internal/gitops"
	"github.com/DINKIssTyle/macemu-patcher/internal/model"
	"github.com/DINKIssTyle/macemu-patcher/internal/patcher"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// PatcherService is the primary Wails3 backend service bound to the Svelte UI.
type PatcherService struct {
	app    *application.App
	engine *patcher.Engine

	mu          sync.Mutex
	buildCancel context.CancelFunc
	building    bool
}

func NewPatcherService() *PatcherService {
	return &PatcherService{
		engine: patcher.NewEngine(),
	}
}

func (s *PatcherService) SetApp(app *application.App) {
	s.app = app
}

func (s *PatcherService) emitLog(source, level, msg string) {
	if s.app == nil {
		return
	}
	s.app.Event.Emit("app:log", model.LogEvent{
		Source:  source,
		Level:   level,
		Message: msg,
	})
}

// GetDefaultRepoURL returns the canonical upstream macemu repository URL.
func (s *PatcherService) GetDefaultRepoURL() string {
	return gitops.DefaultRepoURL
}

// CheckToolchain inspects required compilers and libraries on the host OS.
func (s *PatcherService) CheckToolchain(winArch, msys2Path string) model.ToolchainStatus {
	return toolchainCheck(winArch, msys2Path)
}

// AutoInstallToolchain installs missing toolchain items for the host OS.
func (s *PatcherService) AutoInstallToolchain(winArch, msys2Path string) error {
	s.emitLog("toolchain", "info", "Starting toolchain preparation...")
	err := toolchainInstall(context.Background(), winArch, msys2Path, func(level, msg string) {
		s.emitLog("toolchain", level, msg)
	})
	if err != nil {
		s.emitLog("toolchain", "error", err.Error())
		return err
	}
	return nil
}

// InspectRepo inspects the local macemu directory.
func (s *PatcherService) InspectRepo(repoPath string) model.RepoStatus {
	return gitops.Inspect(repoPath)
}

// CloneOrUpdateRepo clones or updates the macemu source tree.
func (s *PatcherService) CloneOrUpdateRepo(repoURL, repoPath, branch string) (model.RepoStatus, error) {
	err := gitops.CloneOrUpdate(context.Background(), repoURL, repoPath, branch, func(level, msg string) {
		s.emitLog("git", level, msg)
	})
	st := gitops.Inspect(repoPath)
	if err != nil {
		s.emitLog("git", "error", err.Error())
		return st, err
	}
	return st, nil
}

// ResetRepo resets the macemu repository to a clean upstream state.
func (s *PatcherService) ResetRepo(repoPath string) (model.RepoStatus, error) {
	err := gitops.ResetClean(context.Background(), repoPath, func(level, msg string) {
		s.emitLog("git", level, msg)
	})
	st := gitops.Inspect(repoPath)
	if err != nil {
		s.emitLog("git", "error", err.Error())
		return st, err
	}
	return st, nil
}

// AnalyzePatches runs the active semantic patch analyzer without modifying files.
func (s *PatcherService) AnalyzePatches(opts model.PatchOptions) (*model.PatchAnalysisReport, error) {
	s.emitLog("patch", "info", fmt.Sprintf("Analyzing patch anchors in %s (target OS: %s)...", opts.RepoPath, opts.TargetOS))
	report, err := s.engine.Analyze(opts)
	if err != nil {
		s.emitLog("patch", "error", err.Error())
		return nil, err
	}
	s.emitLog("patch", "info", "Analysis complete: "+report.Summary)
	return report, nil
}

// ApplyPatches applies the analyzed patches atomically with backup.
func (s *PatcherService) ApplyPatches(opts model.PatchOptions) (*model.PatchAnalysisReport, error) {
	s.emitLog("patch", "info", "Applying semantic patches with automatic backup...")
	report, err := s.engine.Apply(opts)
	if err != nil {
		s.emitLog("patch", "error", err.Error())
		return report, err
	}
	s.emitLog("patch", "success", "Patches applied successfully: "+report.Summary)
	return report, nil
}

// RollbackPatches restores original files from .macemu-patcher-backup.
func (s *PatcherService) RollbackPatches(repoPath string) (int, error) {
	count, err := s.engine.Rollback(repoPath)
	if err != nil {
		s.emitLog("patch", "error", err.Error())
		return count, err
	}
	s.emitLog("patch", "success", fmt.Sprintf("Restored %d file(s) from backup.", count))
	return count, nil
}

// StartBuild runs the OS-specific emulator build in the background and streams logs.
func (s *PatcherService) StartBuild(cfg model.BuildConfig) error {
	s.mu.Lock()
	if s.building {
		s.mu.Unlock()
		return fmt.Errorf("a build is already running")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.buildCancel = cancel
	s.building = true
	s.mu.Unlock()

	go func() {
		defer func() {
			s.mu.Lock()
			s.building = false
			s.buildCancel = nil
			s.mu.Unlock()
		}()
		s.emitLog("build", "info", "Starting build pipeline...")
		res := builder.Build(ctx, cfg, func(level, msg string) {
			s.emitLog("build", level, msg)
		})
		if res.Success {
			s.emitLog("build", "success", fmt.Sprintf("Build finished in %s -> %s", res.Duration, res.OutputDir))
		} else {
			s.emitLog("build", "error", "Build failed: "+res.Error)
		}
		if s.app != nil {
			s.app.Event.Emit("build:done", res)
		}
	}()
	return nil
}

// CancelBuild stops any running build process.
func (s *PatcherService) CancelBuild() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.buildCancel != nil {
		s.buildCancel()
		s.emitLog("build", "warn", "Build cancellation requested.")
	}
}

// OpenFolder opens a directory in the host OS file manager.
func (s *PatcherService) OpenFolder(path string) error {
	if path == "" {
		return fmt.Errorf("path is empty")
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", path).Start()
	case "windows":
		return exec.Command("explorer", path).Start()
	default:
		return exec.Command("xdg-open", path).Start()
	}
}
