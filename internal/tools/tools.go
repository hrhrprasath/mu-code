// Package tools implements the four tools exposed to the model: read_file,
// write_file, edit_file and bash_exec, plus their schemas' argument helpers and
// approval previews.
package tools

import (
	stdctx "context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/hrhrprasath/mu-code/internal/config"
	"github.com/hrhrprasath/mu-code/internal/diff"
	"github.com/hrhrprasath/mu-code/internal/filectx"
)

const (
	bashTimeoutMS  = 30000
	maxBufferBytes = 10 * 1024 * 1024
)

// Impls maps a tool name to its implementation.
var Impls = map[string]func(map[string]interface{}) map[string]interface{}{
	"bash_exec":  BashExec,
	"read_file":  ReadFile,
	"write_file": WriteFile,
	"edit_file":  EditFile,
}

// Dangerous marks tools that mutate state and require approval.
var Dangerous = map[string]bool{
	"bash_exec":  true,
	"write_file": true,
	"edit_file":  true,
}

// StrArg reads a string argument.
func StrArg(args map[string]interface{}, key string) string {
	if s, ok := args[key].(string); ok {
		return s
	}
	return ""
}

// IntArg reads an integer argument (JSON numbers arrive as float64).
func IntArg(args map[string]interface{}, key string) (int, bool) {
	switch v := args[key].(type) {
	case float64:
		return int(v), true
	case int:
		return v, true
	default:
		return 0, false
	}
}

// Truncate caps tool output at the configured character limit.
func Truncate(str string) (string, bool) {
	if len(str) <= config.MaxOutputChars {
		return str, false
	}
	return str[:config.MaxOutputChars] + fmt.Sprintf("\n...[truncated %d chars]", len(str)-config.MaxOutputChars), true
}

// ReadFile returns a file's contents with 1-indexed line numbers.
func ReadFile(args map[string]interface{}) map[string]interface{} {
	filePath := StrArg(args, "path")
	if filePath == "" {
		return map[string]interface{}{"error": "path is required"}
	}
	if _, err := os.Stat(filePath); err != nil {
		return map[string]interface{}{"error": "File not found: " + filePath}
	}
	stat, err := os.Stat(filePath)
	if err != nil {
		return map[string]interface{}{"error": err.Error()}
	}
	if stat.IsDir() {
		return map[string]interface{}{"error": filePath + " is a directory, not a file"}
	}

	binary, ext := filectx.ClassifyFile(filePath)
	if binary {
		return map[string]interface{}{
			"error": filePath + " looks like a binary file (extension " + filectx.ExtOrNone(ext) + "); not readable as text",
		}
	}

	contentBytes, err := os.ReadFile(filePath)
	if err != nil {
		return map[string]interface{}{"error": err.Error()}
	}
	content := string(contentBytes)
	lines := strings.Split(content, "\n")
	totalLines := len(lines)

	startLine, hasStart := IntArg(args, "start_line")
	endLine, hasEnd := IntArg(args, "end_line")

	var from, to int
	var slice []string
	if hasStart || hasEnd {
		if !hasStart {
			startLine = 1
		}
		if startLine < 1 {
			startLine = 1
		}
		from = startLine
		to = totalLines
		if hasEnd && endLine < to {
			to = endLine
		}
		if to < 1 {
			to = 1
		}
		if from > to {
			from = to
		}
		slice = lines[from-1 : to]
	} else {
		from = 1
		to = totalLines
		slice = lines
	}

	var sb strings.Builder
	for i, l := range slice {
		fmt.Fprintf(&sb, "%d\t%s\n", from+i, l)
	}
	numbered := strings.TrimSuffix(sb.String(), "\n")
	var truncated bool
	text := numbered
	if len(text) > config.MaxOutputChars {
		text, truncated = Truncate(text)
	}

	return map[string]interface{}{
		"content":     text,
		"total_lines": totalLines,
		"range":       []int{from, to},
		"truncated":   truncated,
	}
}

// WriteFile overwrites or appends to a file, creating parent directories.
func WriteFile(args map[string]interface{}) map[string]interface{} {
	filePath := StrArg(args, "path")
	if filePath == "" {
		return map[string]interface{}{"error": "path is required"}
	}
	content, ok := args["content"].(string)
	if !ok {
		return map[string]interface{}{"error": "content (string) is required"}
	}
	mode := StrArg(args, "mode")
	if mode == "" {
		mode = "overwrite"
	}

	dir := filepath.Dir(filePath)
	if dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}

	var err error
	if mode == "append" {
		f, err2 := os.OpenFile(filePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err2 == nil {
			_, err = f.WriteString(content)
			f.Close()
		} else {
			err = err2
		}
	} else {
		err = os.WriteFile(filePath, []byte(content), 0o644)
	}
	if err != nil {
		return map[string]interface{}{"error": err.Error()}
	}

	return map[string]interface{}{
		"ok":            true,
		"applied":       true,
		"path":          filePath,
		"mode":          mode,
		"bytes_written": len(content),
		"note":          "This write has been applied to disk. Do not repeat it.",
	}
}

