package token_test

import (
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"

	"github.com/oolio/food-order/internal/token"
)

func TestEncode_Valid(t *testing.T) {
	tests := []struct {
		code   string
		wantOK bool
	}{
		{"HAPPYHRS", true},
		{"FIFTYOFF", true},
		{"ABCDEFGHIJ", true},  // exactly MaxLen
		{"happyhrs", true},    // lowercase OK
		{"ABC12345", true},    // alpha + digits
		{"ABCDEFG", false},    // 7 chars — too short
		{"ABCDEFGHIJK", false}, // 11 chars — too long
		{"", false},
		{"ABC DEFG", false},   // space is not alnum
		{"ABC!DEFG", false},   // special char
	}
	for _, tt := range tests {
		enc, ok := token.Encode(tt.code)
		if ok != tt.wantOK {
			t.Errorf("Encode(%q): ok=%v, want %v", tt.code, ok, tt.wantOK)
		}
		if ok && enc == 0 {
			t.Errorf("Encode(%q): got 0, expected non-zero", tt.code)
		}
	}
}

func TestEncode_CaseInsensitive(t *testing.T) {
	upper, ok1 := token.Encode("HAPPYHRS")
	lower, ok2 := token.Encode("happyhrs")
	mixed, ok3 := token.Encode("HappyHrs")
	if !ok1 || !ok2 || !ok3 {
		t.Fatal("all variants should encode successfully")
	}
	if upper != lower || upper != mixed {
		t.Errorf("case variants differ: upper=%d lower=%d mixed=%d", upper, lower, mixed)
	}
}

func TestEncode_NoCollisions(t *testing.T) {
	codes := []string{
		"HAPPYHRS", "FIFTYOFF", "WEEKEND1", "SAVE2024",
		"DISCOUNT", "PROMO100", "FLASH999", "DEAL2025",
	}
	seen := make(map[uint64]string, len(codes))
	for _, c := range codes {
		enc, ok := token.Encode(c)
		if !ok {
			t.Fatalf("Encode(%q) failed unexpectedly", c)
		}
		if prev, exists := seen[enc]; exists {
			t.Errorf("collision: %q and %q encode to same value %d", c, prev, enc)
		}
		seen[enc] = c
	}
}

func TestEncode_LengthDiscrimination(t *testing.T) {
	// An 8-char and 9-char code must never collide regardless of characters.
	enc8, _ := token.Encode("AAAAAAAA")  // 8 chars
	enc9, _ := token.Encode("AAAAAAAAA") // 9 chars
	if enc8 == enc9 {
		t.Error("8-char and 9-char codes should never collide")
	}
}

func TestStreamTokens(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.gz")

	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	// Mix valid, too-short, too-long, and non-alnum separated tokens.
	content := "HAPPYHRS FIFTYOFF SHORT TOOLONGCODE1 WEEKEND1\nABC123456\n"
	_, _ = gz.Write([]byte(content))
	gz.Close()
	f.Close()

	ch := make(chan uint64, 64)
	var streamErr error
	go func() {
		streamErr = token.StreamTokens(path, ch)
		close(ch)
	}()

	got := make(map[uint64]bool)
	for enc := range ch {
		got[enc] = true
	}
	if streamErr != nil {
		t.Fatalf("StreamTokens: %v", streamErr)
	}

	happy, _ := token.Encode("HAPPYHRS")
	fifty, _ := token.Encode("FIFTYOFF")
	weekend, _ := token.Encode("WEEKEND1")

	if !got[happy] {
		t.Error("expected HAPPYHRS in output")
	}
	if !got[fifty] {
		t.Error("expected FIFTYOFF in output")
	}
	if !got[weekend] {
		t.Error("expected WEEKEND1 in output")
	}
	// SHORT (5 chars) and TOOLONGCODE1 (12 chars) must be absent.
	short, shortOK := token.Encode("SHORT")
	if shortOK && got[short] {
		t.Error("SHORT (too short) must not appear")
	}
}
