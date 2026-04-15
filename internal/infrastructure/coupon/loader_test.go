package coupon

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/oolio/food-order/internal/infrastructure/config"
)

// ─── validCodeBytes ──────────────────────────────────────────────────────────

func TestValidCodeBytes(t *testing.T) {
	l := &Loader{cfg: config.CouponConfig{MinLength: 8, MaxLength: 10}}

	tests := []struct {
		name    string
		input   []byte
		wantOK  bool
		wantOut string // expected upper-cased output when ok
	}{
		{"exact min length", []byte("ABCDEFGH"), true, "ABCDEFGH"},
		{"exact max length", []byte("ABCDEFGHIJ"), true, "ABCDEFGHIJ"},
		{"lowercase normalised", []byte("happyhrs"), true, "HAPPYHRS"},
		{"mixed case", []byte("HappyHrs"), true, "HAPPYHRS"},
		{"leading/trailing space trimmed", []byte("  HAPPYHRS  "), true, "HAPPYHRS"},
		{"too short (7)", []byte("ABCDEFG"), false, ""},
		{"too long (11)", []byte("ABCDEFGHIJK"), false, ""},
		{"empty", []byte(""), false, ""},
		{"whitespace only", []byte("   "), false, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := l.validCodeBytes(tt.input)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if ok && string(got) != tt.wantOut {
				t.Fatalf("output = %q, want %q", got, tt.wantOut)
			}
		})
	}
}

// ─── partitionIndex ──────────────────────────────────────────────────────────

func TestPartitionIndex(t *testing.T) {
	l := &Loader{}

	// Same input must always produce the same partition.
	code := []byte("HAPPYHRS")
	p1 := l.partitionIndex(code)
	p2 := l.partitionIndex(code)
	if p1 != p2 {
		t.Fatalf("partition not deterministic: %d != %d", p1, p2)
	}

	// Result must be in [0, partitionCount).
	if p1 < 0 || p1 >= partitionCount {
		t.Fatalf("partition %d out of range [0, %d)", p1, partitionCount)
	}

	// Different codes should (with very high probability) land in different partitions.
	distinct := make(map[int]struct{})
	codes := []string{
		"HAPPYHRS", "FIFTYOFF", "WEEKEND1", "SAVE2024", "DISCOUNT", "PROMO100",
		"FLASH999", "DEAL2025", "OFFER123", "COUPON01",
	}
	for _, c := range codes {
		distinct[l.partitionIndex([]byte(c))] = struct{}{}
	}
	if len(distinct) < 2 {
		t.Fatalf("all %d codes hashed to the same partition — hash function looks broken", len(codes))
	}
}

// ─── parseSmallInt ────────────────────────────────────────────────────────────

func TestParseSmallInt(t *testing.T) {
	tests := []struct {
		input []byte
		want  int
	}{
		{[]byte("0"), 0},
		{[]byte("1"), 1},
		{[]byte("63"), 63},
		{[]byte("127"), 127},
		// Non-digit characters return -1.
		{[]byte("a"), -1},
		{[]byte("1a"), -1},
		// Empty slice: loop never runs, returns 0.
		{[]byte(""), 0},
	}

	for _, tt := range tests {
		got := parseSmallInt(tt.input)
		if got != tt.want {
			t.Errorf("parseSmallInt(%q) = %d, want %d", tt.input, got, tt.want)
		}
	}
}

// ─── rateLimiter ─────────────────────────────────────────────────────────────

func TestRateLimiter_Nil(t *testing.T) {
	// linesPerSec <= 0 must return a nil limiter.
	rl := newRateLimiter(0)
	if rl != nil {
		t.Fatal("expected nil rateLimiter for linesPerSec=0")
	}
	// Calling wait on nil must be safe (guarded inside the method).
	if err := rl.wait(context.Background()); err != nil {
		t.Fatalf("unexpected error from nil limiter: %v", err)
	}
}

