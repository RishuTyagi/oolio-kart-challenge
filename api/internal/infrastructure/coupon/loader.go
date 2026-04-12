package coupon

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"log"
	"math/bits"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/cespare/xxhash/v2"
	"github.com/oolio/food-order/internal/infrastructure/config"
	"github.com/redis/go-redis/v9"
)

const (
	partitionCount   = 128
	partitionBufSize = 1 << 20
	redisBatchSize   = 500
)

// Loader streams the coupon source files, partitions the codes to bound
// memory, aggregates per-partition counts, and writes valid coupons to Redis.
type Loader struct {
	cfg config.CouponConfig
	rdb *redis.Client
}

func NewLoader(cfg config.CouponConfig, rdb *redis.Client) *Loader {
	return &Loader{cfg: cfg, rdb: rdb}
}

// Run is the main entry point for the coupon-loader job.
// It avoids a global in-memory counts map by partitioning coupon codes
// into temporary files, then aggregating each partition independently.
func (l *Loader) Run(ctx context.Context) error {
	n := len(l.cfg.LocalFiles)
	if n == 0 {
		return fmt.Errorf("no coupon source files configured")
	}
	if n > 64 {
		return fmt.Errorf("too many source files: at most 64 supported")
	}

	log.Printf("coupon-loader: reading %d local file(s)", n)

	tmpDir, err := os.MkdirTemp("", "coupon-partitions-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	if err := l.partitionFiles(ctx, tmpDir); err != nil {
		return err
	}

	return l.processPartitions(ctx, tmpDir)
}

func (l *Loader) partitionFiles(ctx context.Context, tmpDir string) error {
	writers := make([]*bufio.Writer, partitionCount)
	files := make([]*os.File, partitionCount)

	for i := 0; i < partitionCount; i++ {
		path := filepath.Join(tmpDir, fmt.Sprintf("part_%03d.dat", i))
		f, err := os.Create(path)
		if err != nil {
			return fmt.Errorf("create partition %d: %w", i, err)
		}
		files[i] = f
		writers[i] = bufio.NewWriterSize(f, partitionBufSize)
	}

	defer func() {
		for i := 0; i < partitionCount; i++ {
			writers[i].Flush()
			files[i].Close()
		}
	}()

	for idx := range l.cfg.LocalFiles {
		if err := l.streamAndPartitionFile(ctx, idx, writers); err != nil {
			return err
		}
	}

	return nil
}

func (l *Loader) streamAndPartitionFile(ctx context.Context, idx int, writers []*bufio.Writer) error {
	rc, err := l.openLocal(idx)
	if err != nil {
		return err
	}
	defer rc.Close()

	rl := newRateLimiter(l.cfg.MaxLinesPerSec)
	reader := bufio.NewReaderSize(rc, partitionBufSize)

	// Pre-compute "fileIdx\t" once so the hot loop has zero allocations.
	idxPrefix := strconv.AppendInt(nil, int64(idx), 10)
	idxPrefix = append(idxPrefix, '\t')

	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			line = bytes.TrimRight(line, "\r\n")
			code, ok := l.validCodeBytes(line)
			if ok {
				p := l.partitionIndex(code)
				writers[p].Write(idxPrefix)
				writers[p].Write(code)
				writers[p].WriteByte('\n')
			}
			if err := rl.wait(ctx); err != nil {
				return err
			}
		}

		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (l *Loader) openLocal(idx int) (io.ReadCloser, error) {
	path := l.cfg.LocalFiles[idx]
	log.Printf("coupon-loader: opening local file %q", path)

	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	gz, err := gzip.NewReader(f)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("gzip reader: %w", err)
	}

	return &gzipReadCloser{gz: gz, f: f}, nil
}

func (l *Loader) validCodeBytes(line []byte) ([]byte, bool) {
	code := bytes.TrimSpace(line)
	if len(code) < l.cfg.MinLength || len(code) > l.cfg.MaxLength {
		return nil, false
	}
	return bytes.ToUpper(code), true
}

func (l *Loader) partitionIndex(code []byte) int {
	return int(xxhash.Sum64(code) % partitionCount)
}

