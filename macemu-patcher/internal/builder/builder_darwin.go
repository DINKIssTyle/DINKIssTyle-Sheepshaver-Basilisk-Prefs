//go:build darwin

package builder

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/DINKIssTyle/macemu-patcher/internal/model"
)

func buildOS(ctx context.Context, cfg model.BuildConfig, logFn LogFn) model.BuildResult {
	res := model.BuildResult{Success: true}
	home, _ := os.UserHomeDir()
	fwSearch := fmt.Sprintf("$(inherited) /Library/Frameworks %s/Library/Frameworks", home)
	hdrSearch := fmt.Sprintf("$(inherited) /Library/Frameworks/SDL2.framework/Headers %s/Library/Frameworks/SDL2.framework/Headers /opt/homebrew/include /usr/local/include", home)
	libSearch := "$(inherited) /opt/homebrew/lib /usr/local/lib"
	symRoot := filepath.Join(cfg.RepoPath, ".macemu-xcode-build")

	if cfg.CleanBuild {
		_ = os.RemoveAll(symRoot)
	}

	if cfg.BuildBasiliskII {
		art, err := buildXcodeTarget(ctx, cfg, "BasiliskII", symRoot, fwSearch, hdrSearch, libSearch, logFn)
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
		art, err := buildXcodeTarget(ctx, cfg, "SheepShaver", symRoot, fwSearch, hdrSearch, libSearch, logFn)
		if err != nil {
			return model.BuildResult{Success: false, Error: "SheepShaver build failed: " + err.Error()}
		}
		res.Artifacts = append(res.Artifacts, art)
	}

	return res
}

func buildXcodeTarget(ctx context.Context, cfg model.BuildConfig, name, symRoot, fwSearch, hdrSearch, libSearch string, logFn LogFn) (model.BuildArtifact, error) {
	macDir := filepath.Join(cfg.RepoPath, name, "src", "MacOSX")
	projPath := filepath.Join(macDir, name+".xcodeproj")
	if name == "SheepShaver" {
		xcode8Proj := filepath.Join(macDir, "SheepShaver_Xcode8.xcodeproj")
		if _, err := os.Stat(xcode8Proj); err == nil {
			projPath = xcode8Proj
		}
	}
	if _, err := os.Stat(projPath); err != nil {
		return model.BuildArtifact{}, fmt.Errorf("Xcode project not found: %s", projPath)
	}

	// If SDL2.framework is installed in ~/Library/Frameworks rather than /Library/Frameworks,
	// rewrite hardcoded /Library/Frameworks/SDL2.framework references in project.pbxproj.
	home, _ := os.UserHomeDir()
	userSDL2 := filepath.Join(home, "Library", "Frameworks", "SDL2.framework")
	if _, errSys := os.Stat("/Library/Frameworks/SDL2.framework"); errSys != nil {
		if _, errUser := os.Stat(userSDL2); errUser == nil {
			pbxFile := filepath.Join(projPath, "project.pbxproj")
			if raw, err := os.ReadFile(pbxFile); err == nil {
				updated := strings.ReplaceAll(string(raw), "/Library/Frameworks/SDL2.framework", userSDL2)
				if updated != string(raw) {
					_ = os.WriteFile(pbxFile, []byte(updated), 0o644)
					logFn("info", fmt.Sprintf("Updated %s project.pbxproj SDL2.framework path -> %s", name, userSDL2))
				}
			}
		}
	}

	args := []string{
		"-project", projPath,
		"-scheme", name,
		"-configuration", "Release",
		"SYMROOT=" + symRoot,
		"FRAMEWORK_SEARCH_PATHS=" + fwSearch,
		"HEADER_SEARCH_PATHS=" + hdrSearch,
		"LIBRARY_SEARCH_PATHS=" + libSearch,
		"MACOSX_DEPLOYMENT_TARGET=12.0",
		"CODE_SIGN_IDENTITY=-",
		"CODE_SIGNING_REQUIRED=NO",
		"OTHER_CFLAGS=$(inherited) -DGL_SILENCE_DEPRECATION",
		"OTHER_CPLUSPLUSFLAGS=$(inherited) -DGL_SILENCE_DEPRECATION",
	}
	if cfg.CleanBuild {
		args = append(args, "clean", "build")
	} else {
		args = append(args, "build")
	}

	logFn("info", fmt.Sprintf("Building %s.app via xcodebuild...", name))
	if err := streamCommand(ctx, macDir, nil, "xcodebuild", args, logFn); err != nil {
		return model.BuildArtifact{}, err
	}

	builtApp := filepath.Join(symRoot, "Release", name+".app")
	if _, err := os.Stat(builtApp); err != nil {
		return model.BuildArtifact{}, fmt.Errorf("expected app bundle not found at %s", builtApp)
	}

	destApp := filepath.Join(cfg.OutputDir, name+".app")
	_ = os.RemoveAll(destApp)
	if out, err := exec.CommandContext(ctx, "ditto", builtApp, destApp).CombinedOutput(); err != nil {
		return model.BuildArtifact{}, fmt.Errorf("ditto failed: %v (%s)", err, string(out))
	}

	logFn("success", fmt.Sprintf("%s.app packaged -> %s", name, destApp))
	return model.BuildArtifact{
		Emulator: name,
		Name:     name + ".app",
		Path:     destApp,
		Size:     dirSize(destApp),
	}, nil
}
