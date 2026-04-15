package main

import (
	"flag"
	"log"

	"github.com/oolio/food-order/internal/infrastructure/config"
	"github.com/oolio/food-order/internal/infrastructure/database"
)

func main() {
	cfgPath        := flag.String("config", "config.yaml", "path to config file")
	migrationsPath := flag.String("migrations", "migrations", "path to migrations directory")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	if err := database.RunMigrations(cfg.Database, *migrationsPath); err != nil {
		log.Fatalf("run migrations: %v", err)
	}

	log.Println("postgres: migrations applied")
}
