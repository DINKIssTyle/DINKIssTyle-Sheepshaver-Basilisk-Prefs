package patcher

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/DINKIssTyle/macemu-patcher/internal/model"
)

const backupDirName = ".macemu-patcher-backup"

type fileTask struct {
	relPath   string
	isNew     bool
	newBody   string
	transforms []ruleTransform
}

type ruleTransform struct {
	ruleID      string
	category    string
	emulator    string
	description string
	fn          func(content string) (string, model.MatchStatus, string, string)
}

// Engine analyzes, applies, and rolls back semantic patches on a macemu tree.
type Engine struct{}

func NewEngine() *Engine {
	return &Engine{}
}

// Analyze performs a dry-run semantic analysis without modifying disk files.
func (e *Engine) Analyze(opts model.PatchOptions) (*model.PatchAnalysisReport, error) {
	return e.run(opts, false)
}

// Apply analyzes and writes all non-conflicting patches atomically with backup.
func (e *Engine) Apply(opts model.PatchOptions) (*model.PatchAnalysisReport, error) {
	return e.run(opts, true)
}

// Rollback restores all files saved in .macemu-patcher-backup inside repoPath.
func (e *Engine) Rollback(repoPath string) (int, error) {
	backupRoot := filepath.Join(repoPath, backupDirName)
	info, err := os.Stat(backupRoot)
	if err != nil || !info.IsDir() {
		return 0, fmt.Errorf("no backup directory found at %s", backupRoot)
	}

	restored := 0
	err = filepath.Walk(backupRoot, func(p string, fi os.FileInfo, walkErr error) error {
		if walkErr != nil || fi.IsDir() {
			return walkErr
		}
		rel, err := filepath.Rel(backupRoot, p)
		if err != nil {
			return err
		}
		dest := filepath.Join(repoPath, rel)
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dest, data, 0o644); err != nil {
			return err
		}
		restored++
		return nil
	})
	if err != nil {
		return restored, err
	}
	_ = os.RemoveAll(backupRoot)
	return restored, nil
}

// HasBackup reports whether a patch backup exists for the given repo.
func HasBackup(repoPath string) bool {
	if repoPath == "" {
		return false
	}
	fi, err := os.Stat(filepath.Join(repoPath, backupDirName))
	return err == nil && fi.IsDir()
}

