package coupon

import (
	"compress/gzip"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/oolio/food-order/internal/infrastructure/config"
	"github.com/oolio/food-order/internal/token"
)

// makeGzFile creates a gzip file containing the given lines.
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

// readBinTokens reads all uint64 values from a binary partition file.
func readBinTokens(t *testing.T, path string) map[uint64]bool {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	m := make(map[uint64]bool)
	for i := 0; i+8 <= len(data); i += 8 {
		m[binary.LittleEndian.Uint64(data[i:])] = true
	}
	return m
}

// ─── partitionOf ─────────────────────────────────────────────────────────────

func TestPartitionOf_Deterministic(t *testing.T) {
	enc := uint64(0xdeadbeefcafe1234)
	if p1, p2 := partitionOf(enc), partitionOf(enc); p1 != p2 {
		t.Fatalf("partitionOf not deterministic: %d != %d", p1, p2)
	}
}

func TestPartitionOf_Range(t *testing.T) {
	for i := uint64(0); i < 10000; i++ {
		p := partitionOf(i * 0x9e3779b97f4a7c15)
		if p < 0 || p >= numPartitions {
			t.Fatalf("partitionOf(%d) = %d, out of range [0, %d)", i, p, numPartitions)
		}
	}
}

func TestPartitionOf_Distribution(t *testing.T) {
	distinct := make(map[int]bool)
	for i := uint64(0); i < 1000; i++ {
		distinct[partitionOf(i*0x9e3779b97f4a7c15)] = true
	}
	if len(distinct) < 200 {
		t.Fatalf("poor distribution: only %d distinct partitions from 1000 inputs", len(distinct))
	}
}

// ─── fanOut ───────────────────────────────────────────────────────────────────

func TestFanOut_WritesPartitionFiles(t *testing.T) {
	dir := t.TempDir()
	f0 := makeGzFile(t, dir, "f0.gz", []string{
		"HAPPYHRS",    // valid 8-char
		"SHORT",       // too short — must be excluded
		"TOOLONGCODE", // too long — must be excluded
	})
	f1 := makeGzFile(t, dir, "f1.gz", []string{
		"HAPPYHRS", // same code as f0
		"FIFTYOFF",
	})

	l := &Loader{cfg: config.CouponConfig{LocalFiles: []string{f0, f1}}}
	tmpDir := t.TempDir()
	if err := l.fanOut(context.Background(), tmpDir); err != nil {
		t.Fatalf("fanOut: %v", err)
	}

	// Find the partition for HAPPYHRS and verify it appears in both file-0 and file-1 bins.
	enc, _ := token.Encode("HAPPYHRS")
	p := partitionOf(enc)

	f0Tokens := readBinTokens(t, partPath(tmpDir, 0, p))
	f1Tokens := readBinTokens(t, partPath(tmpDir, 1, p))

	if !f0Tokens[enc] {
		t.Errorf("HAPPYHRS not found in file-0 partition %d", p)
	}
	if !f1Tokens[enc] {
		t.Errorf("HAPPYHRS not found in file-1 partition %d", p)
	}

	// SHORT must not appear in any partition (token.Encode rejects it).
	_, shortOK := token.Encode("SHORT")
	if shortOK {
		t.Fatal("SHORT should not encode (too short)")
	}
}

// ─── mergeAtLeastN ────────────────────────────────────────────────────────────

func TestMergeAtLeastN_Basic(t *testing.T) {
	a, _ := token.Encode("HAPPYHRS") // in 2/3 files → valid
	b, _ := token.Encode("ONLYONE1") // in 1/3 files → invalid
	c, _ := token.Encode("FIFTYOFF") // in 3/3 files → valid

	sets := [][]uint64{
		{a, c},
		{a, b, c},
		{c},
	}
	for i := range sets {
		sort.Slice(sets[i], func(x, y int) bool { return sets[i][x] < sets[i][y] })
	}

	result := mergeAtLeastN(sets, 2)
	found := make(map[uint64]bool, len(result))
	for _, v := range result {
		found[v] = true
	}

	if !found[a] {
		t.Error("HAPPYHRS (2 files) should be valid")
	}
	if found[b] {
		t.Error("ONLYONE1 (1 file) should be invalid")
	}
	if !found[c] {
		t.Error("FIFTYOFF (3 files) should be valid")
	}
}

func TestMergeAtLeastN_EmptySets(t *testing.T) {
	result := mergeAtLeastN([][]uint64{{}, {}, {}}, 2)
	if len(result) != 0 {
		t.Errorf("expected empty result, got %d elements", len(result))
	}
}
