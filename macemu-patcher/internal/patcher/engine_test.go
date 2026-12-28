package patcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DINKIssTyle/macemu-patcher/internal/model"
)

const sampleVideoSDL2 = `
#include "video.h"
#include "video_defs.h"
#include "video_blit.h"

static bool open_sdl_video(void) {
    if (!sdl_renderer) {
        // Create renderer
        sdl_renderer = SDL_CreateRenderer(sdl_window, -1, 0);
        if (!sdl_renderer) {
            return false;
        }
        SDL_RendererInfo info;
        SDL_GetRendererInfo(sdl_renderer, &info);
        printf("Using SDL_Renderer driver: %s\n", info.name);
    }
    return true;
}

static int present_sdl_video() {
    /* comment with fake SDL_RenderCopy(sdl_renderer, sdl_texture, NULL, NULL); */
    if (SDL_RenderCopy(sdl_renderer, sdl_texture, NULL, NULL) != 0) {
        printf("SDL_RenderCopy failed\n");
    }
    SDL_RenderPresent(sdl_renderer);
    return 0;
}

static int on_sdl_event_generated(void *userdata, SDL_Event *event) {
    switch (event->type) {
    case SDL_KEYUP: {
        SDL_Keysym const &ks = event->key.keysym;
        if (ks.sym == SDLK_ESCAPE) return 0;
        break;
    }
    }
    return 1;
}
`

const samplePrefsItems = `
prefs_desc common_prefs_items[] = {
	{"screen", TYPE_STRING, false, "video mode"},
	{NULL, TYPE_END, false, NULL} // End of list
};
`

const samplePrefsCpp = `
void LoadPrefs(FILE *f) {
	char line[256];
	while (fgets(line, sizeof(line), f)) {}
}
`

const sampleWindowsMakefileIn = `
LIBS = @LIBS@ -lws2_32 -lwsock32 -liphlpapi
SRCS = ../SDL/video_sdl.cpp ../SDL/video_sdl2.cpp ../SDL/video_sdl3.cpp \
    clip_windows.cpp
`

const samplePbxproj = `// !$*UTF8*$!
{
	objects = {
/* Begin PBXBuildFile section */
		AA1122334455667788990011 /* video_sdl2.cpp in Sources */ = {isa = PBXBuildFile; fileRef = BB1122334455667788990011 /* video_sdl2.cpp */; };
		CC1122334455667788990011 /* SDL2.framework in Frameworks */ = {isa = PBXBuildFile; fileRef = DD1122334455667788990011 /* SDL2.framework */; };
/* End PBXBuildFile section */
/* Begin PBXFileReference section */
		BB1122334455667788990011 /* video_sdl2.cpp */ = {isa = PBXFileReference; fileEncoding = 4; lastKnownFileType = sourcecode.cpp.cpp; name = video_sdl2.cpp; path = ../SDL/video_sdl2.cpp; sourceTree = "<group>"; };
/* End PBXFileReference section */
/* Begin PBXFrameworksBuildPhase section */
		EE1122334455667788990011 /* Frameworks */ = {
			isa = PBXFrameworksBuildPhase;
			files = (
				CC1122334455667788990011 /* SDL2.framework in Frameworks */,
			);
		};
/* End PBXFrameworksBuildPhase section */
/* Begin PBXGroup section */
		FF1122334455667788990011 /* SDL */ = {
			isa = PBXGroup;
			children = (
				BB1122334455667788990011 /* video_sdl2.cpp */,
			);
		};
/* End PBXGroup section */
/* Begin PBXSourcesBuildPhase section */
		112233445566778899001122 /* Sources */ = {
			isa = PBXSourcesBuildPhase;
			files = (
				AA1122334455667788990011 /* video_sdl2.cpp in Sources */,
			);
		};
/* End PBXSourcesBuildPhase section */
	};
}
`

