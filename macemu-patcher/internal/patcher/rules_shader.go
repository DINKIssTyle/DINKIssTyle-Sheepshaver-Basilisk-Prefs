package patcher

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/DINKIssTyle/macemu-patcher/internal/model"
)

const shaderMarker = "[MACEMU-PATCHER:SHADER]"

// patchPrefsItemsShader inserts shader, shader_params, and key_shader_toggle
// before the {NULL, TYPE_END, ...} terminator in common_prefs_items[].
func patchPrefsItemsShader(content string) (string, model.MatchStatus, string, string) {
	if strings.Contains(content, `"shader"`) && strings.Contains(content, `"shader_params"`) && strings.Contains(content, `"key_shader_toggle"`) {
		return content, model.StatusAlreadyApplied, "Shader preference items already present", "common_prefs_items[]"
	}

	reTerminator := regexp.MustCompile(`(?m)^([ \t]*)\{\s*NULL\s*,\s*TYPE_END\b`)
	loc := reTerminator.FindStringSubmatchIndex(content)
	if loc == nil {
		return content, model.StatusConflict, "Could not locate {NULL, TYPE_END} terminator in prefs_items.cpp", ""
	}

	indent := content[loc[2]:loc[3]]
	insertion := fmt.Sprintf(
		"%s// %s\n"+
			"%s{\"shader\", TYPE_STRING, true, \"path to GLSL shader(s)\"},\n"+
			"%s{\"shader_params\", TYPE_STRING, false, \"shader parameters (key=value,...)\"},\n"+
			"%s{\"key_shader_toggle\", TYPE_STRING, false, \"hotkey to reload shaders (e.g. F6)\"},\n",
		indent, shaderMarker, indent, indent, indent,
	)

	out := content[:loc[0]] + insertion + content[loc[0]:]
	lineNo := lineNumber(content, loc[0])
	return out, model.StatusExact, "Added shader, shader_params, key_shader_toggle to common_prefs_items", fmt.Sprintf("line %d ({NULL, TYPE_END})", lineNo)
}

// patchPrefsBufferSize expands char line[256] to char line[4096] in prefs.cpp
// so long shader_params strings do not get truncated.
func patchPrefsBufferSize(content string) (string, model.MatchStatus, string, string) {
	if strings.Contains(content, "char line[4096]") {
		return content, model.StatusAlreadyApplied, "prefs.cpp line buffer already expanded to 4096", "char line[4096]"
	}

	reBuf := regexp.MustCompile(`char\s+line\s*\[\s*256\s*\]\s*;`)
	loc := reBuf.FindStringIndex(content)
	if loc == nil {
		// Check if upstream already increased it to >= 1024
		reLarger := regexp.MustCompile(`char\s+line\s*\[\s*(\d+)\s*\]\s*;`)
		if m := reLarger.FindStringSubmatchIndex(content); m != nil {
			out := content[:m[0]] + "char line[4096]; // " + shaderMarker + content[m[1]:]
			return out, model.StatusFuzzy, "Expanded non-256 line buffer to 4096", fmt.Sprintf("line %d", lineNumber(content, m[0]))
		}
		return content, model.StatusConflict, "Could not locate char line[256]; buffer in prefs.cpp", ""
	}

	out := content[:loc[0]] + "char line[4096]; // " + shaderMarker + content[loc[1]:]
	return out, model.StatusExact, "Expanded prefs.cpp line buffer (256 -> 4096)", fmt.Sprintf("line %d", lineNumber(content, loc[0]))
}

// patchVideoSDL2Include adds #include "video_shader.h" in video_sdl2.cpp.
func patchVideoSDL2Include(content string) (string, model.MatchStatus, string, string) {
	if strings.Contains(content, `#include "video_shader.h"`) {
		return content, model.StatusAlreadyApplied, "video_shader.h already included", `#include "video_shader.h"`
	}

	anchors := []string{`#include "video_defs.h"`, `#include "video_blit.h"`, `#include "video.h"`}
	for i, anchor := range anchors {
		idx := strings.Index(content, anchor)
		if idx >= 0 {
			end := lineEnd(content, idx)
			out := content[:end] + "#include \"video_shader.h\" // " + shaderMarker + "\n" + content[end:]
			st := model.StatusExact
			if i > 0 {
				st = model.StatusFuzzy
			}
			return out, st, "Inserted #include \"video_shader.h\"", fmt.Sprintf("after %s (line %d)", anchor, lineNumber(content, idx))
		}
	}
	return content, model.StatusConflict, "Could not find video header include anchor in video_sdl2.cpp", ""
}

