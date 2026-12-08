// Package filectx classifies files and preloads them into the conversation
// context, skipping binary or oversized files.
package filectx

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/hrhrprasath/mu-code/internal/config"
)

const (
	charsPerToken = 4
	sniffBytes    = 8192
)

var binaryExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".bmp": true,
	".ico": true, ".webp": true, ".tiff": true, ".pdf": true, ".zip": true,
	".tar": true, ".gz": true, ".tgz": true, ".bz2": true, ".7z": true,
	".rar": true, ".xz": true, ".exe": true, ".dll": true, ".so": true,
	".dylib": true, ".bin": true, ".o": true, ".a": true, ".class": true,
	".jar": true, ".wasm": true, ".mp3": true, ".mp4": true, ".mov": true,
	".avi": true, ".mkv": true, ".wav": true, ".flac": true, ".ogg": true,
	".ttf": true, ".otf": true, ".woff": true, ".woff2": true, ".eot": true,
	".db": true, ".sqlite": true, ".sqlite3": true, ".pyc": true,
}

var langMap = map[string]string{
	".js": "javascript", ".jsx": "javascript", ".mjs": "javascript",
	".cjs": "javascript", ".ts": "typescript", ".tsx": "typescript",
	".py": "python", ".rb": "ruby", ".go": "go", ".rs": "rust",
	".java": "java", ".kt": "kotlin", ".kts": "kotlin", ".scala": "scala",
	".c": "c", ".h": "c", ".hpp": "cpp", ".cc": "cpp", ".cpp": "cpp",
	".cs": "csharp", ".php": "php", ".swift": "swift", ".sh": "bash",
	".bash": "bash", ".zsh": "bash", ".ps1": "powershell", ".sql": "sql",
	".json": "json", ".jsonc": "jsonc", ".yaml": "yaml", ".yml": "yaml",
	".toml": "toml", ".ini": "ini", ".cfg": "ini", ".conf": "ini",
	".env": "bash", ".md": "markdown", ".markdown": "markdown",
	".txt": "", ".csv": "", ".tsv": "", ".html": "html", ".htm": "html",
	".css": "css", ".scss": "scss", ".less": "less", ".xml": "xml",
	".svg": "xml", ".graphql": "graphql", ".proto": "protobuf",
}

// EstimateTokens is a rough len/4 token counter.
func EstimateTokens(text string) int {
	return (len(text) + charsPerToken - 1) / charsPerToken
}

// LooksBinary sniffs a buffer for NUL bytes and control-character density.
func LooksBinary(buf []byte) bool {
	if len(buf) == 0 {
		return false
	}
	suspicious := 0
	length := len(buf)
	if length > sniffBytes {
		length = sniffBytes
	}
	for i := 0; i < length; i++ {
		b := buf[i]
		if b == 0 {
			return true
		}
		if b < 9 || (b > 13 && b < 32) {
			suspicious++
		}
	}
	return float64(suspicious)/float64(length) > 0.3
}

// ClassifyFile reports whether the file is binary and returns its extension.
func ClassifyFile(filePath string) (bool, string) {
	ext := strings.ToLower(filepath.Ext(filePath))
	return binaryExtensions[ext], ext
}

// Result describes how a preloaded file was handled.
type Result struct {
	Kind            string // "error" | "metadata" | "content"
	Path            string
	Ext             string
	Lang            string
	Message         string
	Reason          string
	SizeBytes       int64
	LineCount       int
	EstimatedTokens int
	Content         string
}

// LoadFileForContext reads a file if it is small enough and text-like.
func LoadFileForContext(filePath string) Result {
	if _, err := os.Stat(filePath); err != nil {
		return Result{
			Kind:    "error",
			Path:    filePath,
			Message: "File not found: " + filePath,
		}
	}
	stat, err := os.Stat(filePath)
	if err != nil {
		return Result{
			Kind:    "error",
			Path:    filePath,
			Message: err.Error(),
		}
	}
	if stat.IsDir() {
		return Result{
			Kind:    "error",
			Path:    filePath,
			Message: filePath + " is a directory, not a file",
		}
	}

	binary, ext := ClassifyFile(filePath)

	if binary {
		return Result{
			Kind:      "metadata",
			Path:      filePath,
			Reason:    "binary file (extension " + ExtOrNone(ext) + ")",
			SizeBytes: stat.Size(),
		}
	}

	sniffBuf := make([]byte, sniffBytes)
	f, err := os.Open(filePath)
	if err != nil {
		return Result{
			Kind:    "error",
			Path:    filePath,
			Message: err.Error(),
		}
	}
	sniffLen, _ := f.Read(sniffBuf)
	f.Close()
	if LooksBinary(sniffBuf[:sniffLen]) {
		return Result{
			Kind:      "metadata",
			Path:      filePath,
			Reason:    "content sniff detected binary data",
			SizeBytes: stat.Size(),
		}
	}

	contentBytes, err := os.ReadFile(filePath)
	if err != nil {
		return Result{
			Kind:    "error",
			Path:    filePath,
			Message: err.Error(),
		}
	}
	content := string(contentBytes)
	tokens := EstimateTokens(content)
	lineCount := 1
	if content != "" {
		lineCount = strings.Count(content, "\n") + 1
	}

	if tokens > config.FileTokenLimit {
		return Result{
			Kind:            "metadata",
			Path:            filePath,
			Reason:          "estimated " + strconv.Itoa(tokens) + " tokens exceeds FILE_TOKEN_LIMIT (" + strconv.Itoa(config.FileTokenLimit) + ")",
			SizeBytes:       stat.Size(),
			LineCount:       lineCount,
			EstimatedTokens: tokens,
		}
	}

	return Result{
		Kind:            "content",
		Path:            filePath,
		Ext:             ext,
		Lang:            langMap[ext],
		Content:         content,
		SizeBytes:       stat.Size(),
		LineCount:       lineCount,
		EstimatedTokens: tokens,
	}
}

// ExtOrNone renders an empty extension readably.
func ExtOrNone(ext string) string {
	if ext == "" {
		return "(none)"
	}
	return ext
}

// Message renders a preload result as a system message.
func Message(r Result) string {
	if r.Kind == "error" {
		return "[preload failed for " + r.Path + "]: " + r.Message
	}
	if r.Kind == "metadata" {
		lines := "Preloaded file context (metadata only — NOT loaded into context): " + r.Path + "\n" +
			"Reason full content was skipped: " + r.Reason + "\n" +
			"size_bytes=" + strconv.FormatInt(r.SizeBytes, 10)
		if r.LineCount > 0 {
			lines += ", line_count=" + strconv.Itoa(r.LineCount)
		}
		if r.EstimatedTokens > 0 {
			lines += ", estimated_tokens=" + strconv.Itoa(r.EstimatedTokens)
		}
		lines += "\nUse bash_exec (e.g. `rg -n \"pattern\" " + r.Path + "`) and read_file with a line range " +
			"to explore this file on demand instead of reading it whole."
		return lines
	}

	return "Preloaded file context: " + r.Path +
		" (" + strconv.Itoa(r.LineCount) + " lines, ~" + strconv.Itoa(r.EstimatedTokens) + " tokens, " + strconv.FormatInt(r.SizeBytes, 10) + " bytes)\n" +
		"This is a snapshot taken at session start — if it gets edited during the session, " +
		"re-read the relevant section from disk rather than trusting this snapshot.\n\n" +
		"```" + r.Lang + "\n" + r.Content + "\n```"
}
