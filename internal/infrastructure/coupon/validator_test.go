package coupon

import (
	"path/filepath"
	"testing"

	"github.com/oolio/food-order/internal/infrastructure/config"
	"github.com/oolio/food-order/internal/store"
	"github.com/oolio/food-order/internal/token"
)

// newTestValidator builds a Validator backed by an in-memory store built from
// the given codes. Bypasses disk and WatchReloads — zero external dependencies.
func newTestValidator(t *testing.T, codes []string, discount float64) *Validator {
	t.Helper()
	tokens := make([]uint64, 0, len(codes))
	for _, c := range codes {
		enc, ok := token.Encode(c)
		if !ok {
			t.Fatalf("newTestValidator: invalid code %q", c)
		}
		tokens = append(tokens, enc)
	}
	dbPath := filepath.Join(t.TempDir(), "test.db")
	if err := store.Build(tokens, dbPath); err != nil {
		t.Fatalf("newTestValidator: build store: %v", err)
	}
	cs, err := store.New(dbPath)
	if err != nil {
		t.Fatalf("newTestValidator: load store: %v", err)
	}
	v := &Validator{
		cfg:       config.CouponConfig{StorePath: dbPath, DefaultDiscount: discount},
		storePath: dbPath,
	}
	v.cs.Store(cs)
	return v
}

// ─── Validate ────────────────────────────────────────────────────────────────

func TestValidate_ValidCode(t *testing.T) {
	v := newTestValidator(t, []string{"HAPPYHRS", "FIFTYOFF"}, 10.0)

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
	v := newTestValidator(t, []string{"HAPPYHRS"}, 10.0)

	coupon, err := v.Validate("SUPER100")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if coupon != nil {
		t.Fatalf("expected nil for unknown code, got %+v", coupon)
	}
}

func TestValidate_TooShort(t *testing.T) {
	v := newTestValidator(t, []string{"HAPPYHRS"}, 10.0)

	coupon, err := v.Validate("SHORT")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if coupon != nil {
		t.Fatalf("expected nil for too-short code, got %+v", coupon)
	}
}

func TestValidate_TooLong(t *testing.T) {
	v := newTestValidator(t, []string{"HAPPYHRS"}, 10.0)

	coupon, err := v.Validate("TOOLONGCODE")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if coupon != nil {
		t.Fatalf("expected nil for too-long code, got %+v", coupon)
	}
}

func TestValidate_ExactBoundaryLengths(t *testing.T) {
	v := newTestValidator(t, []string{"ABCDEFGH", "ABCDEFGHIJ"}, 10.0)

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
	v := newTestValidator(t, []string{}, 10.0)

	coupon, err := v.Validate("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if coupon != nil {
		t.Fatalf("expected nil for empty code, got %+v", coupon)
	}
}

func TestValidate_DiscountValuePreserved(t *testing.T) {
	v := newTestValidator(t, []string{"FIFTYOFF"}, 50.0)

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

func TestValidate_CaseInsensitive(t *testing.T) {
	v := newTestValidator(t, []string{"HAPPYHRS"}, 10.0)

	// token.Encode is case-insensitive, so lowercase must resolve to the same token.
	coupon, err := v.Validate("happyhrs")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if coupon == nil {
		t.Fatal("expected lowercase code to be valid (case-insensitive)")
	}
}

// ─── Concurrent access ───────────────────────────────────────────────────────

func TestValidate_ConcurrentReads(t *testing.T) {
	v := newTestValidator(t, []string{"HAPPYHRS"}, 10.0)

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

func TestValidate_ConcurrentReadDuringHotSwap(t *testing.T) {
	v := newTestValidator(t, []string{"HAPPYHRS"}, 10.0)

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

	// Simulate hot-swap writers (swap to a new store pointer concurrently).
	for i := 0; i < 5; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			for j := 0; j < 10; j++ {
				// Build a tiny replacement store and swap it in.
				enc, _ := token.Encode("HAPPYHRS")
				tokens := []uint64{enc}
				dbPath := filepath.Join(t.TempDir(), "swap.db")
				if err := store.Build(tokens, dbPath); err != nil {
					return
				}
				newCS, err := store.New(dbPath)
				if err != nil {
					return
				}
				v.cs.Store(newCS)
			}
		}()
	}

	for i := 0; i < 15; i++ {
		<-done
	}
}
