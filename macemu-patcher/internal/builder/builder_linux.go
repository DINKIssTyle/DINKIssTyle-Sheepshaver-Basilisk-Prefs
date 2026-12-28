//go:build linux

package builder

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/DINKIssTyle/macemu-patcher/internal/model"
)

func buildOS(ctx context.Context, cfg model.BuildConfig, logFn LogFn) model.BuildResult {
	res := model.BuildResult{Success: true}

	if cfg.BuildBasiliskII {
		art, err := buildUnixTarget(ctx, cfg, "BasiliskII", logFn)
		if err != nil {
			return model.BuildResult{Success: false, Error: "BasiliskII build failed: " + err.Error()}
		}
		res.Artifacts = append(res.Artifacts, art)
	}

	if cfg.BuildSheepShaver {
		ssRoot := filepath.Join(cfg.RepoPath, "SheepShaver")
		logFn("info", "Running `make links` for SheepShaver...")
		if err := streamCommand(ctx, ssRoot, nil, "make", []string{"links"}, logFn); err != nil {
			return model.BuildResult{Success: false, Error: "SheepShaver make links failed: " + err.Error()}
		}
		art, err := buildUnixTarget(ctx, cfg, "SheepShaver", logFn)
		if err != nil {
			return model.BuildResult{Success: false, Error: "SheepShaver build failed: " + err.Error()}
		}
		res.Artifacts = append(res.Artifacts, art)
	}

	return res
}

func buildUnixTarget(ctx context.Context, cfg model.BuildConfig, name string, logFn LogFn) (model.BuildArtifact, error) {
	unixDir := filepath.Join(cfg.RepoPath, name, "src", "Unix")
	if _, err := os.Stat(unixDir); err != nil {
		return model.BuildArtifact{}, fmt.Errorf("Unix build dir not found: %s", unixDir)
	}

	if cfg.CleanBuild {
		_ = streamCommand(ctx, unixDir, nil, "make", []string{"distclean"}, logFn)
	}

	logFn("info", fmt.Sprintf("[%s] Running autogen.sh...", name))
	if err := streamCommand(ctx, unixDir, []string{"NO_CONFIGURE=1"}, "sh", []string{"./autogen.sh"}, logFn); err != nil {
		return model.BuildArtifact{}, fmt.Errorf("autogen.sh failed: %w", err)
	}

	confArgs := []string{
		"--enable-sdl-video=yes",
		"--enable-sdl-audio=yes",
		"--disable-vosf",
		"--without-esd",
		"--without-mon",
	}
	if cfg.EnableGTK {
		confArgs = append(confArgs, "--with-gtk")
	} else {
		confArgs = append(confArgs, "--without-gtk")
	}
	if cfg.EnableJIT {
		confArgs = append(confArgs, "--enable-jit-compiler")
	} else {
		confArgs = append(confArgs, "--disable-jit-compiler")
	}

	logFn("info", fmt.Sprintf("[%s] Running ./configure ...", name))
	if err := streamCommand(ctx, unixDir, nil, "./configure", confArgs, logFn); err != nil {
		return model.BuildArtifact{}, fmt.Errorf("configure failed: %w", err)
	}

	logFn("info", fmt.Sprintf("[%s] Compiling with make -j%d ...", name, cfg.Jobs))
	if err := streamCommand(ctx, unixDir, nil, "make", []string{fmt.Sprintf("-j%d", cfg.Jobs)}, logFn); err != nil {
		return model.BuildArtifact{}, fmt.Errorf("make failed: %w", err)
	}

	binPath := filepath.Join(unixDir, name)
	fi, err := os.Stat(binPath)
	if err != nil {
		return model.BuildArtifact{}, fmt.Errorf("binary not found after build: %s", binPath)
	}

	destPath := filepath.Join(cfg.OutputDir, name)
	if err := copyFile(binPath, destPath, 0o755); err != nil {
		return model.BuildArtifact{}, err
	}

	logFn("success", fmt.Sprintf("%s built -> %s", name, destPath))
	return model.BuildArtifact{
		Emulator: name,
		Name:     name,
		Path:     destPath,
		Size:     fi.Size(),
	}, nil
}
