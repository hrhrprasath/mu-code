package diff

import (
	"strings"
	"testing"
)

func TestLCS(t *testing.T) {
	old := []string{"a", "b", "c"}
	new := []string{"a", "x", "c"}
	ops := LCS(old, new)
	if ops == nil {
		t.Fatal("LCS returned nil for small input")
	}
	var delAdded, addAdded bool
	for _, o := range ops {
		if o.typ == "del" {
			delAdded = true
		}
		if o.typ == "add" {
			addAdded = true
		}
	}
	if !delAdded || !addAdded {
		t.Fatalf("diff should contain both del and add ops, got %+v", ops)
	}
}

func TestFormatMarkers(t *testing.T) {
	ops := []op{{"del", "old"}, {"add", "new"}}
	out := Format(ops, 3)
	if !strings.Contains(out, "- old") || !strings.Contains(out, "+ new") {
		t.Fatalf("Format markers missing: %q", out)
	}
}
