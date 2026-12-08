package llm

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSplitHistoryAndTrim(t *testing.T) {
	history := []Message{
		SystemMsg("sys"),
		StrMsg("u1"),
		SystemMsg("assistant reply 1"),
		StrMsg("u2"),
	}
	sysMsgs, turns := SplitHistory(history)
	if len(sysMsgs) != 1 || len(turns) != 2 {
		t.Fatalf("SplitHistory wrong: sys=%d turns=%d", len(sysMsgs), len(turns))
	}
	trimmed := TrimHistoryForContext(history, "")
	if len(trimmed) < 2 {
		t.Fatalf("TrimHistoryForContext dropped too much: %d", len(trimmed))
	}
	foundUser := false
	for _, m := range trimmed {
		if m.ContentString() == "u2" {
			foundUser = true
		}
	}
	if !foundUser {
		t.Fatal("latest user turn lost by trimming")
	}
}

func TestToolMessageMarshalsContentAsString(t *testing.T) {
	// OpenAI-compatible APIs require tool content to serialize as a string.
	history := []Message{{
		Role:       "tool",
		Content:    json.RawMessage(`"{\"exit_code\":0}"`),
		ToolCallID: "call_1",
		ToolName:   "bash_exec",
	}}
	raw, err := json.Marshal(history)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	var decoded []struct {
		Content json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if len(decoded) != 1 || len(decoded[0].Content) == 0 || decoded[0].Content[0] != '"' {
		t.Fatalf("tool content serialized as non-string: %s", decoded[0].Content)
	}
	if !strings.Contains(string(decoded[0].Content), "exit_code") {
		t.Fatalf("payload lost: %s", decoded[0].Content)
	}
}
