package coupon

import (
	"context"
	"fmt"
	"log"
	"os"
	"sync/atomic"
	"time"

	"github.com/oolio/food-order/internal/domain"
	"github.com/oolio/food-order/internal/infrastructure/config"
	"github.com/oolio/food-order/internal/store"
)

const hotSwapInterval = 30 * time.Second

// Validator validates coupon codes against an in-memory coupon store.
// The store is loaded from disk at startup and hot-swapped atomically when
// the backing file changes — zero downtime, no locks on the hot path.
type Validator struct {
	cs        atomic.Pointer[store.Store]
	cfg       config.CouponConfig
	storePath string
}

func NewValidator(cfg config.CouponConfig) (*Validator, error) {
	cs, err := store.New(cfg.StorePath)
	if err != nil {
		return nil, fmt.Errorf("load coupon store %q: %w", cfg.StorePath, err)
	}
	v := &Validator{cfg: cfg, storePath: cfg.StorePath}
	v.cs.Store(cs)
	log.Printf("coupon validator: loaded %d valid codes from %s", cs.Len(), cfg.StorePath)
	return v, nil
}

// Validate returns the coupon if code is valid, (nil, nil) if not.
// Hot path: atomic pointer load + bloom test + binary search — no locks, no allocations.
func (v *Validator) Validate(code string) (*domain.Coupon, error) {
	cs := v.cs.Load()
	if cs == nil || !cs.Contains(code) {
		return nil, nil
	}
	return &domain.Coupon{Code: code, DiscountPct: v.cfg.DefaultDiscount}, nil
}

// WatchReloads polls the store file's mtime every 30 s.
// When changed, loads the new store and swaps it atomically.
// In-flight requests finish against the old store; GC reclaims it after.
// Call in a goroutine: go validator.WatchReloads(ctx)
func (v *Validator) WatchReloads(ctx context.Context) {
	var lastMod time.Time
	if fi, err := os.Stat(v.storePath); err == nil {
		lastMod = fi.ModTime()
	}

	ticker := time.NewTicker(hotSwapInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			fi, err := os.Stat(v.storePath)
			if err != nil {
				log.Printf("coupon validator: stat %s: %v", v.storePath, err)
				continue
			}
			if !fi.ModTime().After(lastMod) {
				continue
			}
			newCS, err := store.New(v.storePath)
			if err != nil {
				log.Printf("coupon validator: hot-swap failed: %v (keeping old store)", err)
				continue
			}
			v.cs.Store(newCS)
			lastMod = fi.ModTime()
			log.Printf("coupon validator: hot-swap done, %d valid codes now live", newCS.Len())
		}
	}
}
