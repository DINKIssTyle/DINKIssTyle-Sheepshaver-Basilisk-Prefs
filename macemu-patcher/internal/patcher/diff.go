package patcher

import (
	"fmt"
	"strings"
)

type diffOp struct {
	kind byte // ' ', '-', '+'
	text string
}

// GenerateUnifiedDiff creates a readable unified diff between oldText and newText.
func GenerateUnifiedDiff(filePath, oldText, newText string) string {
	if oldText == newText {
		return ""
	}
	oldLines := splitLines(oldText)
	newLines := splitLines(newText)

	ops := computeLineDiff(oldLines, newLines)

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("--- a/%s\n", filePath))
	sb.WriteString(fmt.Sprintf("+++ b/%s\n", filePath))

	const ctx = 3
	// Find changed op indices
	var changed []int
	for i, op := range ops {
		if op.kind != ' ' {
			changed = append(changed, i)
		}
	}
	if len(changed) == 0 {
		return ""
	}

	// Group into hunks with context
	type hunkRange struct{ start, end int }
	var hunks []hunkRange
	cur := hunkRange{
		start: maxInt(0, changed[0]-ctx),
		end:   minInt(len(ops), changed[0]+ctx+1),
	}
	for _, idx := range changed[1:] {
		s := maxInt(0, idx-ctx)
		e := minInt(len(ops), idx+ctx+1)
		if s <= cur.end {
			cur.end = maxInt(cur.end, e)
		} else {
			hunks = append(hunks, cur)
			cur = hunkRange{start: s, end: e}
		}
	}
	hunks = append(hunks, cur)

	// Precompute line numbers at each op
	oldNum := make([]int, len(ops)+1)
	newNum := make([]int, len(ops)+1)
	on, nn := 1, 1
	for i, op := range ops {
		oldNum[i] = on
		newNum[i] = nn
		if op.kind == ' ' || op.kind == '-' {
			on++
		}
		if op.kind == ' ' || op.kind == '+' {
			nn++
		}
	}
	oldNum[len(ops)] = on
	newNum[len(ops)] = nn

	for _, h := range hunks {
		oCount, nCount := 0, 0
		for i := h.start; i < h.end; i++ {
			if ops[i].kind == ' ' || ops[i].kind == '-' {
				oCount++
			}
			if ops[i].kind == ' ' || ops[i].kind == '+' {
				nCount++
			}
		}
		sb.WriteString(fmt.Sprintf("@@ -%d,%d +%d,%d @@\n", oldNum[h.start], oCount, newNum[h.start], nCount))
		for i := h.start; i < h.end; i++ {
			sb.WriteByte(ops[i].kind)
			sb.WriteString(ops[i].text)
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// computeLineDiff trims common prefix/suffix and runs LCS on the middle window.
func computeLineDiff(a, b []string) []diffOp {
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}

	var ops []diffOp
	for i := 0; i < prefix; i++ {
		ops = append(ops, diffOp{' ', a[i]})
	}

	am := a[prefix : len(a)-suffix]
	bm := b[prefix : len(b)-suffix]

	// Guard against huge quadratic DP on brand-new or fully replaced files
	if len(am)*len(bm) > 4_000_000 {
		for _, l := range am {
			ops = append(ops, diffOp{'-', l})
		}
		for _, l := range bm {
			ops = append(ops, diffOp{'+', l})
		}
	} else {
		m, n := len(am), len(bm)
		dp := make([][]int, m+1)
		for i := range dp {
			dp[i] = make([]int, n+1)
		}
		for i := m - 1; i >= 0; i-- {
			for j := n - 1; j >= 0; j-- {
				if am[i] == bm[j] {
					dp[i][j] = dp[i+1][j+1] + 1
				} else if dp[i+1][j] >= dp[i][j+1] {
					dp[i][j] = dp[i+1][j]
				} else {
					dp[i][j] = dp[i][j+1]
				}
			}
		}
		i, j := 0, 0
		for i < m && j < n {
			if am[i] == bm[j] {
				ops = append(ops, diffOp{' ', am[i]})
				i++
				j++
			} else if dp[i+1][j] >= dp[i][j+1] {
				ops = append(ops, diffOp{'-', am[i]})
				i++
			} else {
				ops = append(ops, diffOp{'+', bm[j]})
				j++
			}
		}
		for ; i < m; i++ {
			ops = append(ops, diffOp{'-', am[i]})
		}
		for ; j < n; j++ {
			ops = append(ops, diffOp{'+', bm[j]})
		}
	}

	for i := len(a) - suffix; i < len(a); i++ {
		ops = append(ops, diffOp{' ', a[i]})
	}
	return ops
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