const sampleConfigureAc = `
if [[ "x$WANT_SDL_VIDEO" = "xyes" ]]; then
  VIDEOSRCS="../SDL/video_sdl.cpp ../SDL/video_sdl2.cpp ../SDL/video_sdl3.cpp"
  CLIPSRCS="../dummy/clip_dummy.cpp"
fi
`

func writeFixture(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func setupFixtureRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFixture(t, dir, "BasiliskII/src/SDL/video_sdl2.cpp", sampleVideoSDL2)
	writeFixture(t, dir, "BasiliskII/src/prefs_items.cpp", samplePrefsItems)
	writeFixture(t, dir, "BasiliskII/src/prefs.cpp", samplePrefsCpp)
	writeFixture(t, dir, "BasiliskII/src/Unix/configure.ac", sampleConfigureAc)
	writeFixture(t, dir, "BasiliskII/src/Windows/Makefile.in", sampleWindowsMakefileIn)
	writeFixture(t, dir, "BasiliskII/src/MacOSX/BasiliskII.xcodeproj/project.pbxproj", samplePbxproj)
	writeFixture(t, dir, "SheepShaver/src/prefs_items.cpp", samplePrefsItems)
	writeFixture(t, dir, "SheepShaver/src/prefs.cpp", samplePrefsCpp)
	writeFixture(t, dir, "SheepShaver/src/Unix/configure.ac", sampleConfigureAc)
	writeFixture(t, dir, "SheepShaver/src/Windows/Makefile.in", sampleWindowsMakefileIn)
	writeFixture(t, dir, "SheepShaver/src/MacOSX/SheepShaver_Xcode8.xcodeproj/project.pbxproj", samplePbxproj)
	return dir
}

func TestMaskNonCodeAndFunctionScanner(t *testing.T) {
	span, ok := FindFunctionBody(sampleVideoSDL2, "present_sdl_video")
	if !ok {
		t.Fatal("expected to find present_sdl_video body")
	}
	body := sampleVideoSDL2[span.Start:span.End]
	if !strings.Contains(body, "SDL_RenderPresent") {
		t.Fatalf("unexpected body: %s", body)
	}
}

