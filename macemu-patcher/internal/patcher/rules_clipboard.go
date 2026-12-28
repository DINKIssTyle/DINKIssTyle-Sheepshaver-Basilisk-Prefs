package patcher

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/DINKIssTyle/macemu-patcher/internal/model"
)

// patchConfigureAcClipboard replaces clip_dummy.cpp / clip_unix.cpp / clip_windows.cpp
// with ../SDL/<clipFile> in configure.ac.
func patchConfigureAcClipboard(content, clipFile, targetOS string) (string, model.MatchStatus, string, string) {
	targetSrc := "../SDL/" + clipFile
	if strings.Contains(content, targetSrc) {
		return content, model.StatusAlreadyApplied, fmt.Sprintf("configure.ac already uses %s", targetSrc), targetSrc
	}

	var reClip *regexp.Regexp
	if targetOS == "windows" {
		reClip = regexp.MustCompile(`(?:\.\./dummy/clip_dummy\.cpp|clip_windows\.cpp)`)
	} else {
		reClip = regexp.MustCompile(`(?:\.\./dummy/clip_dummy\.cpp|\.\./Unix/clip_unix\.cpp|clip_unix\.cpp)`)
	}

	loc := reClip.FindStringIndex(content)
	if loc == nil {
		return content, model.StatusConflict, "Could not locate clip_dummy.cpp / clip_unix.cpp / clip_windows.cpp in configure.ac", ""
	}

	out := reClip.ReplaceAllString(content, targetSrc)
	lineNo := lineNumber(content, loc[0])
	return out, model.StatusExact, fmt.Sprintf("Switched clipboard source to %s in configure.ac", targetSrc), fmt.Sprintf("line %d", lineNo)
}
