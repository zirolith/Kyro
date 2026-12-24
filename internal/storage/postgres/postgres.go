package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	ApplicationNameAPI     = "kyro-api"
	ApplicationNameMigrate = "kyro-migrate"

	defaultMaxConns          = 10
	defaultConnectTimeout    = 5 * time.Second
	defaultPingTimeout       = 3 * time.Second
	defaultHealthCheckPeriod = 30 * time.Second
	defaultMaxConnIdleTime   = 5 * time.Minute
)

var (
	// ErrInvalidConfig, ErrPoolInit, ErrConnection, and ErrPrivilegeCheck are
	// deliberately sanitized so callers/logs never expose DSN credentials or
	// host details.
	ErrInvalidConfig  = errors.New("invalid database configuration")
	ErrPoolInit       = errors.New("database pool initialization failed")
	ErrConnection     = errors.New("database connection failed")
	ErrPrivilegeCheck = errors.New("database privilege check failed")
)

// Open creates a PostgreSQL connection pool, verifies connectivity, and
// returns the pool for use by the control plane. applicationName distinguishes
// API runtime, migration, and test connections in database observability.
func Open(ctx context.Context, databaseURL, applicationName string) (*pgxpool.Pool, error) {
	if strings.TrimSpace(databaseURL) == "" {
		return nil, errors.New("database URL is required")
	}
	if strings.TrimSpace(applicationName) == "" {
		return nil, errors.New("database application name is required")
	}

	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		// Do not wrap the parser error: it may contain credentials from the DSN.
		return nil, ErrInvalidConfig
	}

	cfg.MaxConns = defaultMaxConns
	cfg.MinConns = 0
	cfg.ConnConfig.ConnectTimeout = defaultConnectTimeout
	cfg.PingTimeout = defaultPingTimeout
	cfg.HealthCheckPeriod = defaultHealthCheckPeriod
	cfg.MaxConnIdleTime = defaultMaxConnIdleTime
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = make(map[string]string)
	}
	cfg.ConnConfig.RuntimeParams["application_name"] = applicationName

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, ErrPoolInit
	}

	pingCtx, cancel := context.WithTimeout(ctx, defaultConnectTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, ErrConnection
	}

	return pool, nil
}