func TestEngineAllPlatformsApplyIdempotencyAndRollback(t *testing.T) {
	for _, targetOS := range []string{"linux", "windows", "darwin"} {
		t.Run(targetOS, func(t *testing.T) {
			repo := setupFixtureRepo(t)
			eng := NewEngine()
			opts := model.PatchOptions{
				RepoPath:           repo,
				TargetOS:           targetOS,
				EnableShader:       true,
				EnableBasiliskClip: targetOS != "darwin",
				EnableSheepClip:    targetOS == "linux",
				TargetBasiliskII:   true,
				TargetSheepShaver:  true,
			}

			// 1. Dry-run analyze
			rep, err := eng.Analyze(opts)
			if err != nil {
				t.Fatalf("Analyze failed: %v", err)
			}
			if rep.ConflictCount != 0 {
				t.Fatalf("expected 0 conflicts for %s, got %d (%s)", targetOS, rep.ConflictCount, rep.Summary)
			}
			if !rep.CanApply {
				t.Fatalf("expected CanApply=true for %s", targetOS)
			}

			// 2. Apply
			rep2, err := eng.Apply(opts)
			if err != nil {
				t.Fatalf("Apply failed: %v", err)
			}
			if !rep2.Applied {
				t.Fatalf("expected Applied=true")
			}

			// Verify video_sdl2.cpp skipped the comment fake SDL_RenderCopy and wrapped the real one
			sdlData, _ := os.ReadFile(filepath.Join(repo, "BasiliskII/src/SDL/video_sdl2.cpp"))
			sdlStr := string(sdlData)
			if !strings.Contains(sdlStr, `video_shader_render(sdl_texture`) {
				t.Fatalf("video_shader_render not injected")
			}
			if !strings.Contains(sdlStr, `video_shader_reload()`) {
				t.Fatalf("video_shader_reload not injected")
			}

			// Verify OS-specific build system injection
			switch targetOS {
			case "darwin":
				pbx, _ := os.ReadFile(filepath.Join(repo, "BasiliskII/src/MacOSX/BasiliskII.xcodeproj/project.pbxproj"))
				if !strings.Contains(string(pbx), "video_shader.cpp") || !strings.Contains(string(pbx), "OpenGL.framework") {
					t.Fatalf("pbxproj missing shader or OpenGL.framework")
				}
			case "windows":
				cfg, _ := os.ReadFile(filepath.Join(repo, "BasiliskII/src/Windows/Makefile.in"))
				if !strings.Contains(string(cfg), "-lopengl32") || !strings.Contains(string(cfg), "../SDL/clip_sdl.cpp") {
					t.Fatalf("Windows Makefile.in missing -lopengl32 or clip_sdl.cpp")
				}
			case "linux":
				cfg, _ := os.ReadFile(filepath.Join(repo, "BasiliskII/src/Unix/configure.ac"))
				if !strings.Contains(string(cfg), "-lGL") || !strings.Contains(string(cfg), "../SDL/clip_sdl.cpp") {
					t.Fatalf("Linux configure.ac missing -lGL or clip_sdl.cpp")
				}
				ssCfg, _ := os.ReadFile(filepath.Join(repo, "SheepShaver/src/Unix/configure.ac"))
				if !strings.Contains(string(ssCfg), "../SDL/clip_ss_sdl.cpp") {
					t.Fatalf("SheepShaver configure.ac missing clip_ss_sdl.cpp")
				}
			}

			// 3. Re-analyze -> must be fully idempotent (CanApply=false, ConflictCount=0)
			rep3, err := eng.Analyze(opts)
			if err != nil {
				t.Fatalf("Re-Analyze failed: %v", err)
			}
			if rep3.ConflictCount != 0 || rep3.CanApply {
				t.Fatalf("expected idempotent re-analyze (CanApply=false, Conflicts=0), got CanApply=%v Conflicts=%d", rep3.CanApply, rep3.ConflictCount)
			}

			// 4. Rollback
			restored, err := eng.Rollback(repo)
			if err != nil || restored == 0 {
				t.Fatalf("Rollback failed: restored=%d err=%v", restored, err)
			}
			sdlAfter, _ := os.ReadFile(filepath.Join(repo, "BasiliskII/src/SDL/video_sdl2.cpp"))
			if string(sdlAfter) != sampleVideoSDL2 {
				t.Fatalf("video_sdl2.cpp not restored cleanly after rollback")
			}
		})
	}
}

func TestLiveUpstreamMacemu(t *testing.T) {
	liveRepo := os.Getenv("MACEMU_LIVE_REPO")
	if liveRepo == "" {
		t.Skip("set MACEMU_LIVE_REPO to run live upstream anchor test")
	}
	eng := NewEngine()
	for _, targetOS := range []string{"darwin", "linux", "windows"} {
		t.Run(targetOS, func(t *testing.T) {
			opts := model.PatchOptions{
				RepoPath:           liveRepo,
				TargetOS:           targetOS,
				EnableShader:       true,
				EnableBasiliskClip: targetOS != "darwin",
				EnableSheepClip:    targetOS == "linux",
				TargetBasiliskII:   true,
				TargetSheepShaver:  true,
			}
			rep, err := eng.Analyze(opts)
			if err != nil {
				t.Fatalf("Analyze(%s) error: %v", targetOS, err)
			}
			t.Logf("[%s] %s", targetOS, rep.Summary)
			for _, f := range rep.Files {
				for _, r := range f.Rules {
					t.Logf("  %s | %-15s | %s (%s) — %s", f.FilePath, r.Status, r.RuleID, r.AnchorInfo, r.Message)
				}
			}
			if rep.ConflictCount > 0 {
				t.Fatalf("[%s] %d conflict(s) on live upstream macemu", targetOS, rep.ConflictCount)
			}
		})
	}
}
