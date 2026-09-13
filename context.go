package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------------------
// File classification & context preloading
// ---------------------------------------------------------------------------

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

func looksBinary(buf []byte) bool {
	if len(buf) == 0 {
		return false
	}
	suspicious := 0
	length := len(buf)
	if length > fileSniffBytes {
		length = fileSniffBytes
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

func estimateTokens(text string) int {
	return (len(text) + charsPerToken - 1) / charsPerToken
}

func classifyFile(filePath string) (bool, string) {
	ext := strings.ToLower(filepath.Ext(filePath))
	return binaryExtensions[ext], ext
}

type fileContextResult struct {
	kind            string // "error" | "metadata" | "content"
	path            string
	ext             string
	lang            string
	message         string
	reason          string
	sizeBytes       int64
	lineCount       int
	estimatedTokens int
	content         string
}

func loadFileForContext(filePath string) fileContextResult {
	if _, err := os.Stat(filePath); err != nil {
		return fileContextResult{
			kind:    "error",
			path:    filePath,
			message: "File not found: " + filePath,
		}
	}
	stat, err := os.Stat(filePath)
	if err != nil {
		return fileContextResult{
			kind:    "error",
			path:    filePath,
			message: err.Error(),
		}
	}
	if stat.IsDir() {
		return fileContextResult{
			kind:    "error",
			path:    filePath,
			message: filePath + " is a directory, not a file",
		}
	}

	binary, ext := classifyFile(filePath)

	if binary {
		return fileContextResult{
			kind:      "metadata",
			path:      filePath,
			reason:    "binary file (extension " + extOrNone(ext) + ")",
			sizeBytes: stat.Size(),
		}
	}

	sniffBuf := make([]byte, fileSniffBytes)
	f, err := os.Open(filePath)
	if err != nil {
		return fileContextResult{
			kind:    "error",
			path:    filePath,
			message: err.Error(),
		}
	}
	sniffLen, _ := f.Read(sniffBuf)
	f.Close()
	if looksBinary(sniffBuf[:sniffLen]) {
		return fileContextResult{
			kind:      "metadata",
			path:      filePath,
			reason:    "content sniff detected binary data",
			sizeBytes: stat.Size(),
		}
	}

	contentBytes, err := os.ReadFile(filePath)
	if err != nil {
		return fileContextResult{
			kind:    "error",
			path:    filePath,
			message: err.Error(),
		}
	}
	content := string(contentBytes)
	tokens := estimateTokens(content)
	lineCount := 1
	if content != "" {
		lineCount = strings.Count(content, "\n") + 1
	}

	if tokens > fileTokenLimit {
		return fileContextResult{
			kind:            "metadata",
			path:            filePath,
			reason:          "estimated " + itoa(tokens) + " tokens exceeds FILE_TOKEN_LIMIT (" + itoa(fileTokenLimit) + ")",
			sizeBytes:       stat.Size(),
			lineCount:       lineCount,
			estimatedTokens: tokens,
		}
	}

	return fileContextResult{
		kind:            "content",
		path:            filePath,
		ext:             ext,
		lang:            langMap[ext],
		content:         content,
		sizeBytes:       stat.Size(),
		lineCount:       lineCount,
		estimatedTokens: tokens,
	}
}

func extOrNone(ext string) string {
	if ext == "" {
		return "(none)"
	}
	return ext
}

func itoa(n int) string     { return strconv.Itoa(n) }
func itoa64(n int64) string { return strconv.FormatInt(n, 10) }

func fileContextMessage(r fileContextResult) string {
	if r.kind == "error" {
		return "[preload failed for " + r.path + "]: " + r.message
	}
	if r.kind == "metadata" {
		lines := "Preloaded file context (metadata only — NOT loaded into context): " + r.path + "\n" +
			"Reason full content was skipped: " + r.reason + "\n" +
			"size_bytes=" + itoa64(r.sizeBytes)
		if r.lineCount > 0 {
			lines += ", line_count=" + itoa(r.lineCount)
		}
		if r.estimatedTokens > 0 {
			lines += ", estimated_tokens=" + itoa(r.estimatedTokens)
		}
		lines += "\nUse bash_exec (e.g. `rg -n \"pattern\" " + r.path + "`) and read_file with a line range " +
			"to explore this file on demand instead of reading it whole."
		return lines
	}

	return "Preloaded file context: " + r.path +
		" (" + itoa(r.lineCount) + " lines, ~" + itoa(r.estimatedTokens) + " tokens, " + itoa64(r.sizeBytes) + " bytes)\n" +
		"This is a snapshot taken at session start — if it gets edited during the session, " +
		"re-read the relevant section from disk rather than trusting this snapshot.\n\n" +
		"```" + r.lang + "\n" + r.content + "\n```"
}
