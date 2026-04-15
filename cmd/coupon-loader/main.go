package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/oolio/food-order/internal/infrastructure/config"
	"github.com/oolio/food-order/internal/infrastructure/coupon"
	infraredis "github.com/oolio/food-order/internal/infrastructure/redis"
)

func main() {
	cfgPath := flag.String("config", "config.yaml", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	rdb, err := infraredis.NewClient(cfg.Redis)
	if err != nil {
		log.Fatalf("connect redis: %v", err)
	}
	defer rdb.Close()

	loader := coupon.NewLoader(cfg.Coupon, rdb)
	if err := loader.Run(ctx); err != nil {
		log.Fatalf("coupon-loader failed: %v", err)
	}

	log.Println("coupon-loader: done")
}
