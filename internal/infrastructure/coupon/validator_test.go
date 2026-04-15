package coupon

import (
	"sync"
	"testing"

	"github.com/oolio/food-order/internal/infrastructure/config"
)

// newTestValidator builds a Validator with a pre-populated in-memory map.
// It bypasses Redis so these tests have zero external dependencies.
func newTestValidator(codes map[string]float64, minLen, maxLen int) *Validator {
	return &Validator{
		mu:    sync.RWMutex{},
		valid: codes,
		cfg: config.CouponConfig{
			MinLength: minLen,
			MaxLength: maxLen,
		},
	}
}

// ─── Validate ────────────────────────────────────────────────────────────────

func TestValidate_ValidCode(t *testing.T) {
	v := newTestValidator(map[string]float64{
		"HAPPYHRS": 10.0,
		"FIFTYOFF": 50.0,
	}, 8, 10)

	coupon, err := v.Validate("HAPPYHRS")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if coupon == nil {
		t.Fatal("expected non-nil coupon")
	}
	if coupon.Code != "HAPPYHRS" {
		t.Errorf("Code = %q, want %q", coupon.Code, "HAPPYHRS")
	}
	if coupon.DiscountPct != 10.0 {
		t.Errorf("DiscountPct = %v, want 10.0", coupon.DiscountPct)
	}
}

func TestValidate_UnknownCode(t *testing.T) {
	v := newTestValidator(map[string]float64{"HAPPYHRS": 10.0}, 8, 10)

	coupon, err := v.Validate("SUPER100")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if coupon != nil {
		t.Fatalf("expected nil coupon for unknown code, got %+v", coupon)
	}
}

func TestValidate_TooShort(t *testing.T) {
	v := newTestValidator(map[string]float64{"SHORT": 10.0}, 8, 10)

	// "SHORT" is 5 chars — below MinLength=8, must be rejected even if it's in the map.
	coupon, err := v.Validate("SHORT")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if coupon != nil {
		t.Fatalf("expected nil for too-short code, got %+v", coupon)
	}
}

func TestValidate_TooLong(t *testing.T) {
	v := newTestValidator(map[string]float64{"TOOLONGCODE": 10.0}, 8, 10)

	// "TOOLONGCODE" is 11 chars — above MaxLength=10, must be rejected.
	coupon, err := v.Validate("TOOLONGCODE")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if coupon != nil {
		t.Fatalf("expected nil for too-long code, got %+v", coupon)
	}
}

func TestValidate_ExactBoundaryLengths(t *testing.T) {
	v := newTestValidator(map[string]float64{
		"ABCDEFGH":   10.0, // exactly MinLength (8)
		"ABCDEFGHIJ": 10.0, // exactly MaxLength (10)
	}, 8, 10)

	for _, code := range []string{"ABCDEFGH", "ABCDEFGHIJ"} {
		coupon, err := v.Validate(code)
		if err != nil {
			t.Fatalf("%q: unexpected error: %v", code, err)
		}
		if coupon == nil {
			t.Fatalf("%q: expected valid coupon at boundary length", code)
		}
	}
}

func TestValidate_EmptyCode(t *testing.T) {
	v := newTestValidator(map[string]float64{}, 8, 10)

	coupon, err := v.Validate("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if coupon != nil {
		t.Fatalf("expected nil for empty code, got %+v", coupon)
	}
}

func TestValidate_DiscountValuePreserved(t *testing.T) {
	v := newTestValidator(map[string]float64{"FIFTYOFF": 50.0}, 8, 10)

	coupon, err := v.Validate("FIFTYOFF")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if coupon == nil {
		t.Fatal("expected non-nil coupon")
	}
	if coupon.DiscountPct != 50.0 {
		t.Errorf("DiscountPct = %v, want 50.0", coupon.DiscountPct)
	}
}

// ─── Concurrent access ───────────────────────────────────────────────────────

func TestValidate_ConcurrentReads(t *testing.T) {
	v := newTestValidator(map[string]float64{"HAPPYHRS": 10.0}, 8, 10)

	done := make(chan struct{})
	for i := 0; i < 20; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			for j := 0; j < 100; j++ {
				_, _ = v.Validate("HAPPYHRS")
			}
		}()
	}
	for i := 0; i < 20; i++ {
		<-done
	}
}

func TestValidate_ConcurrentReadWrite(t *testing.T) {
	// Simulate hot-reload (Reload replaces v.valid under a write lock) while
	// Validate is called from reader goroutines.
	v := newTestValidator(map[string]float64{"HAPPYHRS": 10.0}, 8, 10)

	done := make(chan struct{})

	// Readers
	for i := 0; i < 10; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			for j := 0; j < 50; j++ {
				_, _ = v.Validate("HAPPYHRS")
			}
		}()
	}

	// Writers (simulate Reload replacing the map)
	for i := 0; i < 5; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			for j := 0; j < 20; j++ {
				fresh := map[string]float64{"HAPPYHRS": 10.0, "FIFTYOFF": 50.0}
				v.mu.Lock()
				v.valid = fresh
				v.mu.Unlock()
			}
		}()
	}

	for i := 0; i < 15; i++ {
		<-done
	}
}