// patchVideoSDL2RendererHint forces OpenGL SDL2 renderer when a shader is configured
// and initializes the shader system right after renderer creation.
func patchVideoSDL2RendererHint(content string) (string, model.MatchStatus, string, string) {
	hasHint := strings.Contains(content, `SDL_HINT_RENDER_DRIVER`) && strings.Contains(content, `"opengl"`)
	hasInit := strings.Contains(content, `video_shader_init()`)
	if hasHint && hasInit {
		return content, model.StatusAlreadyApplied, "OpenGL renderer hint and video_shader_init() already present", "SDL_CreateRenderer"
	}

	masked := maskNonCode(content)
	reCreate := regexp.MustCompile(`sdl_renderer\s*=\s*SDL_CreateRenderer\s*\(`)
	loc := reCreate.FindStringIndex(masked)
	if loc == nil {
		// Fallback: any SDL_CreateRenderer( call
		reFallback := regexp.MustCompile(`SDL_CreateRenderer\s*\(`)
		loc = reFallback.FindStringIndex(masked)
		if loc == nil {
			return content, model.StatusConflict, "Could not locate SDL_CreateRenderer() call in video_sdl2.cpp", ""
		}
	}

	out := content
	anchorLine := lineNumber(content, loc[0])

	// 1. Insert video_shader_init() after renderer creation & error-check block
	if !hasInit {
		// Look forward for either SDL_GetRendererInfo(...) or the end of the `if (!sdl_renderer) { ... }` check
		searchStart := lineEnd(out, loc[0])
		searchWindowEnd := minInt(len(out), searchStart+1500)
		window := maskNonCode(out[searchStart:searchWindowEnd])

		insertPos := -1
		if infoIdx := strings.Index(window, "SDL_GetRendererInfo"); infoIdx >= 0 {
			// Find the printf or statement after SDL_GetRendererInfo
			afterInfo := searchStart + infoIdx
			// Advance past the next semicolon or newline
			semi := strings.IndexByte(out[afterInfo:searchWindowEnd], '\n')
			if semi >= 0 {
				insertPos = afterInfo + semi + 1
				// If next non-empty line is printf("Using SDL_Renderer..."), go after it
				nextLineEnd := lineEnd(out, insertPos)
				if strings.Contains(out[insertPos:nextLineEnd], "printf") {
					insertPos = nextLineEnd
				}
			}
		}

		if insertPos < 0 {
			// Insert right after the `if (!sdl_renderer)` block
			reErrIf := regexp.MustCompile(`if\s*\(\s*!\s*sdl_renderer\s*\)`)
			if m := reErrIf.FindStringIndex(window); m != nil {
				braceIdx := strings.IndexByte(window[m[1]:], '{')
				if braceIdx >= 0 && braceIdx < 40 {
					endBrace := findMatchingBrace(window, m[1]+braceIdx)
					if endBrace > 0 {
						insertPos = lineEnd(out, searchStart+endBrace)
					}
				} else {
					insertPos = lineEnd(out, searchStart+m[1])
					// single-line body on next line
					insertPos = lineEnd(out, insertPos)
				}
			}
		}

		if insertPos < 0 {
			insertPos = searchStart
		}

		indent := lineIndent(out, loc[0])
		initSnippet := fmt.Sprintf("%svideo_shader_init(); // %s\n", indent, shaderMarker)
		out = out[:insertPos] + initSnippet + out[insertPos:]
	}

	// 2. Insert SDL_SetHint(SDL_HINT_RENDER_DRIVER, "opengl") before SDL_CreateRenderer
	if !hasHint {
		// Re-locate SDL_CreateRenderer in out (positions before insertPos are unchanged)
		stmtStart := lineStart(out, loc[0])
		indent := lineIndent(out, loc[0])
		hintSnippet := fmt.Sprintf(
			"%s// %s Force OpenGL renderer when GLSL shader is configured\n"+
				"%sconst char *shader_pref = PrefsFindString(\"shader\");\n"+
				"%sif (shader_pref && *shader_pref) {\n"+
				"%s\tSDL_SetHint(SDL_HINT_RENDER_DRIVER, \"opengl\");\n"+
				"%s}\n",
			indent, shaderMarker, indent, indent, indent, indent,
		)
		out = out[:stmtStart] + hintSnippet + out[stmtStart:]
	}

	return out, model.StatusExact, "Injected OpenGL renderer hint and video_shader_init()", fmt.Sprintf("SDL_CreateRenderer (line %d)", anchorLine)
}

