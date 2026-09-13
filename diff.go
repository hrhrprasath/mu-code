package main

import (
	"os"
	"strings"
)

// ---------------------------------------------------------------------------
// ANSI + diff rendering
// ---------------------------------------------------------------------------

var ansi = struct {
	red    string
	green  string
	cyan   string
	yellow string
	bold   string
	dim    string
	reset  string
}{
	red:    "\x1b[31m",
	green:  "\x1b[32m",
	cyan:   "\x1b[36m",
	yellow: "\x1b[33m",
	bold:   "\x1b[1m",
	dim:    "\x1b[2m",
	reset:  "\x1b[0m",
}

const (
	promptUser      = "\x01\x1b[1m\x1b[32m\x02you>\x01\x1b[0m\x02 "
	promptAssistant = "\x1b[1m\x1b[36mμ >\x1b[0m"
	promptConfirm   = "\x1b[1m\x1b[33mRun this?\x1b[0m [y/N] "
)

type diffOp struct {
	typ  string // "equal" | "del" | "add"
	line string
}

// lcsDiff computes an LCS-based diff of the given line slices, returning
// nil (fallback needed) when the DP matrix would be too large.
func lcsDiff(oldLines, newLines []string) []diffOp {
	n, m := len(oldLines), len(newLines)
	if n*m > diffDPCellCap {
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

	ops := []diffOp{}
	i, j := 0, 0
	for i < n && j < m {
		if oldLines[i] == newLines[j] {
			ops = append(ops, diffOp{"equal", oldLines[i]})
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			ops = append(ops, diffOp{"del", oldLines[i]})
			i++
		} else {
			ops = append(ops, diffOp{"add", newLines[j]})
			j++
		}
	}
	for i < n {
		ops = append(ops, diffOp{"del", oldLines[i]})
		i++
	}
	for j < m {
		ops = append(ops, diffOp{"add", newLines[j]})
		j++
	}
	return ops
}

func formatDiff(ops []diffOp, contextLines int) string {
	if contextLines <= 0 {
		contextLines = 3
	}
	var out []string
	var ctxBuf []string
	inHunk := false

	pushCtx := func(line string) { out = append(out, ansi.dim+"  "+line+ansi.reset) }
	pushDel := func(line string) { out = append(out, ansi.red+"- "+line+ansi.reset) }
	pushAdd := func(line string) { out = append(out, ansi.green+"+ "+line+ansi.reset) }

	for _, op := range ops {
		if op.typ == "equal" {
			if !inHunk {
				ctxBuf = append(ctxBuf, op.line)
				if len(ctxBuf) > contextLines {
					ctxBuf = ctxBuf[1:]
				}
			} else {
				ctxBuf = append(ctxBuf, op.line)
				if len(ctxBuf) > contextLines {
					for _, l := range ctxBuf[:contextLines] {
						pushCtx(l)
					}
					out = append(out, ansi.dim+"  ..."+ansi.reset)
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
			if op.typ == "del" {
				pushDel(op.line)
			} else {
				pushAdd(op.line)
			}
		}
	}
	if inHunk && len(ctxBuf) > 0 {
		for _, l := range ctxBuf[:minInt(contextLines, len(ctxBuf))] {
			pushCtx(l)
		}
	}
	if len(out) == 0 {
		return ansi.dim + "(no visible change)" + ansi.reset
	}
	return strings.Join(out, "\n")
}

func capDiff(text string) string {
	if len(text) <= maxDiffChars {
		return text
	}
	return text[:maxDiffChars] + "\n" + ansi.dim + "... [diff truncated, " + itoa(len(text)-maxDiffChars) + " more chars]" + ansi.reset
}

func truncatedBeforeAfter(oldLines, newLines []string, n int) string {
	if n <= 0 {
		n = 20
	}
	var before []string
	for _, l := range oldLines[:minInt(n, len(oldLines))] {
		before = append(before, ansi.red+"- "+l+ansi.reset)
	}
	var after []string
	for _, l := range newLines[:minInt(n, len(newLines))] {
		after = append(after, ansi.green+"+ "+l+ansi.reset)
	}
	return ansi.dim + "(file too large for a full line diff — showing first " + itoa(n) + " lines of each side)" + ansi.reset + "\n" +
		ansi.dim + "--- before ---" + ansi.reset + "\n" + strings.Join(before, "\n") + "\n" +
		ansi.dim + "--- after ----" + ansi.reset + "\n" + strings.Join(after, "\n")
}

func buildEditDiff(filePath string, startLine, endLine int, newStr string) string {
	newLines := strings.Split(newStr, "\n")
	contentBytes, err := os.ReadFile(filePath)
	if err != nil {
		var diff []string
		for _, l := range newLines {
			diff = append(diff, ansi.green+"+ "+l+ansi.reset)
		}
		return strings.Join(diff, "\n")
	}
	lines := strings.Split(string(contentBytes), "\n")
	total := len(lines)
	if startLine < 1 || endLine > total || startLine > endLine {
		return ansi.red + "(invalid range: " + itoa(startLine) + "-" + itoa(endLine) + ", file has " + itoa(total) + " lines)" + ansi.reset
	}
	oldBlock := lines[startLine-1 : endLine]
	ops := lcsDiff(oldBlock, newLines)
	if ops != nil {
		return formatDiff(ops, 3)
	}
	return truncatedBeforeAfter(oldBlock, newLines, 20)
}

func buildWriteDiff(filePath, newContent, mode string) (diffText string, isNew, appendMode bool) {
	if mode == "append" {
		lines := strings.Split(newContent, "\n")
		var shown []string
		for _, l := range lines[:minInt(60, len(lines))] {
			shown = append(shown, ansi.green+"+ "+l+ansi.reset)
		}
		text := strings.Join(shown, "\n")
		if len(lines) > 60 {
			text += "\n" + ansi.dim + "... (+" + itoa(len(lines)-60) + " more lines)" + ansi.reset
		}
		return text, false, true
	}

	oldContentBytes, err := os.ReadFile(filePath)
	if err != nil {
		// new file
		lines := strings.Split(newContent, "\n")
		var shown []string
		for _, l := range lines[:minInt(60, len(lines))] {
			shown = append(shown, ansi.green+"+ "+l+ansi.reset)
		}
		text := strings.Join(shown, "\n")
		if len(lines) > 60 {
			text += "\n" + ansi.dim + "... (+" + itoa(len(lines)-60) + " more lines)" + ansi.reset
		}
		return text, true, false
	}

	oldLines := strings.Split(string(oldContentBytes), "\n")
	newLines := strings.Split(newContent, "\n")
	ops := lcsDiff(oldLines, newLines)
	var text string
	if ops != nil {
		text = formatDiff(ops, 3)
	} else {
		text = truncatedBeforeAfter(oldLines, newLines, 20)
	}
	return text, false, false
}

func previewArgs(name string, args map[string]interface{}) string {
	switch name {
	case "bash_exec":
		cmd := strArg(args, "command")
		if cwd := strArg(args, "cwd"); cwd != "" {
			return "$ " + cmd + "  (cwd: " + cwd + ")"
		}
		return "$ " + cmd

	case "write_file":
		filePath := strArg(args, "path")
		if filePath == "" {
			return "[ERROR: write_file called without a \"path\" argument — include a \"path\" key with the file path]"
		}
		content, _ := args["content"].(string)
		mode := strArg(args, "mode")
		diffText, isNew, appendMode := buildWriteDiff(filePath, content, mode)
		var header string
		if appendMode {
			header = "append to " + filePath
		} else if isNew {
			header = "create new file " + filePath
		} else {
			header = "overwrite " + filePath
		}
		return header + "\n" + capDiff(diffText)

	case "edit_file":
		filePath := strArg(args, "path")
		if filePath == "" {
			return "[ERROR: edit_file called without a \"path\" argument]"
		}
		startLine, hasStart := intArg(args, "start_line")
		endLine, hasEnd := intArg(args, "end_line")
		if !hasStart || !hasEnd {
			return "[ERROR: edit_file requires numeric \"start_line\" and \"end_line\"]"
		}
		newStr, _ := args["new_str"].(string)
		diffText := buildEditDiff(filePath, startLine, endLine, newStr)
		header := "edit " + filePath + " (lines " + itoa(startLine) + "-" + itoa(endLine) + ")"
		return header + "\n" + capDiff(diffText)

	default:
		return mustJSON(args)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
