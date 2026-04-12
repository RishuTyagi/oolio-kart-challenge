package database

import (
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/oolio/food-order/internal/infrastructure/config"
)

// RunMigrations applies all pending up migrations from the given source directory.
func RunMigrations(cfg config.DatabaseConfig, migrationsPath string) error {
	// golang-migrate uses a different DSN format for pgx/v5 driver
	dsn := fmt.Sprintf(
		"pgx5://postgres:%s@%s:%d/%s?sslmode=disable",
		cfg.Password, cfg.Host, cfg.Port, cfg.Name,
	)
	if cfg.User != "" {
		dsn = fmt.Sprintf(
			"pgx5://%s:%s@%s:%d/%s?sslmode=disable",
			cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.Name,
		)
	}

	m, err := migrate.New("file://"+migrationsPath, dsn)
	if err != nil {
		return fmt.Errorf("create migrator: %w", err)
	}
	defer m.Close()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("run migrations: %w", err)
	}

	return nil
}
