package coupon

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/oolio/food-order/internal/infrastructure/config"
	"github.com/oolio/food-order/internal/store"
	"github.com/oolio/food-order/internal/token"
)


const (
	numPartitions = 256
	writeBufSz    = 32 << 10 // 32 KB per partition writer
)

// Loader runs the offline 3-phase coupon intersection batch job.
// No external dependencies — reads gz files, writes coupons.db.
type Loader struct {
	cfg config.CouponConfig
}

func NewLoader(cfg config.CouponConfig) *Loader {
	return &Loader{cfg: cfg}
}

// Run executes the 3-phase pipeline:
//
//	Phase 1 — fan-out: stream each gz file concurrently, encode tokens to
//	           uint64, write to per-(fileIdx, partition) binary files.
//	Phase 2 — intersect: per partition, sort + deduplicate each file's set,
//	           then N-way merge to find tokens in ≥ MinFiles files.
//	Phase 3 — build: global sort + dedup, bloom filter, write coupons.db.
func (l *Loader) Run(ctx context.Context) error {
	n := len(l.cfg.LocalFiles)
	if n == 0 {
		return fmt.Errorf("no coupon source files configured")
	}

	tmpDir, err := os.MkdirTemp("", "coupon-batch-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	log.Printf("coupon-loader: phase 1 — partitioning %d file(s) → %d buckets each", n, numPartitions)
	t1 := time.Now()
	if err := l.fanOut(ctx, tmpDir); err != nil {
		return fmt.Errorf("phase 1: %w", err)
	}
	log.Printf("coupon-loader: phase 1 done (%s)", time.Since(t1).Round(time.Second))

	log.Printf("coupon-loader: phase 2 — intersecting (minFiles=%d)", l.cfg.MinFiles)
	t2 := time.Now()
	allValid, err := l.intersect(ctx, tmpDir, n)
	if err != nil {
		return fmt.Errorf("phase 2: %w", err)
	}
	log.Printf("coupon-loader: phase 2 done (%s) — %d valid candidates", time.Since(t2).Round(time.Second), len(allValid))

	log.Printf("coupon-loader: phase 3 — building store → %s", l.cfg.StorePath)
	t3 := time.Now()
	if err := store.Build(allValid, l.cfg.StorePath); err != nil {
		return fmt.Errorf("phase 3: %w", err)
	}
	log.Printf("coupon-loader: phase 3 done (%s)", time.Since(t3).Round(time.Second))

	return nil
}

// ─── Phase 1: fan-out ─────────────────────────────────────────────────────────

// fanOut processes all source files concurrently. Each file fi writes encoded
// tokens to tmpDir/part_<fi>_<partition>.bin as raw uint64 little-endian.
func (l *Loader) fanOut(ctx context.Context, tmpDir string) error {
	var (
		errOnce sync.Once
		fanErr  error
		wg      sync.WaitGroup
	)
	for fi, path := range l.cfg.LocalFiles {
		wg.Add(1)
		go func(fi int, path string) {
			defer wg.Done()
			if err := l.fanOutFile(ctx, fi, path, tmpDir); err != nil {
				errOnce.Do(func() { fanErr = fmt.Errorf("file %d (%s): %w", fi, path, err) })
			}
		}(fi, path)
	}
	wg.Wait()
	return fanErr
}

func (l *Loader) fanOutFile(ctx context.Context, fileIdx int, path, tmpDir string) error {
	handles := make([]*os.File, numPartitions)
	writers := make([]*bufio.Writer, numPartitions)
	for p := range handles {
		f, err := os.Create(partPath(tmpDir, fileIdx, p))
		if err != nil {
			return fmt.Errorf("create partition %d: %w", p, err)
		}
		handles[p] = f
		writers[p] = bufio.NewWriterSize(f, writeBufSz)
	}
	defer func() {
		for _, h := range handles {
			if h != nil {
				_ = h.Close()
			}
		}
	}()

	ch := make(chan uint64, 1<<16)
	errCh := make(chan error, 1)
	go func() {
		errCh <- token.StreamTokens(path, ch)
		close(ch)
	}()

	var raw [8]byte
	for enc := range ch {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		p := partitionOf(enc)
		binary.LittleEndian.PutUint64(raw[:], enc)
		if _, err := writers[p].Write(raw[:]); err != nil {
			return err
		}
	}
	if err := <-errCh; err != nil {
		return err
	}

	for p, w := range writers {
		if err := w.Flush(); err != nil {
			return err
		}
		if err := handles[p].Close(); err != nil {
			return err
		}
		handles[p] = nil
	}
	return nil
}

// ─── Phase 2: intersect ───────────────────────────────────────────────────────

func (l *Loader) intersect(ctx context.Context, tmpDir string, nFiles int) ([]uint64, error) {
	workers := l.cfg.Workers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}

	partCh := make(chan int, numPartitions)
	for p := 0; p < numPartitions; p++ {
		partCh <- p
	}
	close(partCh)

	type batch struct{ tokens []uint64 }
	resultCh := make(chan batch, workers*2)

	var (
		wg      sync.WaitGroup
		errOnce sync.Once
		intErr  error
	)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range partCh {
				if ctx.Err() != nil {
					return
				}
				valid, err := l.intersectPartition(p, tmpDir, nFiles)
				if err != nil {
					errOnce.Do(func() { intErr = fmt.Errorf("partition %d: %w", p, err) })
					return
				}
				if len(valid) > 0 {
					resultCh <- batch{valid}
				}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(resultCh)
	}()

	var all []uint64
	for b := range resultCh {
		all = append(all, b.tokens...)
	}
	return all, intErr
}

