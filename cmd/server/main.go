package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/oolio/food-order/internal/infrastructure/config"
	"github.com/oolio/food-order/internal/infrastructure/coupon"
	"github.com/oolio/food-order/internal/infrastructure/database"
	infraredis "github.com/oolio/food-order/internal/infrastructure/redis"

	"github.com/oolio/food-order/internal/repository/postgres"
	"github.com/oolio/food-order/internal/usecase"

	delivery "github.com/oolio/food-order/internal/delivery/http"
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

	pool, err := database.NewPool(ctx, cfg.Database)
	if err != nil {
		log.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()
	log.Println("postgres: connected")

	rdb, err := infraredis.NewClient(cfg.Redis)
	if err != nil {
		log.Fatalf("connect redis: %v", err)
	}
	defer rdb.Close()
	log.Println("redis: connected")

	couponValidator, err := coupon.NewValidator(ctx, rdb, cfg.Coupon)
	if err != nil {
		log.Fatalf("init coupon validator: %v", err)
	}
	go couponValidator.WatchReloads(ctx)

	productRepo := postgres.NewProductRepository(pool)
	orderRepo := postgres.NewOrderRepository(pool)

	productUC := usecase.NewProductUsecase(productRepo)
	orderUC := usecase.NewOrderUsecase(orderRepo, productRepo, couponValidator)

	productHandler := delivery.NewProductHandler(productUC)
	orderHandler := delivery.NewOrderHandler(orderUC)
	router := delivery.NewRouter(productHandler, orderHandler, cfg.Auth.APIKeys)

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  2 * cfg.Server.ReadTimeout,
	}

	go func() {
		log.Printf("server: listening on %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("server: shutting down…")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("server: forced shutdown: %v", err)
	}

	log.Println("server: stopped cleanly")
}
