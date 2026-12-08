// Package diff renders line-based diffs for the approval prompt.
package diff

import (
	"os"
	"strconv"
	"strings"

	"github.com/hrhrprasath/mu-code/internal/ui"
)

const (
	maxDiffChars = 4000
	dpCellCap    = 4_000_000
)

type op struct {
	typ  string // "equal" | "del" | "add"
	line string
}

// LCS computes an LCS-based diff, returning nil (fallback needed) when the DP
// matrix would be too large.
func LCS(oldLines, newLines []string) []op {
	n, m := len(oldLines), len(newLines)
	if n*m > dpCellCap {
		return nil
	}

	dp := make([][]int32, n+1)
	for i := range dp {
		dp[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if oldLines[i] == newLines[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	ops := []op{}
	i, j := 0, 0
	for i < n && j < m {
		if oldLines[i] == newLines[j] {
			ops = append(ops, op{"equal", oldLines[i]})
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			ops = append(ops, op{"del", oldLines[i]})
			i++
		} else {
			ops = append(ops, op{"add", newLines[j]})
			j++
		}
	}
	for i < n {
		ops = append(ops, op{"del", oldLines[i]})
		i++
	}
	for j < m {
		ops = append(ops, op{"add", newLines[j]})
		j++
	}
	return ops
}

// Format renders ops with ANSI markers and n lines of context.
func Format(ops []op, contextLines int) string {
	if contextLines <= 0 {
		contextLines = 3
	}
	var out []string
	var ctxBuf []string
	inHunk := false

	pushCtx := func(line string) { out = append(out, ui.Dim+"  "+line+ui.Reset) }
	pushDel := func(line string) { out = append(out, ui.Red+"- "+line+ui.Reset) }
	pushAdd := func(line string) { out = append(out, ui.Green+"+ "+line+ui.Reset) }

	for _, o := range ops {
		if o.typ == "equal" {
			if !inHunk {
				ctxBuf = append(ctxBuf, o.line)
				if len(ctxBuf) > contextLines {
					ctxBuf = ctxBuf[1:]
				}
			} else {
				ctxBuf = append(ctxBuf, o.line)
				if len(ctxBuf) > contextLines {
					for _, l := range ctxBuf[:contextLines] {
						pushCtx(l)
					}
					out = append(out, ui.Dim+"  ..."+ui.Reset)
					inHunk = false
					ctxBuf = nil
				}
			}
		} else {
			if !inHunk {
				for _, l := range ctxBuf {
					pushCtx(l)
				}
				ctxBuf = nil
				inHunk = true
			} else if len(ctxBuf) > 0 {
				for _, l := range ctxBuf {
					pushCtx(l)
				}
				ctxBuf = nil
			}
			if o.typ == "del" {
				pushDel(o.line)
			} else {
				pushAdd(o.line)
			}
		}
	}
	if inHunk && len(ctxBuf) > 0 {
		for _, l := range ctxBuf[:min(contextLines, len(ctxBuf))] {
			pushCtx(l)
		}
	}
	if len(out) == 0 {
		return ui.Dim + "(no visible change)" + ui.Reset
	}
	return strings.Join(out, "\n")
}

// Cap truncates long diff text.
func Cap(text string) string {
	if len(text) <= maxDiffChars {
		return text
	}
	return text[:maxDiffChars] + "\n" + ui.Dim + "... [diff truncated, " + strconv.Itoa(len(text)-maxDiffChars) + " more chars]" + ui.Reset
}

func truncatedBeforeAfter(oldLines, newLines []string, n int) string {
	if n <= 0 {
		n = 20
	}
	var before []string
	for _, l := range oldLines[:min(n, len(oldLines))] {
		before = append(before, ui.Red+"- "+l+ui.Reset)
	}
	var after []string
	for _, l := range newLines[:min(n, len(newLines))] {
		after = append(after, ui.Green+"+ "+l+ui.Reset)
	}
	return ui.Dim + "(file too large for a full line diff — showing first " + strconv.Itoa(n) + " lines of each side)" + ui.Reset + "\n" +
		ui.Dim + "--- before ---" + ui.Reset + "\n" + strings.Join(before, "\n") + "\n" +
		ui.Dim + "--- after ----" + ui.Reset + "\n" + strings.Join(after, "\n")
}

// BuildEdit renders the diff for replacing lines startLine..endLine.
func BuildEdit(filePath string, startLine, endLine int, newStr string) string {
	newLines := strings.Split(newStr, "\n")
	contentBytes, err := os.ReadFile(filePath)
	if err != nil {
		var lines []string
		for _, l := range newLines {
			lines = append(lines, ui.Green+"+ "+l+ui.Reset)
		}
		return strings.Join(lines, "\n")
	}
	lines := strings.Split(string(contentBytes), "\n")
	total := len(lines)
	if startLine < 1 || endLine > total || startLine > endLine {
		return ui.Red + "(invalid range: " + strconv.Itoa(startLine) + "-" + strconv.Itoa(endLine) + ", file has " + strconv.Itoa(total) + " lines)" + ui.Reset
	}
	oldBlock := lines[startLine-1 : endLine]
	if ops := LCS(oldBlock, newLines); ops != nil {
		return Format(ops, 3)
	}
	return truncatedBeforeAfter(oldBlock, newLines, 20)
}

// BuildWrite renders the diff for writing or appending a whole file.
func BuildWrite(filePath, newContent, mode string) (diffText string, isNew, appendMode bool) {
	if mode == "append" {
		return plusLines(strings.Split(newContent, "\n")), false, true
	}

	oldContentBytes, err := os.ReadFile(filePath)
	if err != nil {
		return plusLines(strings.Split(newContent, "\n")), true, false
	}

	oldLines := strings.Split(string(oldContentBytes), "\n")
	newLines := strings.Split(newContent, "\n")
	if ops := LCS(oldLines, newLines); ops != nil {
		return Format(ops, 3), false, false
	}
	return truncatedBeforeAfter(oldLines, newLines, 20), false, false
}

func plusLines(lines []string) string {
	var shown []string
	for _, l := range lines[:min(60, len(lines))] {
		shown = append(shown, ui.Green+"+ "+l+ui.Reset)
	}
	text := strings.Join(shown, "\n")
	if len(lines) > 60 {
		text += "\n" + ui.Dim + "... (+" + strconv.Itoa(len(lines)-60) + " more lines)" + ui.Reset
	}
	return text
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
