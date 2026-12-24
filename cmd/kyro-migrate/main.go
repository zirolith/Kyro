package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/zirolith/Kyro/internal/config"
	"github.com/zirolith/Kyro/internal/logging"
	"github.com/zirolith/Kyro/internal/storage/postgres"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "kyro-migrate: migration failed")
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadMigration()
	if err != nil {
		return errors.New("invalid migration configuration")
	}

	logger, err := logging.New(os.Stdout, cfg.LogLevel, cfg.LogFormat)
	if err != nil {
		return errors.New("logger initialization failed")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info(logging.MessageMigrationsStarting)

	pool, err := postgres.Open(ctx, cfg.DatabaseURL, postgres.ApplicationNameMigrate)
	if err != nil {
		logger.Error(logging.MessageMigrationFailed, "error_class", "database")
		return errors.New("database initialization failed")
	}
	defer pool.Close()

	if err := postgres.Migrate(ctx, pool); err != nil {
		logger.Error(logging.MessageMigrationFailed, "error_class", "migration")
		return errors.New("database migration failed")
	}

	logger.Info(logging.MessageMigrationsApplied)
	return nil
}