// patchVideoSDL2Present wraps SDL_RenderCopy(sdl_renderer, sdl_texture, ...)
// inside present_sdl_video() with video_shader_is_enabled() / video_shader_render().
func patchVideoSDL2Present(content string) (string, model.MatchStatus, string, string) {
	if strings.Contains(content, "video_shader_render(") {
		return content, model.StatusAlreadyApplied, "video_shader_render() already integrated", "present_sdl_video"
	}

	span, ok := FindFunctionBody(content, "present_sdl_video")
	searchStart, searchEnd := 0, len(content)
	status := model.StatusExact
	scopeName := "present_sdl_video()"
	if ok {
		searchStart, searchEnd = span.Start, span.End
	} else {
		status = model.StatusFuzzy
		scopeName = "global fallback"
	}

	sub := content[searchStart:searchEnd]
	maskedSub := maskNonCode(sub)

	reRenderCopy := regexp.MustCompile(`SDL_RenderCopy\s*\(\s*sdl_renderer\s*,\s*sdl_texture\b`)
	rcLoc := reRenderCopy.FindStringIndex(maskedSub)
	if rcLoc == nil {
		return content, model.StatusConflict, "Could not locate SDL_RenderCopy(sdl_renderer, sdl_texture, ...) in video_sdl2.cpp", ""
	}

	// Determine whether SDL_RenderCopy is inside an `if (SDL_RenderCopy(...) != 0) { ... }` statement
	absRC := searchStart + rcLoc[0]
	stmtLineStart := lineStart(content, absRC)
	indent := lineIndent(content, absRC)
	prefixOnLine := strings.TrimSpace(content[stmtLineStart:absRC])

	var blockStart, blockEnd int
	if strings.HasPrefix(prefixOnLine, "if") {
		blockStart = stmtLineStart
		// Find matching ')' of `if (...)`
		fullMasked := maskNonCode(content)
		openParen := strings.IndexByte(fullMasked[stmtLineStart:], '(')
		if openParen < 0 {
			return content, model.StatusConflict, "Malformed if-statement around SDL_RenderCopy", ""
		}
		closeParen := findMatchingParen(fullMasked, stmtLineStart+openParen)
		if closeParen < 0 {
			return content, model.StatusConflict, "Unclosed if-statement around SDL_RenderCopy", ""
		}
		pos := closeParen + 1
		for pos < len(fullMasked) && (fullMasked[pos] == ' ' || fullMasked[pos] == '\t' || fullMasked[pos] == '\r' || fullMasked[pos] == '\n') {
			pos++
		}
		if pos < len(fullMasked) && fullMasked[pos] == '{' {
			endBrace := findMatchingBrace(fullMasked, pos)
			if endBrace < 0 {
				return content, model.StatusConflict, "Unclosed brace block for SDL_RenderCopy error check", ""
			}
			blockEnd = lineEnd(content, endBrace)
		} else {
			// Single statement body
			semi := strings.IndexByte(fullMasked[pos:], ';')
			if semi < 0 {
				return content, model.StatusConflict, "Could not find end of SDL_RenderCopy statement", ""
			}
			blockEnd = lineEnd(content, pos+semi)
		}
	} else {
		blockStart = stmtLineStart
		fullMasked := maskNonCode(content)
		semi := strings.IndexByte(fullMasked[absRC:], ';')
		if semi < 0 {
			return content, model.StatusConflict, "Could not find semicolon ending SDL_RenderCopy", ""
		}
		blockEnd = lineEnd(content, absRC+semi)
	}

	originalBlock := strings.TrimRight(content[blockStart:blockEnd], "\n")
	// Indent original block by one extra tab
	var indentedOrig strings.Builder
	for _, l := range strings.Split(originalBlock, "\n") {
		if strings.TrimSpace(l) == "" {
			indentedOrig.WriteString("\n")
		} else {
			indentedOrig.WriteString("\t" + l + "\n")
		}
	}

	replacement := fmt.Sprintf(
		"%s// %s\n"+
			"%sif (video_shader_is_enabled()) {\n"+
			"%s\tvideo_shader_render(sdl_texture, sdl_update_video_rect.w, sdl_update_video_rect.h, sdl_window);\n"+
			"%s} else {\n"+
			"%s"+
			"%s}\n",
		indent, shaderMarker,
		indent,
		indent,
		indent,
		indentedOrig.String(),
		indent,
	)

	out := content[:blockStart] + replacement + content[blockEnd:]
	return out, status, "Wrapped SDL_RenderCopy with video_shader_render()", fmt.Sprintf("%s line %d", scopeName, lineNumber(content, blockStart))
}

