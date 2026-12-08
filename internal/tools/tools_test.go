package tools

import (
	"strings"
	"testing"

	"github.com/hrhrprasath/mu-code/internal/config"
)

func TestTruncate(t *testing.T) {
	origMax := config.MaxOutputChars
	config.MaxOutputChars = 10
	defer func() { config.MaxOutputChars = origMax }()
	text, truncated := Truncate("1234567890extra")
	if !truncated || !strings.Contains(text, "[truncated 5 chars]") {
		t.Fatalf("truncate failed: %q %v", text, truncated)
	}
	if _, truncated = Truncate("short"); truncated {
		t.Fatal("short string should not be truncated")
	}
}