func (l *Loader) processPartitions(ctx context.Context, tmpDir string) error {
	tmpKey := l.cfg.RedisKey + ":loading"
	if err := l.rdb.Del(ctx, tmpKey).Err(); err != nil {
		return fmt.Errorf("delete temp redis key: %w", err)
	}

	workers := l.cfg.Workers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}

	errCh := make(chan error, workers)
	fileCh := make(chan string, partitionCount)
	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for path := range fileCh {
				if ctx.Err() != nil {
					return
				}
				if err := l.processPartition(ctx, tmpKey, path); err != nil {
					select {
					case errCh <- err:
					default:
					}
					return
				}
			}
		}()
	}

	for i := 0; i < partitionCount; i++ {
		fileCh <- filepath.Join(tmpDir, fmt.Sprintf("part_%03d.dat", i))
	}
	close(fileCh)
	wg.Wait()
	close(errCh)

	if err := <-errCh; err != nil {
		return err
	}

	if err := l.rdb.Rename(ctx, tmpKey, l.cfg.RedisKey).Err(); err != nil {
		return fmt.Errorf("rename %q → %q: %w", tmpKey, l.cfg.RedisKey, err)
	}

	// Notify running API instances to reload their in-memory cache.
	if err := l.rdb.Publish(ctx, l.cfg.RedisKey+":reload", "").Err(); err != nil {
		log.Printf("coupon-loader: failed to publish reload signal: %v", err)
	}

	log.Printf("coupon-loader: done; wrote valid codes to Redis key %q", l.cfg.RedisKey)
	return nil
}

func (l *Loader) processPartition(ctx context.Context, tmpKey, partFile string) error {
	file, err := os.Open(partFile)
	if err != nil {
		return err
	}
	defer file.Close()

	reader := bufio.NewReaderSize(file, partitionBufSize)

	// Bit i is set when the code appeared in source file i; OR-ing is idempotent
	// so duplicates within a file are collapsed automatically.
	fileMask := make(map[string]uint64, 128_000)

	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			line = bytes.TrimRight(line, "\r\n")
			if tab := bytes.IndexByte(line, '\t'); tab > 0 {
				fileIdx := parseSmallInt(line[:tab])
				if code := string(line[tab+1:]); code != "" && fileIdx < 64 {
					fileMask[code] |= 1 << uint(fileIdx)
				}
			}
		}

		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}

	pipe := l.rdb.Pipeline()
	count := 0

	for code, mask := range fileMask {
		if bits.OnesCount64(mask) < l.cfg.MinFiles {
			continue
		}
		pipe.HSet(ctx, tmpKey, code, l.cfg.DefaultDiscount)
		count++

		if count >= redisBatchSize {
			if _, err := pipe.Exec(ctx); err != nil {
				return err
			}
			pipe = l.rdb.Pipeline()
			count = 0
		}
	}

	if count > 0 {
		if _, err := pipe.Exec(ctx); err != nil {
			return err
		}
	}

	return nil
}

// parseSmallInt converts a small decimal byte slice (e.g. "2") to int without
// allocating a string. File indices are always in [0, 63] so overflow is not a concern.
func parseSmallInt(b []byte) int {
	n := 0
	for _, c := range b {
		if c < '0' || c > '9' {
			return -1
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// rateLimiter is a simple token bucket that caps the reader throughput.
// It keeps the hot path minimal and only sleeps occasionally.
type rateLimiter struct {
	linesPerSec int
	batchSize   int
	start       time.Time
	count       int
}

func newRateLimiter(linesPerSec int) *rateLimiter {
	if linesPerSec <= 0 {
		return nil
	}
	batch := linesPerSec / 10
	if batch < 1 {
		batch = 1
	}
	return &rateLimiter{
		linesPerSec: linesPerSec,
		batchSize:   batch,
		start:       time.Now(),
	}
}

func (r *rateLimiter) wait(ctx context.Context) error {
	if r == nil {
		return nil
	}
	r.count++
	if r.count%r.batchSize != 0 {
		return nil
	}
	expected := time.Duration(float64(time.Second) * float64(r.count) / float64(r.linesPerSec))
	if sleep := expected - time.Since(r.start); sleep > 0 {
		select {
		case <-time.After(sleep):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// gzipReadCloser wraps gzip.Reader + underlying ReadCloser so both are closed.
type gzipReadCloser struct {
	gz *gzip.Reader
	f  io.Closer
}

func (g *gzipReadCloser) Read(p []byte) (int, error) { return g.gz.Read(p) }
func (g *gzipReadCloser) Close() error {
	gzErr := g.gz.Close()
	fErr := g.f.Close()
	if gzErr != nil {
		return gzErr
	}
	return fErr
}