// patchVideoSDL2Hotkey injects the shader reload hotkey (default F6) into case SDL_KEYUP.
func patchVideoSDL2Hotkey(content string) (string, model.MatchStatus, string, string) {
	if strings.Contains(content, "video_shader_reload()") {
		return content, model.StatusAlreadyApplied, "Shader reload hotkey already present", "SDL_KEYUP"
	}

	masked := maskNonCode(content)
	reKeyUp := regexp.MustCompile(`case\s+SDL_KEYUP\s*:`)
	loc := reKeyUp.FindStringIndex(masked)
	if loc == nil {
		return content, model.StatusConflict, "Could not locate `case SDL_KEYUP:` in video_sdl2.cpp", ""
	}

	// Find `keysym` declaration right after `case SDL_KEYUP:`
	afterKeyUp := loc[1]
	windowEnd := minInt(len(content), afterKeyUp+400)
	reKeysym := regexp.MustCompile(`(?m)^[^\n]*keysym[^\n]*\n`)
	ksLoc := reKeysym.FindStringIndex(content[afterKeyUp:windowEnd])
	if ksLoc == nil {
		return content, model.StatusConflict, "Could not locate keysym binding inside case SDL_KEYUP", ""
	}

	insertPos := afterKeyUp + ksLoc[1]
	ksLine := content[afterKeyUp+ksLoc[0] : afterKeyUp+ksLoc[1]]
	indent := lineIndent(content, afterKeyUp+ksLoc[0])

	// Detect variable name (usually `ks`)
	ksVar := "event->key.keysym"
	if strings.Contains(ksLine, " ks ") || strings.Contains(ksLine, "&ks") || strings.Contains(ksLine, "& ks") {
		ksVar = "ks"
	}

	snippet := fmt.Sprintf(
		"%s// %s Shader reload hotkey (default: F6)\n"+
			"%s{\n"+
			"%s\tconst char *key_name = PrefsFindString(\"key_shader_toggle\");\n"+
			"%s\tSDL_Keycode shader_key = SDLK_F6;\n"+
			"%s\tif (key_name && *key_name) {\n"+
			"%s\t\tSDL_Keycode k = SDL_GetKeyFromName(key_name);\n"+
			"%s\t\tif (k != SDLK_UNKNOWN) shader_key = k;\n"+
			"%s\t}\n"+
			"%s\tif (%s.sym == shader_key) {\n"+
			"%s\t\tvideo_shader_reload();\n"+
			"%s\t\treturn EVENT_DROP_FROM_QUEUE;\n"+
			"%s\t}\n"+
			"%s}\n",
		indent, shaderMarker,
		indent, indent, indent, indent, indent, indent, indent,
		indent, ksVar, indent, indent, indent, indent,
	)

	out := content[:insertPos] + snippet + content[insertPos:]
	return out, model.StatusExact, "Added shader reload hotkey handler in SDL_KEYUP", fmt.Sprintf("case SDL_KEYUP (line %d)", lineNumber(content, loc[0]))
}

