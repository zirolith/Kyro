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
	"github.com/zirolith/Kyro/internal/execution"
	"github.com/zirolith/Kyro/internal/httpapi"
	"github.com/zirolith/Kyro/internal/logging"
	"github.com/zirolith/Kyro/internal/session"
	"github.com/zirolith/Kyro/internal/storage/postgres"
)

const (
	httpReadHeaderTimeout    = 5 * time.Second
	httpReadTimeout          = 15 * time.Second
	httpWriteTimeout         = 15 * time.Second
	httpIdleTimeout          = 60 * time.Second
	shutdownTimeout          = 10 * time.Second
	executionShutdownTimeout = 5 * time.Second
	startupDatabaseTimeout   = 5 * time.Second
	cleanupStartupTimeout    = 5 * time.Second
	cleanupInterval          = time.Hour
	cleanupBatchSize         = 500
	cleanupMaxBatchesPerPass = 10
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
	cookiePolicy, err := httpapi.CookiePolicyForOrigin(cfg.PublicOrigin)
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

	store := postgres.NewStore(pool)
	if err := prepareDatabase(ctx, logger, store, postgres.NewReadiness(pool)); err != nil {
		return err
	}

	sessionService := session.NewService(store, session.Options{})
	executionService := execution.NewService(store, execution.Options{})

	handler, err := httpapi.NewWithDependencies(logger, httpapi.Dependencies{
		Ready:        postgres.NewReadiness(pool),
		Sessions:     sessionService,
		Executions:   executionService,
		PublicOrigin: cfg.PublicOrigin,
		CookiePolicy: cookiePolicy,
	})
	if err != nil {
		logger.Error(logging.MessageStartupFailed)
		return errors.New("http server initialization failed")
	}

	// Initial cleanup is best-effort; readiness/auth checks already prevent
	// access to expired or revoked records.
	runCleanupPass(ctx, logger, store)

	cleanupCtx, stopCleanup := context.WithCancel(context.Background())
	cleanupDone := make(chan struct{})
	go func() {
		defer close(cleanupDone)
		cleanupLoop(cleanupCtx, logger, store)
	}()
	stopCleanupLoop := func() {
		stopCleanup()
		<-cleanupDone
	}
	defer stopCleanupLoop()

	listener, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		logger.Error(logging.MessageStartupFailed, "error_class", "http_server")
		return errors.New("http server failed")
	}

	srv := &http.Server{
		Handler:           handler,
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
			stopCleanupLoop()
			executionService.BeginShutdown()
			shutdownCtx, cancel := context.WithTimeout(context.Background(), executionShutdownTimeout)
			_ = executionService.Shutdown(shutdownCtx)
			cancel()
			return errors.New("http server failed")
		}
		return nil
	case <-executionService.Fatal():
		logger.Error(logging.MessageMockLifecycleFailed, "error_class", "execution")
		stopCleanupLoop()
		if err := gracefulShutdown(logger, srv, executionService); err != nil {
			return err
		}
		return errors.New("mock execution lifecycle failed")
	case <-ctx.Done():
		logger.Info(logging.MessageServerStopping)
		stopCleanupLoop()
		return gracefulShutdown(logger, srv, executionService)
	}
}

type startupRecoverer interface {
	RecoverInFlightJobs(ctx context.Context, now time.Time) (int64, error)
}

func prepareDatabase(ctx context.Context, logger *slog.Logger, recovery startupRecoverer, ready httpapi.ReadinessChecker) error {
	startupCtx, cancel := context.WithTimeout(ctx, startupDatabaseTimeout)
	defer cancel()
	if err := ready.Ready(startupCtx); err != nil {
		logger.Error(logging.MessageStartupFailed, "error_class", "database")
		return errors.New("database schema is not ready")
	}
	if _, err := recovery.RecoverInFlightJobs(startupCtx, time.Now().UTC()); err != nil {
		logger.Error(logging.MessageStartupFailed, "error_class", "database")
		return errors.New("startup recovery failed")
	}
	return nil
}

type cleanupRunner interface {
	RunCleanupPass(ctx context.Context, opts postgres.CleanupOptions) (postgres.CleanupStats, error)
}

func runCleanupPass(parent context.Context, logger *slog.Logger, store cleanupRunner) {
	ctx, cancel := context.WithTimeout(parent, cleanupStartupTimeout)
	defer cancel()
	stats, err := store.RunCleanupPass(ctx, postgres.CleanupOptions{
		Now:        time.Now().UTC(),
		BatchSize:  cleanupBatchSize,
		MaxBatches: cleanupMaxBatchesPerPass,
	})
	if err != nil {
		logger.Warn(logging.MessageCleanupFailed, "error_class", "database")
		return
	}
	if stats.Backlog {
		logger.Warn(logging.MessageCleanupBacklog)
	}
}

func cleanupLoop(ctx context.Context, logger *slog.Logger, store cleanupRunner) {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runCleanupPass(ctx, logger, store)
		}
	}
}

type executionShutdowner interface {
	BeginShutdown()
	Shutdown(ctx context.Context) error
}

func gracefulShutdown(logger *slog.Logger, srv *http.Server, exec executionShutdowner) error {
	exec.BeginShutdown()

	httpCtx, cancelHTTP := context.WithTimeout(context.Background(), shutdownTimeout)
	httpErr := srv.Shutdown(httpCtx)
	cancelHTTP()

	execCtx, cancelExec := context.WithTimeout(context.Background(), executionShutdownTimeout)
	execErr := exec.Shutdown(execCtx)
	cancelExec()

	if httpErr != nil {
		logger.Error(logging.MessageStartupFailed, "error_class", "shutdown")
		return errors.New("http server shutdown failed")
	}
	if execErr != nil {
		logger.Error(logging.MessageStartupFailed, "error_class", "shutdown")
		return errors.New("execution shutdown failed")
	}
	return nil
}

func logBindWarning(logger *slog.Logger, addr string) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return
	}
	ip := net.ParseIP(host)
	if host == "" || (ip != nil && ip.IsUnspecified()) {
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
