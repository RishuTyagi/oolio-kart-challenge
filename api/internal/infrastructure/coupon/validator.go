package coupon

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"sync"

	"github.com/oolio/food-order/internal/domain"
	"github.com/oolio/food-order/internal/infrastructure/config"
	"github.com/redis/go-redis/v9"
)

type Validator struct {
	mu    sync.RWMutex
	valid map[string]float64 // code → discount percentage
	cfg   config.CouponConfig
	rdb   *redis.Client
}

// NewValidator pulls the valid coupon set from Redis into memory.
// The API server calls this once at startup; all subsequent validations are O(1) local.
func NewValidator(ctx context.Context, rdb *redis.Client, cfg config.CouponConfig) (*Validator, error) {
	v := &Validator{
		valid: make(map[string]float64),
		cfg:   cfg,
		rdb:   rdb,
	}

	if err := v.Reload(ctx); err != nil {
		return nil, err
	}

	return v, nil
}

// Reload replaces the in-memory map from the current Redis state.
func (v *Validator) Reload(ctx context.Context) error {
	members, err := v.rdb.HGetAll(ctx, v.cfg.RedisKey).Result()
	if err != nil {
		return fmt.Errorf("redis hgetall %q: %w", v.cfg.RedisKey, err)
	}

	if len(members) == 0 {
		// HGetAll returns an empty map (not an error) when the key does not exist.
		// This means the coupon-loader job has not run yet.
		return fmt.Errorf("WARNING: coupon validator: Redis key %q is empty — all coupon codes will be rejected; ensure coupon-loader has run", v.cfg.RedisKey)
	}

	fresh := make(map[string]float64, len(members))
	for code, discountStr := range members {
		d, err := strconv.ParseFloat(discountStr, 64)
		if err != nil {
			log.Printf("WARNING: coupon validator: invalid discount %q for code %q, skipping", discountStr, code)
			continue
		}
		fresh[code] = d
	}

	v.mu.Lock()
	v.valid = fresh
	v.mu.Unlock()

	log.Printf("coupon validator: loaded %d valid codes from Redis", len(fresh))
	return nil
}

// WatchReloads subscribes to the Redis reload channel published by coupon-loader
// and calls Reload whenever a new batch lands. Run in a goroutine at server startup.
func (v *Validator) WatchReloads(ctx context.Context) {
	sub := v.rdb.Subscribe(ctx, v.cfg.RedisKey+":reload")
	defer sub.Close()

	ch := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-ch:
			if !ok {
				return
			}
			if err := v.Reload(ctx); err != nil {
				log.Printf("coupon validator: hot-reload failed: %v", err)
			}
		}
	}
}

// Validate returns the coupon with its discount rate if the code is valid,
// (nil, nil) if not. Returns a non-nil error only for infrastructure failures.
func (v *Validator) Validate(code string) (*domain.Coupon, error) {
	l := len(code)
	if l < v.cfg.MinLength || l > v.cfg.MaxLength {
		return nil, nil
	}
	v.mu.RLock()
	discount, ok := v.valid[code]
	v.mu.RUnlock()
	if !ok {
		return nil, nil
	}
	return &domain.Coupon{Code: code, DiscountPct: discount}, nil
}