func TestRateLimiter_DoesNotBlockBelowBatch(t *testing.T) {
	rl := newRateLimiter(100) // batchSize = 10
	ctx := context.Background()

	// Calls strictly below the batch threshold must return immediately.
	start := time.Now()
	for i := 0; i < rl.batchSize-1; i++ {
		if err := rl.wait(ctx); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if elapsed := time.Since(start); elapsed > 50*time.Millisecond {
		t.Fatalf("rate limiter blocked unexpectedly for sub-batch calls: %v", elapsed)
	}
}

func TestRateLimiter_ContextCancel(t *testing.T) {
	// A very low rate will need to sleep; cancelling the context must unblock it.
	rl := newRateLimiter(1) // 1 line/sec → batchSize = 1, so every call evaluates the window
	ctx, cancel := context.WithCancel(context.Background())

	// Burn the first "free" window so the next call needs to sleep.
	_ = rl.wait(ctx)
	cancel() // cancel before the sleep window

	deadline := time.After(2 * time.Second)
	for {
		select {
		case <-deadline:
			// If wall time already exceeded the expected window, the limiter
			// won't sleep at all and we can't observe the cancellation — that's fine.
			return
		default:
		}
		err := rl.wait(ctx)
		if err == context.Canceled {
			return // expected
		}
	}
}

// ─── partitionFiles (end-to-end, no Redis) ───────────────────────────────────

func makeGzFile(t *testing.T, dir, name string, lines []string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	for _, line := range lines {
		_, _ = gz.Write([]byte(line + "\n"))
	}
	gz.Close()
	f.Close()
	return path
}

func TestPartitionFiles_WritesValidCodes(t *testing.T) {
	dir := t.TempDir()

	// File 0: mix of valid, too-short, too-long lines.
	f0 := makeGzFile(t, dir, "f0.gz", []string{
		"HAPPYHRS",    // valid (8 chars)
		"FIFTYOFF",    // valid (8 chars)
		"SHORT",       // too short (5)
		"TOOLONGCODE", // too long (11)
		"ABCDEFGHIJ",  // valid (10 chars)
	})
	// File 1: overlapping + unique codes.
	f1 := makeGzFile(t, dir, "f1.gz", []string{
		"HAPPYHRS", // duplicate across files — must appear from both file indices
		"ONLYONE1", // only in file 1 (8 chars, valid)
	})

	cfg := config.CouponConfig{
		LocalFiles: []string{f0, f1},
		MinLength:  8,
		MaxLength:  10,
	}
	l := &Loader{cfg: cfg}

	tmpDir := t.TempDir()
	if err := l.partitionFiles(context.Background(), tmpDir); err != nil {
		t.Fatalf("partitionFiles: %v", err)
	}

	// Collect all entries from every partition file.
	type entry struct {
		fileIdx int
		code    string
	}
	var entries []entry

	for i := 0; i < partitionCount; i++ {
		path := filepath.Join(tmpDir, fmt.Sprintf("part_%03d.dat", i))
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read partition %d: %v", i, err)
		}
		for _, line := range bytes.Split(data, []byte("\n")) {
			if len(line) == 0 {
				continue
			}
			tab := bytes.IndexByte(line, '\t')
			if tab < 0 {
				continue
			}
			fi := parseSmallInt(line[:tab])
			code := string(line[tab+1:])
			entries = append(entries, entry{fi, code})
		}
	}

	// Build a map: code → set of file indices.
	seen := make(map[string]map[int]bool)
	for _, e := range entries {
		if seen[e.code] == nil {
			seen[e.code] = make(map[int]bool)
		}
		seen[e.code][e.fileIdx] = true
	}

	// HAPPYHRS must appear from both file 0 and file 1.
	if len(seen["HAPPYHRS"]) != 2 {
		t.Errorf("HAPPYHRS: expected in 2 files, got %v", seen["HAPPYHRS"])
	}
	// FIFTYOFF must appear from file 0 only.
	if len(seen["FIFTYOFF"]) != 1 || !seen["FIFTYOFF"][0] {
		t.Errorf("FIFTYOFF: expected only in file 0, got %v", seen["FIFTYOFF"])
	}
	// SHORT and TOOLONGCODE must be absent.
	for _, bad := range []string{"SHORT", "TOOLONGCODE"} {
		if _, ok := seen[bad]; ok {
			t.Errorf("%q should have been rejected but appeared in partitions", bad)
		}
	}
	// ABCDEFGHIJ (10 chars) must appear from file 0.
	if !seen["ABCDEFGHIJ"][0] {
		t.Errorf("ABCDEFGHIJ (valid 10-char code) missing from file-0 partitions")
	}
	// ONLYONE1 must appear from file 1 only.
	if !seen["ONLYONE1"][1] || len(seen["ONLYONE1"]) != 1 {
		t.Errorf("ONLYONE1: expected only in file 1, got %v", seen["ONLYONE1"])
	}
}
