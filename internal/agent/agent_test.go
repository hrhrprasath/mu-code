package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hrhrprasath/mu-code/internal/llm"
)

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

func TestLenientJSONParse(t *testing.T) {
	p, repaired, _ := lenientJSONParse(`{"a":1,}`)
	if p == nil || p["a"] != 1.0 || !repaired {
		t.Fatalf("trailing comma repair failed: %+v repaired=%v", p, repaired)
	}
	p2, repaired2, _ := lenientJSONParse(`{'a':'x'}`)
	if p2 == nil || p2["a"] != "x" || !repaired2 {
		t.Fatalf("single-quote repair failed: %+v repaired=%v", p2, repaired2)
	}
	if p3, _, _ := lenientJSONParse(`not json at all`); p3 != nil {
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

func TestLooksLikeFakeToolCall(t *testing.T) {
	if !looksLikeFakeToolCall("```json\n{\"path\": \"x\"}\n```") {
		t.Fatal("fenced fake tool call not detected")
	}
	if looksLikeFakeToolCall("just a message") {
		t.Fatal("plain message flagged as fake tool call")
	}
}

func TestPushToolMessageShape(t *testing.T) {
	// Tool messages must carry a JSON *string* payload and match the call id.
	var history []llm.Message
	pushToolMessage(&history, "call_1", "bash_exec", resultJSON(map[string]interface{}{"exit_code": 0}))

	if len(history) != 1 {
		t.Fatalf("expected 1 message, got %d", len(history))
	}
	msg := history[0]
	if msg.Role != "tool" || msg.ToolCallID != "call_1" || msg.ToolName != "bash_exec" {
		t.Fatalf("tool message fields wrong: %+v", msg)
	}
	var content string
	if err := json.Unmarshal(msg.Content, &content); err != nil {
		t.Fatalf("tool content must be a JSON string, got %s (%v)", msg.Content, err)
	}
	if !strings.Contains(content, "exit_code") {
		t.Fatalf("tool content lost payload: %q", content)
	}
}
