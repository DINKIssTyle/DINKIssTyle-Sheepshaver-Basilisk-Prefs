package gitops

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/DINKIssTyle/macemu-patcher/internal/model"
	"github.com/DINKIssTyle/macemu-patcher/internal/patcher"
)

const DefaultRepoURL = "https://github.com/kanjitalk755/macemu.git"

type LogFn func(level, msg string)

// Inspect returns the current git and folder status of repoPath.
func Inspect(repoPath string) model.RepoStatus {
	st := model.RepoStatus{Path: repoPath}
	if repoPath == "" {
		return st
	}
	fi, err := os.Stat(repoPath)
	if err != nil || !fi.IsDir() {
		return st
	}
	st.Exists = true
	st.HasBasiliskII = dirExists(filepath.Join(repoPath, "BasiliskII"))
	st.HasSheepShaver = dirExists(filepath.Join(repoPath, "SheepShaver"))
	st.HasBackup = patcher.HasBackup(repoPath)

	if !dirExists(filepath.Join(repoPath, ".git")) {
		return st
	}

	st.RemoteURL = gitOutput(repoPath, "remote", "get-url", "origin")
	st.Branch = gitOutput(repoPath, "rev-parse", "--abbrev-ref", "HEAD")
	st.CommitHash = gitOutput(repoPath, "rev-parse", "--short", "HEAD")
	st.CommitMessage = gitOutput(repoPath, "log", "-1", "--pretty=%s")
	st.CommitDate = gitOutput(repoPath, "log", "-1", "--pretty=%ci")
	porcelain := gitOutput(repoPath, "status", "--porcelain")
	st.Dirty = strings.TrimSpace(porcelain) != ""
	return st
}

// CloneOrUpdate clones macemu if missing, or fetches/pulls the requested branch if present.
func CloneOrUpdate(ctx context.Context, repoURL, repoPath, branch string, logFn LogFn) error {
	if repoURL == "" {
		repoURL = DefaultRepoURL
	}
	if repoPath == "" {
		return fmt.Errorf("repository path is required")
	}

	if !dirExists(filepath.Join(repoPath, ".git")) {
		if err := os.MkdirAll(filepath.Dir(repoPath), 0o755); err != nil {
			return err
		}
		args := []string{"clone", "--progress"}
		if branch != "" {
			args = append(args, "-b", branch)
		}
		args = append(args, repoURL, repoPath)
		logFn("info", fmt.Sprintf("Cloning %s -> %s", repoURL, repoPath))
		if err := runStream(ctx, "", "git", args, logFn); err != nil {
			return fmt.Errorf("git clone failed: %w", err)
		}
		logFn("success", "Repository cloned successfully.")
		return nil
	}

	logFn("info", fmt.Sprintf("Fetching latest upstream changes in %s ...", repoPath))
	if err := runStream(ctx, repoPath, "git", []string{"fetch", "--all", "--prune"}, logFn); err != nil {
		return fmt.Errorf("git fetch failed: %w", err)
	}
	if branch != "" {
		if err := runStream(ctx, repoPath, "git", []string{"checkout", branch}, logFn); err != nil {
			return fmt.Errorf("git checkout %s failed: %w", branch, err)
		}
	}
	if err := runStream(ctx, repoPath, "git", []string{"pull", "--ff-only"}, logFn); err != nil {
		logFn("warn", "Fast-forward pull skipped (local modifications or patches present). Use 'Reset to Upstream' to sync cleanly.")
		return nil
	}
	logFn("success", "Repository updated to latest upstream commit.")
	return nil
}

// ResetClean restores the git working tree to a clean upstream HEAD and removes untracked patch files.
func ResetClean(ctx context.Context, repoPath string, logFn LogFn) error {
	if !dirExists(filepath.Join(repoPath, ".git")) {
		return fmt.Errorf("not a git repository: %s", repoPath)
	}
	logFn("info", "Resetting working tree to clean upstream HEAD...")
	if err := runStream(ctx, repoPath, "git", []string{"reset", "--hard", "HEAD"}, logFn); err != nil {
		return err
	}
	if err := runStream(ctx, repoPath, "git", []string{"clean", "-fd"}, logFn); err != nil {
		return err
	}
	logFn("success", "Working tree reset cleanly.")
	return nil
}

func runStream(ctx context.Context, dir, bin string, args []string, logFn LogFn) error {
	cmd := exec.CommandContext(ctx, bin, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return err
	}
	scanner := bufio.NewScanner(stdout)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" && logFn != nil {
			logFn("info", line)
		}
	}
	return cmd.Wait()
}

func gitOutput(dir string, args ...string) string {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}
