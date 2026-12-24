package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/zirolith/Kyro/internal/config"
	"github.com/zirolith/Kyro/internal/httpapi"
	"github.com/zirolith/Kyro/internal/logging"
	"github.com/zirolith/Kyro/internal/storage/postgres"
)

const (
	httpReadHeaderTimeout = 5 * time.Second
	httpReadTimeout       = 15 * time.Second
	httpWriteTimeout      = 15 * time.Second
	httpIdleTimeout       = 60 * time.Second
	shutdownTimeout       = 10 * time.Second
)

func main() {
	if err := run(); err != nil {
		// Never echo wrapped errors here: lower layers may contain infrastructure
		// details. Structured logs carry only sanitized error classes.
		fmt.Fprintln(os.Stderr, "kyro-api: startup failed")
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runWithContext(ctx)
}

func runWithContext(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return errors.New("invalid configuration")
	}

	logger, err := logging.New(os.Stdout, cfg.LogLevel, cfg.LogFormat)
	if err != nil {
		return errors.New("logger initialization failed")
	}

	logger.Info(logging.MessageServerStarting, "http_addr", cfg.HTTPAddr)
	logBindWarning(logger, cfg.HTTPAddr)

	// API runtime uses only KYRO_DATABASE_URL; migrations are run separately by
	// cmd/kyro-migrate with a distinct migration credential.
	pool, err := postgres.Open(ctx, cfg.DatabaseURL, postgres.ApplicationNameAPI)
	if err != nil {
		logger.Error(logging.MessageStartupFailed, "error_class", "database")
		return errors.New("database initialization failed")
	}
	defer pool.Close()

	warnIfDDLCapable(ctx, logger, func(ctx context.Context) (bool, error) {
		return postgres.HasSchemaCreatePrivilege(ctx, pool)
	})
	logger.Info(logging.MessageDatabaseConnected)

	listener, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		logger.Error(logging.MessageStartupFailed, "error_class", "http_server")
		return errors.New("http server failed")
	}

	srv := &http.Server{
		Handler:           httpapi.New(logger, postgres.NewReadiness(pool)),
		ErrorLog:          logging.NewServerErrorLog(logger),
		ReadHeaderTimeout: httpReadHeaderTimeout,
		ReadTimeout:       httpReadTimeout,
		// Global write timeout protects current non-streaming routes. Future SSE
		// routes must manage their own deadlines with http.ResponseController
		// rather than rely on this server-wide timeout.
		WriteTimeout: httpWriteTimeout,
		IdleTimeout:  httpIdleTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(listener)
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error(logging.MessageStartupFailed, "error_class", "http_server")
			return errors.New("http server failed")
		}
		return nil
	case <-ctx.Done():
		logger.Info(logging.MessageServerStopping)
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error(logging.MessageStartupFailed, "error_class", "shutdown")
			return errors.New("http server shutdown failed")
		}
		return nil
	}
}

func logBindWarning(logger *slog.Logger, addr string) {
	host, _, err := net.SplitHostPort(addr)
	if err == nil && host == "" {
		logger.Warn(logging.MessageWildcardBind, "http_addr", addr)
	}
}

// warnIfDDLCapable logs a diagnostic warning only. It is not access control:
// production deployments must independently provision a restricted runtime
// role without DDL privileges.
func warnIfDDLCapable(ctx context.Context, logger *slog.Logger, check func(context.Context) (bool, error)) {
	canCreate, err := check(ctx)
	if err != nil {
		logger.Warn(logging.MessageRuntimeRoleCheckFailed, "error_class", "database")
		return
	}
	if canCreate {
		logger.Warn(logging.MessageRuntimeRoleHasDDL)
	}
}
