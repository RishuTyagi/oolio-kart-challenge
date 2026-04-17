package store_test

import (
	"path/filepath"
	"testing"

	"github.com/oolio/food-order/internal/store"
	"github.com/oolio/food-order/internal/token"
)

func buildStore(t *testing.T, codes []string) *store.Store {
	t.Helper()
	tokens := make([]uint64, 0, len(codes))
	for _, c := range codes {
		enc, ok := token.Encode(c)
		if !ok {
			t.Fatalf("buildStore: invalid code %q", c)
		}
		tokens = append(tokens, enc)
	}
	path := filepath.Join(t.TempDir(), "test.db")
	if err := store.Build(tokens, path); err != nil {
		t.Fatalf("Build: %v", err)
	}
	s, err := store.New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s
}

func TestContains_KnownValid(t *testing.T) {
	s := buildStore(t, []string{"HAPPYHRS", "FIFTYOFF", "WEEKEND1"})

	for _, code := range []string{"HAPPYHRS", "FIFTYOFF", "WEEKEND1"} {
		if !s.Contains(code) {
			t.Errorf("Contains(%q) = false, want true", code)
		}
	}
}

func TestContains_CaseInsensitive(t *testing.T) {
	s := buildStore(t, []string{"HAPPYHRS"})

	// Store was built with uppercase; lowercase must still match (token.Encode is case-insensitive).
	if !s.Contains("happyhrs") {
		t.Error("Contains(lowercase) should return true")
	}
}

func TestContains_KnownInvalid(t *testing.T) {
	s := buildStore(t, []string{"HAPPYHRS", "FIFTYOFF"})

	for _, code := range []string{"SUPER100", "NOTVALID", "ABCDEFGH"} {
		if s.Contains(code) {
			t.Errorf("Contains(%q) = true, want false", code)
		}
	}
}

func TestContains_LengthBoundary(t *testing.T) {
	s := buildStore(t, []string{"ABCDEFGH", "ABCDEFGHIJ"}) // min and max length

	if !s.Contains("ABCDEFGH") {
		t.Error("8-char code not found")
	}
	if !s.Contains("ABCDEFGHIJ") {
		t.Error("10-char code not found")
	}
	// 7-char and 11-char must be rejected by token.Encode before even hitting the bloom.
	if s.Contains("ABCDEFG") {
		t.Error("7-char code must be rejected")
	}
	if s.Contains("ABCDEFGHIJK") {
		t.Error("11-char code must be rejected")
	}
}

func TestContains_Empty(t *testing.T) {
	s := buildStore(t, nil)
	if s.Contains("HAPPYHRS") {
		t.Error("empty store must return false for any code")
	}
}

func TestLen(t *testing.T) {
	codes := []string{"HAPPYHRS", "FIFTYOFF", "WEEKEND1"}
	s := buildStore(t, codes)
	if s.Len() != len(codes) {
		t.Errorf("Len() = %d, want %d", s.Len(), len(codes))
	}
}

func TestBuild_DeduplicatesInput(t *testing.T) {
	// Duplicate tokens must be deduplicated.
	enc, _ := token.Encode("HAPPYHRS")
	tokens := []uint64{enc, enc, enc}
	path := filepath.Join(t.TempDir(), "dedup.db")
	if err := store.Build(tokens, path); err != nil {
		t.Fatalf("Build: %v", err)
	}
	s, err := store.New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if s.Len() != 1 {
		t.Errorf("Len() = %d, want 1 after dedup", s.Len())
	}
}

func TestRoundTrip_LargeSet(t *testing.T) {
	// Build a store with many codes and verify all are found.
	const n = 10_000
	rawCodes := make([]string, 0, n)
	tokens := make([]uint64, 0, n)

	// Generate n distinct encodable tokens by varying numeric suffix.
	base := []string{"AAAA", "BBBB", "CCCC", "DDDD", "EEEE"}
	for _, b := range base {
		for i := 0; i < n/len(base); i++ {
			// Create 8-char codes like "AAAA0001"
			suffix := i % 10000
			code := b + string([]byte{
				byte('0' + suffix/1000),
				byte('0' + (suffix/100)%10),
				byte('0' + (suffix/10)%10),
				byte('0' + suffix%10),
			})
			enc, ok := token.Encode(code)
			if !ok {
				continue
			}
			rawCodes = append(rawCodes, code)
			tokens = append(tokens, enc)
		}
	}

	path := filepath.Join(t.TempDir(), "large.db")
	if err := store.Build(tokens, path); err != nil {
		t.Fatalf("Build: %v", err)
	}
	s, err := store.New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// All inserted codes must be found.
	misses := 0
	for _, code := range rawCodes {
		if !s.Contains(code) {
			misses++
		}
	}
	if misses > 0 {
		t.Errorf("%d/%d codes not found after round-trip", misses, len(rawCodes))
	}
}