// patchConfigureAcShader adds ../SDL/video_shader.cpp to VIDEOSRCS and links OpenGL
// (-lGL on Linux, -lopengl32 on Windows).
func patchConfigureAcShader(content, targetOS string) (string, model.MatchStatus, string, string) {
	glFlag := "-lGL"
	if targetOS == "windows" {
		glFlag = "-lopengl32"
	}

	hasSrc := strings.Contains(content, "video_shader.cpp")
	hasGL := strings.Contains(content, glFlag)
	if hasSrc && hasGL {
		return content, model.StatusAlreadyApplied, fmt.Sprintf("configure.ac already builds video_shader.cpp with %s", glFlag), "VIDEOSRCS"
	}

	reVideoSrcs := regexp.MustCompile(`(?m)^([ \t]*VIDEOSRCS="[^"]*video_sdl2\.cpp[^"]*)"`)
	loc := reVideoSrcs.FindStringSubmatchIndex(content)
	if loc == nil {
		return content, model.StatusConflict, "Could not locate VIDEOSRCS containing video_sdl2.cpp in configure.ac", ""
	}

	out := content
	lineNo := lineNumber(content, loc[0])
	if !hasSrc {
		// Insert ../SDL/video_shader.cpp before closing quote
		quotePos := loc[1] - 1
		out = out[:quotePos] + " ../SDL/video_shader.cpp" + out[quotePos:]
	}

	if !hasGL {
		// Re-locate the VIDEOSRCS line end and append LIBS="$LIBS <glFlag>"
		reAfter := regexp.MustCompile(`(?m)^([ \t]*)VIDEOSRCS="[^"]*video_shader\.cpp[^"]*"\n`)
		m := reAfter.FindStringSubmatchIndex(out)
		if m != nil {
			indent := out[m[2]:m[3]]
			var glSnippet string
			if targetOS == "windows" {
				glSnippet = fmt.Sprintf("%sLIBS=\"$LIBS -lopengl32\" # %s\n", indent, shaderMarker)
			} else {
				glSnippet = fmt.Sprintf("%scase \"$target_os\" in\n%slinux*) LIBS=\"$LIBS -lGL\" ;; # %s\n%sesac\n", indent, indent, shaderMarker, indent)
			}
			out = out[:m[1]] + glSnippet + out[m[1]:]
		}
	}

	return out, model.StatusExact, fmt.Sprintf("Added video_shader.cpp and %s to configure.ac", glFlag), fmt.Sprintf("VIDEOSRCS (line %d)", lineNo)
}

// patchWindowsMakefileShader adds ../SDL/video_shader.cpp to SRCS and -lopengl32 to LIBS
// in BasiliskII/src/Windows/Makefile.in and SheepShaver/src/Windows/Makefile.in.
func patchWindowsMakefileShader(content string) (string, model.MatchStatus, string, string) {
	hasSrc := strings.Contains(content, "video_shader.cpp")
	hasGL := strings.Contains(content, "-lopengl32")
	if hasSrc && hasGL {
		return content, model.StatusAlreadyApplied, "Windows Makefile.in already builds video_shader.cpp with -lopengl32", "Makefile.in"
	}

	out := content
	var anchors []string

	if !hasSrc {
		reVideo := regexp.MustCompile(`\.\./SDL/video_sdl2\.cpp`)
		loc := reVideo.FindStringIndex(out)
		if loc == nil {
			return content, model.StatusConflict, "Could not locate ../SDL/video_sdl2.cpp in Windows Makefile.in", ""
		}
		out = out[:loc[1]] + " ../SDL/video_shader.cpp" + out[loc[1]:]
		anchors = append(anchors, fmt.Sprintf("SRCS (line %d)", lineNumber(content, loc[0])))
	}

	if !hasGL {
		reLibs := regexp.MustCompile(`(?m)^LIBS\s*=\s*[^\r\n]+`)
		loc := reLibs.FindStringIndex(out)
		if loc == nil {
			return content, model.StatusConflict, "Could not locate LIBS = ... in Windows Makefile.in", ""
		}
		out = out[:loc[1]] + " -lopengl32" + out[loc[1]:]
		anchors = append(anchors, fmt.Sprintf("LIBS (line %d)", lineNumber(content, loc[0])))
	}

	return out, model.StatusExact, "Added ../SDL/video_shader.cpp and -lopengl32 to Windows Makefile.in", strings.Join(anchors, ", ")
}