func (e *Engine) run(opts model.PatchOptions, writeChanges bool) (*model.PatchAnalysisReport, error) {
	if opts.RepoPath == "" {
		return nil, fmt.Errorf("repoPath is required")
	}
	targetOS := opts.TargetOS
	if targetOS == "" {
		targetOS = runtime.GOOS
	}

	report := &model.PatchAnalysisReport{
		RepoPath:  opts.RepoPath,
		TargetOS:  targetOS,
		BackupDir: filepath.Join(opts.RepoPath, backupDirName),
	}

	tasks, err := e.buildTasks(opts, targetOS)
	if err != nil {
		return nil, err
	}

	// Track resolved real paths to avoid double-patching symlinked SDL files
	seenReal := map[string]bool{}
	pendingWrites := map[string]string{}
	pendingOriginals := map[string][]byte{}

	for _, task := range tasks {
		absPath := filepath.Join(opts.RepoPath, filepath.FromSlash(task.relPath))
		realPath := absPath
		if resolved, err := filepath.EvalSymlinks(absPath); err == nil {
			realPath = resolved
		}
		if seenReal[realPath] {
			continue
		}
		seenReal[realPath] = true

		preview := model.FilePatchPreview{
			FilePath:  task.relPath,
			IsNewFile: task.isNew,
		}

		if task.isNew {
			existingBytes, readErr := os.ReadFile(absPath)
			if readErr == nil && string(existingBytes) == task.newBody {
				preview.Status = model.StatusAlreadyApplied
				preview.Rules = []model.RuleResult{{
					RuleID:      "create:" + task.relPath,
					Category:    inferCategory(task.relPath),
					Emulator:    inferEmulator(task.relPath),
					FilePath:    task.relPath,
					Description: "Install cross-platform payload " + filepath.Base(task.relPath),
					Status:      model.StatusAlreadyApplied,
					Message:     "File already exists and matches latest payload",
				}}
				report.AppliedCount++
			} else {
				preview.Status = model.StatusCreateNew
				oldStr := ""
				if readErr == nil {
					oldStr = string(existingBytes)
					pendingOriginals[task.relPath] = existingBytes
				}
				preview.Diff = GenerateUnifiedDiff(task.relPath, oldStr, task.newBody)
				preview.Rules = []model.RuleResult{{
					RuleID:      "create:" + task.relPath,
					Category:    inferCategory(task.relPath),
					Emulator:    inferEmulator(task.relPath),
					FilePath:    task.relPath,
					Description: "Install cross-platform payload " + filepath.Base(task.relPath),
					Status:      model.StatusCreateNew,
					Message:     "Will write " + task.relPath,
				}}
				report.NewFileCount++
				pendingWrites[task.relPath] = task.newBody
			}
			report.Files = append(report.Files, preview)
			continue
		}

		raw, readErr := os.ReadFile(absPath)
		if readErr != nil {
			preview.Status = model.StatusConflict
			preview.Rules = []model.RuleResult{{
				RuleID:      "missing:" + task.relPath,
				Category:    inferCategory(task.relPath),
				Emulator:    inferEmulator(task.relPath),
				FilePath:    task.relPath,
				Description: "Read target source file",
				Status:      model.StatusConflict,
				Message:     fmt.Sprintf("Target file not found: %s", task.relPath),
			}}
			report.ConflictCount++
			report.Files = append(report.Files, preview)
			continue
		}

		origStr := string(raw)
		curStr := origStr
		fileStatus := model.StatusAlreadyApplied

		for _, tr := range task.transforms {
			nextStr, st, msg, anchor := tr.fn(curStr)
			preview.Rules = append(preview.Rules, model.RuleResult{
				RuleID:      tr.ruleID,
				Category:    tr.category,
				Emulator:    tr.emulator,
				FilePath:    task.relPath,
				Description: tr.description,
				Status:      st,
				Message:     msg,
				AnchorInfo:  anchor,
			})
			switch st {
			case model.StatusConflict:
				report.ConflictCount++
				fileStatus = model.StatusConflict
			case model.StatusFuzzy:
				report.FuzzyCount++
				if fileStatus != model.StatusConflict {
					fileStatus = model.StatusFuzzy
				}
				curStr = nextStr
			case model.StatusExact:
				report.ExactCount++
				if fileStatus != model.StatusConflict && fileStatus != model.StatusFuzzy {
					fileStatus = model.StatusExact
				}
				curStr = nextStr
			case model.StatusAlreadyApplied:
				report.AppliedCount++
			}
		}

		preview.Status = fileStatus
		if curStr != origStr {
			preview.Diff = GenerateUnifiedDiff(task.relPath, origStr, curStr)
			pendingWrites[task.relPath] = curStr
			pendingOriginals[task.relPath] = raw
		}
		report.Files = append(report.Files, preview)
	}

	report.CanApply = report.ConflictCount == 0 && len(pendingWrites) > 0

	if writeChanges {
		if report.ConflictCount > 0 {
			return report, fmt.Errorf("cannot apply patches: %d conflict(s) detected", report.ConflictCount)
		}
		if len(pendingWrites) > 0 {
			// Save originals to backup directory (preserve earliest backup if already exists)
			for relPath, orig := range pendingOriginals {
				bkPath := filepath.Join(report.BackupDir, filepath.FromSlash(relPath))
				if _, err := os.Stat(bkPath); os.IsNotExist(err) {
					if err := os.MkdirAll(filepath.Dir(bkPath), 0o755); err != nil {
						return report, err
					}
					if err := os.WriteFile(bkPath, orig, 0o644); err != nil {
						return report, err
					}
				}
			}
			// Write patched files
			for relPath, body := range pendingWrites {
				absPath := filepath.Join(opts.RepoPath, filepath.FromSlash(relPath))
				if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
					return report, err
				}
				if err := os.WriteFile(absPath, []byte(body), 0o644); err != nil {
					return report, err
				}
			}
		}
		report.Applied = true
	}

	report.Summary = fmt.Sprintf(
		"Exact: %d, Fuzzy: %d, New: %d, Already applied: %d, Conflicts: %d",
		report.ExactCount, report.FuzzyCount, report.NewFileCount, report.AppliedCount, report.ConflictCount,
	)
	return report, nil
}

