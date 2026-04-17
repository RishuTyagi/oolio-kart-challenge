package token

import (
	"bufio"
	"compress/gzip"
	"io"
	"os"
)

const (
	MinLen = 8
	MaxLen = 10
)

// Encode converts an 8–10 char alphanumeric string to a unique uint64 via
// base-37 positional encoding. Case-insensitive: 'a'–'z' maps identically to
// 'A'–'Z'. Returns (0, false) for any invalid input.
func Encode(s string) (uint64, bool) {
	n := len(s)
	if n < MinLen || n > MaxLen {
		return 0, false
	}
	var v uint64
	for i := 0; i < n; i++ {
		c := s[i]
		var idx uint64
		switch {
		case c >= 'A' && c <= 'Z':
			idx = uint64(c-'A') + 1 // 1–26
		case c >= 'a' && c <= 'z':
			idx = uint64(c-'a') + 1 // 1–26 (same as uppercase)
		case c >= '0' && c <= '9':
			idx = uint64(c-'0') + 27 // 27–36
		default:
			return 0, false
		}
		v = v*37 + idx
	}
	return v, true
}

// StreamTokens opens path (gzip-compressed), scans for all 8–10 char
// alphanumeric runs, encodes each to uint64, and sends on ch.
// Runs synchronously; start in a goroutine and drain ch concurrently.
func StreamTokens(path string, ch chan<- uint64) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(bufio.NewReaderSize(f, 1<<20))
	if err != nil {
		return err
	}
	defer gz.Close()

	rd := bufio.NewReaderSize(gz, 1<<20)

	var buf [MaxLen]byte
	n := 0
	overflow := false

	flush := func() {
		if !overflow && n >= MinLen {
			if enc, ok := Encode(string(buf[:n])); ok {
				ch <- enc
			}
		}
		n = 0
		overflow = false
	}

	for {
		b, err := rd.ReadByte()
		if err != nil {
			flush()
			if err == io.EOF {
				return nil
			}
			return err
		}
		alnum := (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9')
		if alnum {
			if n < MaxLen {
				buf[n] = b
			} else {
				overflow = true
			}
			n++
		} else {
			flush()
		}
	}
}
