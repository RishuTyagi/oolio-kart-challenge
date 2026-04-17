package store

import (
	"encoding/binary"
	"fmt"
	"os"
	"sort"

	"github.com/oolio/food-order/internal/token"
)

// File format (little-endian):
//
//	[magic  4B] 0x4B415254 ("KART")
//	[count  8B] number of uint64 tokens
//	[tokens ...] count × 8 bytes, sorted ascending

const magic = uint32(0x4B415254) // "KART"

// Store is an immutable, read-only coupon validator.
// Safe for concurrent use with zero allocations on the hot path.
type Store struct {
	tokens []uint64
}

// New loads a Store from path.
func New(path string) (*Store, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) < 12 {
		return nil, fmt.Errorf("store: file too short")
	}
	if binary.LittleEndian.Uint32(data[0:]) != magic {
		return nil, fmt.Errorf("store: bad magic — not a coupons.db file")
	}
	count := int(binary.LittleEndian.Uint64(data[4:]))
	if len(data) < 12+count*8 {
		return nil, fmt.Errorf("store: truncated (need %d token bytes)", count*8)
	}
	tokens := make([]uint64, count)
	for i := range tokens {
		tokens[i] = binary.LittleEndian.Uint64(data[12+i*8:])
	}
	return &Store{tokens: tokens}, nil
}

// Contains reports whether code is a valid coupon.
// Binary search over sorted uint64 array: ~300–400 ns for 10M entries.
// Zero allocations.
func (s *Store) Contains(code string) bool {
	enc, ok := token.Encode(code)
	if !ok {
		return false
	}
	i := sort.Search(len(s.tokens), func(i int) bool { return s.tokens[i] >= enc })
	return i < len(s.tokens) && s.tokens[i] == enc
}

// Len returns the number of valid coupons in the store.
func (s *Store) Len() int { return len(s.tokens) }

// Build writes a Store file from tokens.
// Tokens need not be pre-sorted or deduplicated; Build handles both.
// Writes atomically via a temp file + rename to avoid partial reads.
func Build(tokens []uint64, path string) error {
	sort.Slice(tokens, func(i, j int) bool { return tokens[i] < tokens[j] })
	tokens = dedupSorted(tokens)

	buf := make([]byte, 4+8+len(tokens)*8)
	binary.LittleEndian.PutUint32(buf[0:], magic)
	binary.LittleEndian.PutUint64(buf[4:], uint64(len(tokens)))
	for i, t := range tokens {
		binary.LittleEndian.PutUint64(buf[12+i*8:], t)
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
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
