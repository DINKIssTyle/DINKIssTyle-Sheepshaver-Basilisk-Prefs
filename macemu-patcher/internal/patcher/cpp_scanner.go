package patcher

import (
	"regexp"
	"strings"
)

// Span represents a byte range [Start, End) in source text.
type Span struct {
	Start int
	End   int
}

// maskNonCode replaces C/C++ comments and string/char literals with spaces
// (preserving newlines and exact byte length) so structural searches never
// match inside comments or strings.
func maskNonCode(src string) string {
	b := []byte(src)
	n := len(b)
	i := 0
	for i < n {
		// Line comment //
		if b[i] == '/' && i+1 < n && b[i+1] == '/' {
			b[i] = ' '
			b[i+1] = ' '
			i += 2
			for i < n && b[i] != '\n' {
				b[i] = ' '
				i++
			}
			continue
		}
		// Block comment /* ... */
		if b[i] == '/' && i+1 < n && b[i+1] == '*' {
			b[i] = ' '
			b[i+1] = ' '
			i += 2
			for i < n {
				if b[i] == '*' && i+1 < n && b[i+1] == '/' {
					b[i] = ' '
					b[i+1] = ' '
					i += 2
					break
				}
				if b[i] != '\n' {
					b[i] = ' '
				}
				i++
			}
			continue
		}
		// Double-quoted string literal
		if b[i] == '"' {
			b[i] = ' '
			i++
			for i < n {
				if b[i] == '\\' && i+1 < n {
					b[i] = ' '
					if b[i+1] != '\n' {
						b[i+1] = ' '
					}
					i += 2
					continue
				}
				if b[i] == '"' {
					b[i] = ' '
					i++
					break
				}
				if b[i] != '\n' {
					b[i] = ' '
				}
				i++
			}
			continue
		}
		// Single-quoted char literal
		if b[i] == '\'' {
			b[i] = ' '
			i++
			for i < n {
				if b[i] == '\\' && i+1 < n {
					b[i] = ' '
					if b[i+1] != '\n' {
						b[i+1] = ' '
					}
					i += 2
					continue
				}
				if b[i] == '\'' {
					b[i] = ' '
					i++
					break
				}
				if b[i] != '\n' {
					b[i] = ' '
				}
				i++
			}
			continue
		}
		i++
	}
	return string(b)
}

// findMatchingBrace returns the index of the '}' matching the '{' at openIdx
// using pre-masked code. Returns -1 if not found.
func findMatchingBrace(masked string, openIdx int) int {
	if openIdx < 0 || openIdx >= len(masked) || masked[openIdx] != '{' {
		return -1
	}
	depth := 0
	for i := openIdx; i < len(masked); i++ {
		if masked[i] == '{' {
			depth++
		} else if masked[i] == '}' {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// findMatchingParen returns the index of the ')' matching the '(' at openIdx.
func findMatchingParen(masked string, openIdx int) int {
	if openIdx < 0 || openIdx >= len(masked) || masked[openIdx] != '(' {
		return -1
	}
	depth := 0
	for i := openIdx; i < len(masked); i++ {
		if masked[i] == '(' {
			depth++
		} else if masked[i] == ')' {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// FindFunctionBody locates a C/C++ function definition by name and returns
// the Span of its '{ ... }' body (inclusive of braces).
func FindFunctionBody(src, funcName string) (Span, bool) {
	masked := maskNonCode(src)
	pattern := regexp.MustCompile(`\b` + regexp.QuoteMeta(funcName) + `\s*\(`)
	matches := pattern.FindAllStringIndex(masked, -1)
	for _, m := range matches {
		openParen := strings.IndexByte(masked[m[0]:], '(')
		if openParen < 0 {
			continue
		}
		closeParen := findMatchingParen(masked, m[0]+openParen)
		if closeParen < 0 {
			continue
		}
		// Skip whitespace and optional const/noexcept qualifiers before '{'
		pos := closeParen + 1
		for pos < len(masked) && (masked[pos] == ' ' || masked[pos] == '\t' || masked[pos] == '\r' || masked[pos] == '\n') {
			pos++
		}
		if pos < len(masked) && masked[pos] == '{' {
			endBrace := findMatchingBrace(masked, pos)
			if endBrace > pos {
				return Span{Start: pos, End: endBrace + 1}, true
			}
		}
	}
	return Span{}, false
}

// lineStart returns the byte index of the start of the line containing pos.
func lineStart(src string, pos int) int {
	for pos > 0 && src[pos-1] != '\n' {
		pos--
	}
	return pos
}

// lineEnd returns the byte index just after the newline of the line containing pos.
func lineEnd(src string, pos int) int {
	for pos < len(src) && src[pos] != '\n' {
		pos++
	}
	if pos < len(src) && src[pos] == '\n' {
		pos++
	}
	return pos
}

// lineIndent returns the leading whitespace of the line containing pos.
func lineIndent(src string, pos int) string {
	s := lineStart(src, pos)
	e := s
	for e < len(src) && (src[e] == ' ' || src[e] == '\t') {
		e++
	}
	return src[s:e]
}

// lineNumber returns the 1-based line number of byte offset pos.
func lineNumber(src string, pos int) int {
	if pos < 0 {
		return 1
	}
	if pos > len(src) {
		pos = len(src)
	}
	return strings.Count(src[:pos], "\n") + 1
}
