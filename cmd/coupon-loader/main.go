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

	loader := coupon.NewLoader(cfg.Coupon)
	if err := loader.Run(ctx); err != nil {
		log.Fatalf("coupon-loader: %v", err)
	}

	log.Println("coupon-loader: done")
}