func (l *Loader) intersectPartition(p int, tmpDir string, nFiles int) ([]uint64, error) {
	sets := make([][]uint64, nFiles)
	for fi := 0; fi < nFiles; fi++ {
		s, err := readPartBin(partPath(tmpDir, fi, p))
		if err != nil {
			return nil, err
		}
		sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
		sets[fi] = dedupSorted(s)
	}
	return mergeAtLeastN(sets, l.cfg.MinFiles), nil
}

// mergeAtLeastN returns tokens present in ≥ minFiles of the sorted,
// deduplicated input sets. O(sum of all set lengths).
func mergeAtLeastN(sets [][]uint64, minFiles int) []uint64 {
	indices := make([]int, len(sets))
	var result []uint64

	for {
		min := ^uint64(0)
		active := 0
		for i, s := range sets {
			if indices[i] < len(s) {
				active++
				if s[indices[i]] < min {
					min = s[indices[i]]
				}
			}
		}
		if active == 0 {
			break
		}
		count := 0
		for i, s := range sets {
			if indices[i] < len(s) && s[indices[i]] == min {
				count++
				indices[i]++
			}
		}
		if count >= minFiles {
			result = append(result, min)
		}
	}
	return result
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func readPartBin(path string) ([]uint64, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	n := int(fi.Size() / 8)
	if n == 0 {
		return nil, nil
	}
	result := make([]uint64, n)
	rd := bufio.NewReaderSize(f, 1<<20)
	var buf [8]byte
	for i := range result {
		if _, err := io.ReadFull(rd, buf[:]); err != nil {
			return nil, fmt.Errorf("read %s[%d]: %w", path, i, err)
		}
		result[i] = binary.LittleEndian.Uint64(buf[:])
	}
	return result, nil
}

// partitionOf routes an encoded token to a partition index [0, numPartitions).
func partitionOf(enc uint64) int {
	h := enc ^ (enc >> 33)
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	return int(h & (numPartitions - 1))
}

func partPath(tmpDir string, fileIdx, partition int) string {
	return filepath.Join(tmpDir, fmt.Sprintf("part_%d_%03d.bin", fileIdx, partition))
}

func dedupSorted(s []uint64) []uint64 {
	if len(s) == 0 {
		return s
	}
	n := 1
	for i := 1; i < len(s); i++ {
		if s[i] != s[i-1] {
			s[n] = s[i]
			n++
		}
	}
	return s[:n]
}

