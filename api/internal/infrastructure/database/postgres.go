package database

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/oolio/food-order/internal/infrastructure/config"
)

const (
	maxRetries    = 5
	retryInterval = 2 * time.Second
)

// NewPool creates a pgxpool with retry logic. It blocks until the DB is reachable
// or max retries are exhausted.
func NewPool(ctx context.Context, cfg config.DatabaseConfig) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.DSN())
	if err != nil {
		return nil, fmt.Errorf("parse db config: %w", err)
	}

	var pool *pgxpool.Pool
	for i := range maxRetries {
		pool, err = pgxpool.NewWithConfig(ctx, poolCfg)
		if err == nil {
			if pingErr := pool.Ping(ctx); pingErr == nil {
				return pool, nil
			} else {
				pool.Close()
				err = pingErr
			}
		}
		log.Printf("db not ready (attempt %d/%d): %v — retrying in %s\n", i+1, maxRetries, err, retryInterval)
		// Respect context cancellation (e.g. SIGTERM during startup) instead of
		// sleeping unconditionally and blocking shutdown for up to retryInterval.
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("context cancelled while waiting for database: %w", ctx.Err())
		case <-time.After(retryInterval):
		}
	}

	return nil, fmt.Errorf("could not connect to database after %d attempts: %w", maxRetries, err)
}
