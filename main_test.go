package main

import (
	"strings"
	"testing"
)

func TestEstimateTokens(t *testing.T) {
	if got := estimateTokens("hello world"); got != 3 {
		t.Fatalf("estimateTokens('hello world') = %d, want 3", got)
	}
	if got := estimateTokens(""); got != 0 {
		t.Fatalf("estimateTokens('') = %d, want 0", got)
	}
}

func TestLooksBinary(t *testing.T) {
	if looksBinary([]byte("plain text file\nwith lines\n")) {
		t.Fatal("plain text wrongly flagged as binary")
	}
	if !looksBinary([]byte{0x00, 0x01, 0x02}) {
		t.Fatal("NUL bytes not flagged as binary")
	}
	if !looksBinary([]byte{0x7f, 0x7f, 0x00}) {
		t.Fatal("binary sniff failed")
	}
	if looksBinary(nil) {
		t.Fatal("empty buffer flagged as binary")
	}
}

func TestLcsDiff(t *testing.T) {
	old := []string{"a", "b", "c"}
	new := []string{"a", "x", "c"}
	ops := lcsDiff(old, new)
	if ops == nil {
		t.Fatal("lcsDiff returned nil for small input")
	}
	var delAdded, addAdded bool
	for _, op := range ops {
		if op.typ == "del" {
			delAdded = true
		}
		if op.typ == "add" {
			addAdded = true
		}
	}
	if !delAdded || !addAdded {
		t.Fatalf("diff should contain both del and add ops, got %+v", ops)
	}
}

func TestFormatDiffMarkers(t *testing.T) {
	ops := []diffOp{{"del", "old"}, {"add", "new"}}
	out := formatDiff(ops, 3)
	if !strings.Contains(out, "- old") || !strings.Contains(out, "+ new") {
		t.Fatalf("formatDiff markers missing: %q", out)
	}
}

func TestResolveToolName(t *testing.T) {
	if name, norm := resolveToolName("edit_file"); name != "edit_file" || norm {
		t.Fatalf("exact name mis-resolved: %q %v", name, norm)
	}
	if name, norm := resolveToolName("bash"); name != "bash_exec" || !norm {
		t.Fatalf("alias 'bash' mis-resolved: %q %v", name, norm)
	}
	if name, _ := resolveToolName("nonsense"); name != "" {
		t.Fatalf("unknown tool resolved to %q", name)
	}
}

func TestNormalizeArgKeys(t *testing.T) {
	args := normalizeArgKeys("edit_file", map[string]interface{}{
		"file":   "/tmp/x.go",
		"start":  3.0,
		"new":    "code",
		"others": true,
	})
	if args["path"] != "/tmp/x.go" || args["start_line"] != 3.0 || args["new_str"] != "code" {
		t.Fatalf("alias normalization failed: %+v", args)
	}
	if args["others"] != true {
		t.Fatalf("canonical keys dropped: %+v", args)
	}
}

func TestLenientJsonParse(t *testing.T) {
	p, repaired, _ := lenientJsonParse(`{"a":1,}`)
	if p == nil || p["a"] != 1.0 || !repaired {
		t.Fatalf("trailing comma repair failed: %+v repaired=%v", p, repaired)
	}
	p2, repaired2, _ := lenientJsonParse(`{'a':'x'}`)
	if p2 == nil || p2["a"] != "x" || !repaired2 {
		t.Fatalf("single-quote repair failed: %+v repaired=%v", p2, repaired2)
	}
	if p3, _, _ := lenientJsonParse(`not json at all`); p3 != nil {
		t.Fatalf("invalid json should fail, got %+v", p3)
	}
}

func TestParseToolArgs(t *testing.T) {
	args, note, err := parseToolArgs([]byte(`{"path":"/f"}`))
	if err != nil || args["path"] != "/f" || note != "" {
		t.Fatalf("object args parse failed: %+v %q %v", args, note, err)
	}
	args2, note2, err2 := parseToolArgs([]byte(`"{\"path\":\"x\",}"`))
	if err2 != nil || args2["path"] != "x" || note2 == "" {
		t.Fatalf("string args repair failed: %+v %q %v", args2, note2, err2)
	}
	if _, _, err3 := parseToolArgs([]byte(`"nope"`)); err3 == nil {
		t.Fatal("invalid string args should error")
	}
}

func TestTruncate(t *testing.T) {
	origMax := maxOutputChars
	maxOutputChars = 10
	defer func() { maxOutputChars = origMax }()
	text, truncated := truncate("1234567890extra")
	if !truncated || !strings.Contains(text, "[truncated 5 chars]") {
		t.Fatalf("truncate failed: %q %v", text, truncated)
	}
	if _, truncated = truncate("short"); truncated {
		t.Fatal("short string should not be truncated")
	}
}

func TestSplitHistoryAndTrim(t *testing.T) {
	history := []Message{
		systemMsg("sys"),
		strMsg("u1"),
		systemMsg("assistant reply 1"),
		strMsg("u2"),
	}
	sysMsgs, turns := splitHistory(history)
	if len(sysMsgs) != 1 || len(turns) != 2 {
		t.Fatalf("splitHistory wrong: sys=%d turns=%d", len(sysMsgs), len(turns))
	}
	trimmed := trimHistoryForContext(history, "")
	if len(trimmed) < 2 {
		t.Fatalf("trimHistoryForContext dropped too much: %d", len(trimmed))
	}
	foundUser := false
	for _, m := range trimmed {
		if m.contentString() == "u2" {
			foundUser = true
		}
	}
	if !foundUser {
		t.Fatal("latest user turn lost by trimming")
	}
}

func TestLooksLikeFakeToolCall(t *testing.T) {
	if !looksLikeFakeToolCall("```json\n{\"path\": \"x\"}\n```") {
		t.Fatal("fenced fake tool call not detected")
	}
	if looksLikeFakeToolCall("just a message") {
		t.Fatal("plain message flagged as fake tool call")
	}
}
