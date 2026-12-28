package patcher

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"

	"github.com/DINKIssTyle/macemu-patcher/internal/model"
)

// deterministicXcodeID creates a 24-char uppercase hex UUID for pbxproj entries.
func deterministicXcodeID(seed string) string {
	sum := sha256.Sum256([]byte("macemu-patcher:" + seed))
	return strings.ToUpper(hex.EncodeToString(sum[:12]))
}

// patchXcodeProjectShader actively injects video_shader.cpp, video_shader.h,
// and OpenGL.framework into a macemu Xcode project.pbxproj file.
func patchXcodeProjectShader(content, emulator string) (string, model.MatchStatus, string, string) {
	hasShaderCpp := strings.Contains(content, "video_shader.cpp")
	hasOpenGL := strings.Contains(content, "OpenGL.framework")
	if hasShaderCpp && hasOpenGL {
		return content, model.StatusAlreadyApplied, "Xcode project already includes video_shader.cpp and OpenGL.framework", "PBXSourcesBuildPhase"
	}

	// Locate video_sdl2.cpp or video_sdl.cpp PBXFileReference to mirror its path prefix
	reSDLFileRef := regexp.MustCompile(`(?m)^([ \t]*)([0-9A-F]{24})\s*/\*\s*(video_sdl2?\.cpp)\s*\*/\s*=\s*\{[^}]*path\s*=\s*([^;]+);`)
	sdlRefMatch := reSDLFileRef.FindStringSubmatch(content)
	if sdlRefMatch == nil {
		return content, model.StatusConflict, "Could not locate video_sdl2.cpp / video_sdl.cpp PBXFileReference in project.pbxproj", ""
	}
	indent := sdlRefMatch[1]
	sdlRefID := sdlRefMatch[2]
	sdlFileName := sdlRefMatch[3]
	sdlPath := strings.Trim(strings.TrimSpace(sdlRefMatch[4]), `"`)
	shaderCppPath := strings.Replace(sdlPath, sdlFileName, "video_shader.cpp", 1)
	shaderHPath := strings.Replace(sdlPath, sdlFileName, "video_shader.h", 1)

	shaderCppFileID := deterministicXcodeID(emulator + ":file:video_shader.cpp")
	shaderHFileID := deterministicXcodeID(emulator + ":file:video_shader.h")
	shaderCppBuildID := deterministicXcodeID(emulator + ":build:video_shader.cpp")
	openGLFileID := deterministicXcodeID(emulator + ":file:OpenGL.framework")
	openGLBuildID := deterministicXcodeID(emulator + ":build:OpenGL.framework")

	out := content
	var anchors []string

	// 1. Inject PBXFileReference entries right after video_sdl(2).cpp file reference
	if !hasShaderCpp {
		reLine := regexp.MustCompile(`(?m)^[ \t]*` + sdlRefID + `\s*/\*\s*` + regexp.QuoteMeta(sdlFileName) + `\s*\*/\s*=\s*\{[^\n]*\n`)
		loc := reLine.FindStringIndex(out)
		if loc == nil {
			return content, model.StatusConflict, "Could not find PBXFileReference line for " + sdlFileName, ""
		}
		insert := fmt.Sprintf(
			"%s%s /* video_shader.cpp */ = {isa = PBXFileReference; fileEncoding = 4; lastKnownFileType = sourcecode.cpp.cpp; name = video_shader.cpp; path = %q; sourceTree = \"<group>\"; };\n"+
				"%s%s /* video_shader.h */ = {isa = PBXFileReference; fileEncoding = 4; lastKnownFileType = sourcecode.c.h; name = video_shader.h; path = %q; sourceTree = \"<group>\"; };\n",
			indent, shaderCppFileID, shaderCppPath,
			indent, shaderHFileID, shaderHPath,
		)
		out = out[:loc[1]] + insert + out[loc[1]:]
		anchors = append(anchors, fmt.Sprintf("PBXFileReference(%s)", sdlFileName))
	}

	// 2. Inject PBXBuildFile entry for video_shader.cpp right after video_sdl(2).cpp PBXBuildFile
	if !hasShaderCpp {
		reBuild := regexp.MustCompile(`(?m)^([ \t]*)([0-9A-F]{24})\s*/\*\s*` + regexp.QuoteMeta(sdlFileName) + ` in Sources\s*\*/\s*=\s*\{[^\n]*\n`)
		m := reBuild.FindStringSubmatchIndex(out)
		if m == nil {
			return content, model.StatusConflict, "Could not find " + sdlFileName + " PBXBuildFile entry", ""
		}
		bIndent := out[m[2]:m[3]]
		sdlBuildID := out[m[4]:m[5]]
		insert := fmt.Sprintf(
			"%s%s /* video_shader.cpp in Sources */ = {isa = PBXBuildFile; fileRef = %s /* video_shader.cpp */; };\n",
			bIndent, shaderCppBuildID, shaderCppFileID,
		)
		out = out[:m[1]] + insert + out[m[1]:]

		// 3. Inject into every PBXSourcesBuildPhase that references sdlBuildID
		rePhaseRef := regexp.MustCompile(`(?m)^([ \t]*)` + sdlBuildID + `\s*/\*\s*` + regexp.QuoteMeta(sdlFileName) + ` in Sources\s*\*/,\n`)
		out = rePhaseRef.ReplaceAllString(out, "${0}${1}"+shaderCppBuildID+" /* video_shader.cpp in Sources */,\n")
		anchors = append(anchors, "PBXSourcesBuildPhase")

		// 4. Inject into PBXGroup children right after sdlRefID
		reGroupRef := regexp.MustCompile(`(?m)^([ \t]*)` + sdlRefID + `\s*/\*\s*` + regexp.QuoteMeta(sdlFileName) + `\s*\*/,\n`)
		out = reGroupRef.ReplaceAllString(out, "${0}${1}"+shaderCppFileID+" /* video_shader.cpp */,\n${1}"+shaderHFileID+" /* video_shader.h */,\n")
	}

	// 5. Inject OpenGL.framework if not already present
	if !hasOpenGL {
		// Add PBXFileReference in Begin PBXFileReference section
		reFileSec := regexp.MustCompile(`(?m)/\* Begin PBXFileReference section \*/\n`)
		if loc := reFileSec.FindStringIndex(out); loc != nil {
			entry := fmt.Sprintf("\t\t%s /* OpenGL.framework */ = {isa = PBXFileReference; lastKnownFileType = wrapper.framework; name = OpenGL.framework; path = System/Library/Frameworks/OpenGL.framework; sourceTree = SDKROOT; };\n", openGLFileID)
			out = out[:loc[1]] + entry + out[loc[1]:]
		}
		// Add PBXBuildFile in Begin PBXBuildFile section
		reBuildSec := regexp.MustCompile(`(?m)/\* Begin PBXBuildFile section \*/\n`)
		if loc := reBuildSec.FindStringIndex(out); loc != nil {
			entry := fmt.Sprintf("\t\t%s /* OpenGL.framework in Frameworks */ = {isa = PBXBuildFile; fileRef = %s /* OpenGL.framework */; };\n", openGLBuildID, openGLFileID)
			out = out[:loc[1]] + entry + out[loc[1]:]
		}
		// Add to PBXFrameworksBuildPhase right after SDL2.framework or Cocoa.framework
		reFwRef := regexp.MustCompile(`(?m)^([ \t]*)([0-9A-F]{24})\s*/\*\s*(?:SDL2|Cocoa|Carbon)\.framework in Frameworks\s*\*/,\n`)
		if loc := reFwRef.FindStringSubmatchIndex(out); loc != nil {
			fwIndent := out[loc[2]:loc[3]]
			entry := fmt.Sprintf("%s%s /* OpenGL.framework in Frameworks */,\n", fwIndent, openGLBuildID)
			out = out[:loc[1]] + entry + out[loc[1]:]
			anchors = append(anchors, "PBXFrameworksBuildPhase")
		} else {
			return content, model.StatusConflict, "Could not locate PBXFrameworksBuildPhase anchor (SDL2/Cocoa/Carbon.framework)", ""
		}
	}

	return out, model.StatusExact, "Injected video_shader.cpp/h and OpenGL.framework into Xcode project", strings.Join(anchors, ", ")
}