// EditFile replaces lines start_line..end_line with new_str.
func EditFile(args map[string]interface{}) map[string]interface{} {
	filePath := StrArg(args, "path")
	if filePath == "" {
		return map[string]interface{}{"error": "path is required"}
	}
	startLine, hasStart := IntArg(args, "start_line")
	endLine, hasEnd := IntArg(args, "end_line")
	if !hasStart || !hasEnd {
		return map[string]interface{}{"error": "start_line and end_line (integers) are required"}
	}
	newStr, ok := args["new_str"].(string)
	if !ok {
		return map[string]interface{}{"error": "new_str (string) is required"}
	}
	if _, err := os.Stat(filePath); err != nil {
		return map[string]interface{}{"error": "File not found: " + filePath}
	}

	contentBytes, err := os.ReadFile(filePath)
	if err != nil {
		return map[string]interface{}{"error": err.Error()}
	}
	lines := strings.Split(string(contentBytes), "\n")
	total := len(lines)
	if startLine < 1 || endLine > total || startLine > endLine {
		return map[string]interface{}{
			"error": fmt.Sprintf("Invalid range: start_line=%d, end_line=%d, file has %d lines", startLine, endLine, total),
		}
	}

	replacement := strings.Split(newStr, "\n")
	before := lines[:startLine-1]
	after := lines[endLine:]
	out := make([]string, 0, len(before)+len(replacement)+len(after))
	out = append(out, before...)
	out = append(out, replacement...)
	out = append(out, after...)
	if err := os.WriteFile(filePath, []byte(strings.Join(out, "\n")), 0o644); err != nil {
		return map[string]interface{}{"error": err.Error()}
	}

	return map[string]interface{}{
		"ok":            true,
		"applied":       true,
		"path":          filePath,
		"lines_removed": endLine - startLine + 1,
		"lines_written": len(replacement),
		"note":          "This edit has been applied to disk. Do not repeat it.",
	}
}

func bashShell() []string {
	if runtime.GOOS == "windows" {
		return []string{"cmd", "/C"}
	}
	return []string{"/bin/bash", "-c"}
}

// BashExec runs a shell command with a timeout.
func BashExec(args map[string]interface{}) map[string]interface{} {
	command := StrArg(args, "command")
	if command == "" {
		return map[string]interface{}{"error": "command is required"}
	}
	cwd := StrArg(args, "cwd")
	if cwd == "" {
		cwd = "."
	}

	ctx, cancel := stdctx.WithTimeout(stdctx.Background(), bashTimeoutMS*time.Millisecond)
	defer cancel()

	shell := bashShell()
	shell = append(shell, command)
	cmd := exec.CommandContext(ctx, shell[0], shell[1:]...)
	cmd.Dir = cwd

	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()

	if err != nil {
		var exitCode int
		var signal string
		if ee, ok := err.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
			if ws, ok := ee.Sys().(syscall.WaitStatus); ok {
				if ws.Signaled() {
					signal = ws.Signal().String()
				}
			}
		} else if ctx.Err() == stdctx.DeadlineExceeded {
			exitCode = -1
		} else {
			exitCode = -1
		}
		stdoutText, _ := Truncate(capBuffer(stdout.String()))
		stderrText, _ := Truncate(capBuffer(stderr.String()))
		result := map[string]interface{}{
			"error":     true,
			"stdout":    stdoutText,
			"stderr":    stderrText,
			"exit_code": exitCode,
		}
		if signal != "" {
			result["signal"] = signal
		}
		return result
	}

	stdoutText, truncated := Truncate(capBuffer(stdout.String()))
	return map[string]interface{}{
		"stdout":    stdoutText,
		"truncated": truncated,
		"exit_code": 0,
	}
}

func capBuffer(s string) string {
	if len(s) > maxBufferBytes {
		return s[:maxBufferBytes]
	}
	return s
}

// PreviewArgs renders the approval prompt for a tool call.
func PreviewArgs(name string, args map[string]interface{}) string {
	switch name {
	case "bash_exec":
		cmd := StrArg(args, "command")
		if cwd := StrArg(args, "cwd"); cwd != "" {
			return "$ " + cmd + "  (cwd: " + cwd + ")"
		}
		return "$ " + cmd

	case "write_file":
		filePath := StrArg(args, "path")
		if filePath == "" {
			return "[ERROR: write_file called without a \"path\" argument — include a \"path\" key with the file path]"
		}
		content, _ := args["content"].(string)
		mode := StrArg(args, "mode")
		diffText, isNew, appendMode := diff.BuildWrite(filePath, content, mode)
		var header string
		if appendMode {
			header = "append to " + filePath
		} else if isNew {
			header = "create new file " + filePath
		} else {
			header = "overwrite " + filePath
		}
		return header + "\n" + diff.Cap(diffText)

	case "edit_file":
		filePath := StrArg(args, "path")
		if filePath == "" {
			return "[ERROR: edit_file called without a \"path\" argument]"
		}
		startLine, hasStart := IntArg(args, "start_line")
		endLine, hasEnd := IntArg(args, "end_line")
		if !hasStart || !hasEnd {
			return "[ERROR: edit_file requires numeric \"start_line\" and \"end_line\"]"
		}
		newStr, _ := args["new_str"].(string)
		diffText := diff.BuildEdit(filePath, startLine, endLine, newStr)
		header := "edit " + filePath + " (lines " + strconv.Itoa(startLine) + "-" + strconv.Itoa(endLine) + ")"
		return header + "\n" + diff.Cap(diffText)

	default:
		return mustJSON(args)
	}
}

func mustJSON(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}
