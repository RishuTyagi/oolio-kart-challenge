package redis

import (
	"context"
	"fmt"

	"github.com/oolio/food-order/internal/infrastructure/config"
	"github.com/redis/go-redis/v9"
)

// NewClient creates and pings a Redis client.
func NewClient(cfg config.RedisConfig) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
	})

	if err := client.Ping(context.Background()).Err(); err != nil {
		return nil, fmt.Errorf("redis ping: %w", err)
	}

	return client, nil
}