func (e *Engine) buildTasks(opts model.PatchOptions, targetOS string) ([]fileTask, error) {
	var tasks []fileTask

	if opts.EnableShader {
		shaderH, err := readEmbedded("embed/video_shader.h")
		if err != nil {
			return nil, err
		}
		shaderCpp, err := readEmbedded("embed/video_shader.cpp")
		if err != nil {
			return nil, err
		}

		// Shared SDL2 shader payload files (BasiliskII/src/SDL is symlinked into SheepShaver/src/SDL)
		tasks = append(tasks,
			fileTask{relPath: "BasiliskII/src/SDL/video_shader.h", isNew: true, newBody: shaderH},
			fileTask{relPath: "BasiliskII/src/SDL/video_shader.cpp", isNew: true, newBody: shaderCpp},
			fileTask{
				relPath: "BasiliskII/src/SDL/video_sdl2.cpp",
				transforms: []ruleTransform{
					{ruleID: "shader:sdl2:include", category: "shader", emulator: "Shared", description: "Include video_shader.h", fn: patchVideoSDL2Include},
					{ruleID: "shader:sdl2:renderer", category: "shader", emulator: "Shared", description: "Force OpenGL renderer & init shader", fn: patchVideoSDL2RendererHint},
					{ruleID: "shader:sdl2:present", category: "shader", emulator: "Shared", description: "Render via GLSL shader pipeline", fn: patchVideoSDL2Present},
					{ruleID: "shader:sdl2:hotkey", category: "shader", emulator: "Shared", description: "Add shader reload hotkey (F6)", fn: patchVideoSDL2Hotkey},
				},
			},
		)

		if opts.TargetBasiliskII {
			tasks = append(tasks,
				fileTask{
					relPath: "BasiliskII/src/prefs_items.cpp",
					transforms: []ruleTransform{
						{ruleID: "shader:b2:prefs_items", category: "shader", emulator: "BasiliskII", description: "Add shader preference items", fn: patchPrefsItemsShader},
					},
				},
				fileTask{
					relPath: "BasiliskII/src/prefs.cpp",
					transforms: []ruleTransform{
						{ruleID: "shader:b2:prefs_buf", category: "shader", emulator: "BasiliskII", description: "Expand prefs line buffer (256 -> 4096)", fn: patchPrefsBufferSize},
					},
				},
			)
			tasks = append(tasks, buildSystemShaderTask("BasiliskII", targetOS))
		}

		if opts.TargetSheepShaver {
			tasks = append(tasks,
				fileTask{
					relPath: "SheepShaver/src/prefs_items.cpp",
					transforms: []ruleTransform{
						{ruleID: "shader:ss:prefs_items", category: "shader", emulator: "SheepShaver", description: "Add shader preference items", fn: patchPrefsItemsShader},
					},
				},
				fileTask{
					relPath: "SheepShaver/src/prefs.cpp",
					transforms: []ruleTransform{
						{ruleID: "shader:ss:prefs_buf", category: "shader", emulator: "SheepShaver", description: "Expand prefs line buffer (256 -> 4096)", fn: patchPrefsBufferSize},
					},
				},
			)
			tasks = append(tasks, buildSystemShaderTask("SheepShaver", targetOS))
		}
	}

	// Clipboard patches (Linux default; Windows optional; macOS uses native Cocoa)
	if opts.EnableBasiliskClip && opts.TargetBasiliskII && targetOS != "darwin" {
		clipCpp, err := readEmbedded("embed/clip_sdl.cpp")
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, fileTask{relPath: "BasiliskII/src/SDL/clip_sdl.cpp", isNew: true, newBody: clipCpp})
		cfgPath := "BasiliskII/src/Unix/configure.ac"
		if targetOS == "windows" {
			cfgPath = "BasiliskII/src/Windows/Makefile.in"
		}
		tasks = append(tasks, fileTask{
			relPath: cfgPath,
			transforms: []ruleTransform{{
				ruleID:      "clip:b2:configure",
				category:    "clipboard",
				emulator:    "BasiliskII",
				description: "Use ../SDL/clip_sdl.cpp for multi-language clipboard",
				fn:          func(c string) (string, model.MatchStatus, string, string) { return patchConfigureAcClipboard(c, "clip_sdl.cpp", targetOS) },
			}},
		})
	}

	if opts.EnableSheepClip && opts.TargetSheepShaver && targetOS != "darwin" {
		clipSS, err := readEmbedded("embed/clip_ss_sdl.cpp")
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, fileTask{relPath: "BasiliskII/src/SDL/clip_ss_sdl.cpp", isNew: true, newBody: clipSS})
		cfgPath := "SheepShaver/src/Unix/configure.ac"
		if targetOS == "windows" {
			cfgPath = "SheepShaver/src/Windows/Makefile.in"
		}
		tasks = append(tasks, fileTask{
			relPath: cfgPath,
			transforms: []ruleTransform{{
				ruleID:      "clip:ss:configure",
				category:    "clipboard",
				emulator:    "SheepShaver",
				description: "Use ../SDL/clip_ss_sdl.cpp (Mac -> Host multi-encoding)",
				fn:          func(c string) (string, model.MatchStatus, string, string) { return patchConfigureAcClipboard(c, "clip_ss_sdl.cpp", targetOS) },
			}},
		})
	}

	return mergeTasks(tasks), nil
}

