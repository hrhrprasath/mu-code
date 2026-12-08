package filectx

import "testing"

func TestEstimateTokens(t *testing.T) {
	if got := EstimateTokens("hello world"); got != 3 {
		t.Fatalf("EstimateTokens('hello world') = %d, want 3", got)
	}
	if got := EstimateTokens(""); got != 0 {
		t.Fatalf("EstimateTokens('') = %d, want 0", got)
	}
}

func TestLooksBinary(t *testing.T) {
	if LooksBinary([]byte("plain text file\nwith lines\n")) {
		t.Fatal("plain text wrongly flagged as binary")
	}
	if !LooksBinary([]byte{0x00, 0x01, 0x02}) {
		t.Fatal("NUL bytes not flagged as binary")
	}
	if !LooksBinary([]byte{0x7f, 0x7f, 0x00}) {
		t.Fatal("binary sniff failed")
	}
	if LooksBinary(nil) {
		t.Fatal("empty buffer flagged as binary")
	}
}
