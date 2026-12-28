package builder

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/DINKIssTyle/macemu-patcher/internal/model"
	"github.com/DINKIssTyle/macemu-patcher/internal/patcher"
)

type LogFn func(level, msg string)

// Build compiles the requested emulators for the host OS and packages artifacts.
func Build(ctx context.Context, cfg model.BuildConfig, logFn LogFn) model.BuildResult {
	start := time.Now()
	if cfg.Jobs <= 0 {
		cfg.Jobs = runtime.NumCPU()
	}
	if cfg.OutputDir == "" {
		cfg.OutputDir = filepath.Join(filepath.Dir(cfg.RepoPath), "output", fmt.Sprintf("%s-%s", runtime.GOOS, runtime.GOARCH))
	}
	if err := os.MkdirAll(cfg.OutputDir, 0o755); err != nil {
		return model.BuildResult{Success: false, Error: err.Error(), Duration: time.Since(start).Round(time.Millisecond).String()}
	}

	res := buildOS(ctx, cfg, logFn)
	res.OutputDir = cfg.OutputDir
	res.Duration = time.Since(start).Round(time.Millisecond).String()

	if res.Success && cfg.BundleShaders {
		if err := copyBundledShaders(cfg.OutputDir, logFn); err != nil {
			logFn("warn", "Failed to copy bundled shaders: "+err.Error())
		}
	}
	return res
}

func copyBundledShaders(outputDir string, logFn LogFn) error {
	shadersDir := filepath.Join(outputDir, "shaders")
	if err := os.MkdirAll(shadersDir, 0o755); err != nil {
		return err
	}
	entries, err := fs.ReadDir(patcher.EmbeddedAssets, "embed/shaders")
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := patcher.EmbeddedAssets.ReadFile("embed/shaders/" + e.Name())
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(shadersDir, e.Name()), data, 0o644); err != nil {
			return err
		}
	}
	logFn("info", fmt.Sprintf("Copied %d bundled GLSL shader(s) to %s", len(entries), shadersDir))
	return nil
}

func streamCommand(ctx context.Context, dir string, extraEnv []string, bin string, args []string, logFn LogFn) error {
	cmd := exec.CommandContext(ctx, bin, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return err
	}

	sc := bufio.NewScanner(stdout)
	buf := make([]byte, 0, 64*1024)
	sc.Buffer(buf, 2*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) != "" && logFn != nil {
			logFn("info", line)
		}
	}
	return cmd.Wait()
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func dirSize(path string) int64 {
	var total int64
	_ = filepath.Walk(path, func(_ string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() {
			total += fi.Size()
		}
		return nil
	})
	return total
}