// mergeTasks combines multiple transforms targeting the same file path
// (e.g. shader + clipboard both modifying configure.ac) while preserving order.
func mergeTasks(tasks []fileTask) []fileTask {
	idxByPath := map[string]int{}
	var merged []fileTask
	for _, t := range tasks {
		if idx, ok := idxByPath[t.relPath]; ok && !t.isNew && !merged[idx].isNew {
			merged[idx].transforms = append(merged[idx].transforms, t.transforms...)
		} else {
			idxByPath[t.relPath] = len(merged)
			merged = append(merged, t)
		}
	}
	return merged
}

func buildSystemShaderTask(emulator, targetOS string) fileTask {
	switch targetOS {
	case "darwin":
		projName := emulator + ".xcodeproj"
		if emulator == "SheepShaver" {
			projName = "SheepShaver_Xcode8.xcodeproj"
		}
		pbxPath := fmt.Sprintf("%s/src/MacOSX/%s/project.pbxproj", emulator, projName)
		return fileTask{
			relPath: pbxPath,
			transforms: []ruleTransform{{
				ruleID:      "shader:" + strings.ToLower(emulator) + ":pbxproj",
				category:    "shader",
				emulator:    emulator,
				description: "Register video_shader.cpp/h and OpenGL.framework in Xcode project",
				fn:          func(c string) (string, model.MatchStatus, string, string) { return patchXcodeProjectShader(c, emulator) },
			}},
		}
	case "windows":
		return fileTask{
			relPath: emulator + "/src/Windows/Makefile.in",
			transforms: []ruleTransform{{
				ruleID:      "shader:" + strings.ToLower(emulator) + ":win_makefile",
				category:    "shader",
				emulator:    emulator,
				description: "Add video_shader.cpp and -lopengl32 to Windows Makefile.in",
				fn:          patchWindowsMakefileShader,
			}},
		}
	default:
		return fileTask{
			relPath: emulator + "/src/Unix/configure.ac",
			transforms: []ruleTransform{{
				ruleID:      "shader:" + strings.ToLower(emulator) + ":unix_configure",
				category:    "shader",
				emulator:    emulator,
				description: "Add video_shader.cpp and -lGL to Unix configure.ac",
				fn:          func(c string) (string, model.MatchStatus, string, string) { return patchConfigureAcShader(c, "linux") },
			}},
		}
	}
}

func inferCategory(relPath string) string {
	if strings.Contains(relPath, "clip_") {
		return "clipboard"
	}
	return "shader"
}

func inferEmulator(relPath string) string {
	if strings.HasPrefix(relPath, "SheepShaver/") {
		return "SheepShaver"
	}
	if strings.Contains(relPath, "video_shader") || strings.Contains(relPath, "video_sdl2") {
		return "Shared"
	}
	return "BasiliskII"
}
