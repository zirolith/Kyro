package postgres

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Migration policy: migrations are forward-only, versioned SQL files embedded
// in the binary. All pending migrations run in a single transaction under a
// transaction-scoped PostgreSQL advisory lock. Applied migrations must never
// be edited or removed; checksum changes and missing or out-of-order history
// are rejected. Rollback is by forward-recovery migration. Operations that
// cannot run inside a transaction (for example CREATE INDEX CONCURRENTLY) are
// intentionally unsupported by this runner and would require a separately
// reviewed migration mechanism.

//go:embed migrations/*.sql
var embeddedMigrations embed.FS

const (
	migrationAdvisoryLockKey  int64 = 0x4b59524f4d4947
	migrationRollbackTimeout        = 5 * time.Second
	createSchemaMigrationsSQL       = `CREATE TABLE IF NOT EXISTS schema_migrations (
    version BIGINT PRIMARY KEY,
    name TEXT NOT NULL,
    checksum TEXT NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
)`
)

var migrationFilenamePattern = regexp.MustCompile(`^([0-9]{6})_([a-z0-9_]+)\.sql$`)

type migration struct {
	version  int64
	name     string
	filename string
	checksum string
	sql      string
}

// Migrate applies the embedded versioned migrations inside the pool's schema.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	sub, err := embeddedMigrationFS()
	if err != nil {
		return fmt.Errorf("open embedded migrations: %w", err)
	}
	return MigrateFS(ctx, pool, sub)
}

func embeddedMigrationFS() (fs.FS, error) {
	return fs.Sub(embeddedMigrations, "migrations")
}

// MigrateFS applies migrations from fsys. It is exported so tests and future
// tooling can supply a migration filesystem without changing the runner.
func MigrateFS(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS) error {
	if pool == nil {
		return errors.New("database pool is required")
	}

	migrations, err := loadMigrations(fsys)
	if err != nil {
		return err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin migration transaction: %w", err)
	}
	defer func() {
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), migrationRollbackTimeout)
		defer cancel()
		_ = tx.Rollback(rollbackCtx)
	}()

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", migrationAdvisoryLockKey); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	if _, err := tx.Exec(ctx, createSchemaMigrationsSQL); err != nil {
		return fmt.Errorf("ensure schema_migrations table: %w", err)
	}

	type appliedMigration struct {
		name     string
		checksum string
	}
	applied := make(map[int64]appliedMigration)
	rows, err := tx.Query(ctx, "SELECT version, name, checksum FROM schema_migrations")
	if err != nil {
		return fmt.Errorf("read schema_migrations: %w", err)
	}
	for rows.Next() {
		var version int64
		var record appliedMigration
		if err := rows.Scan(&version, &record.name, &record.checksum); err != nil {
			rows.Close()
			return fmt.Errorf("scan schema_migrations: %w", err)
		}
		applied[version] = record
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate schema_migrations: %w", err)
	}
	rows.Close()

	loaded := make(map[int64]struct{}, len(migrations))
	for _, m := range migrations {
		loaded[m.version] = struct{}{}
	}
	var highestApplied int64
	for version, existing := range applied {
		if version > highestApplied {
			highestApplied = version
		}
		if _, ok := loaded[version]; !ok {
			return fmt.Errorf("applied migration %s (version %d) is missing from migration files", existing.name, version)
		}
	}

	for _, m := range migrations {
		if existing, ok := applied[m.version]; ok {
			if existing.name != m.name || existing.checksum != m.checksum {
				return fmt.Errorf("migration %s modified after being applied", m.filename)
			}
			continue
		}
		if m.version <= highestApplied {
			return fmt.Errorf("migration %s has version %d not greater than highest applied version %d", m.filename, m.version, highestApplied)
		}

		if _, err := tx.Exec(ctx, m.sql, pgx.QueryExecModeSimpleProtocol); err != nil {
			return fmt.Errorf("apply migration %s: %w", m.filename, err)
		}
		if _, err := tx.Exec(ctx,
			"INSERT INTO schema_migrations (version, name, checksum) VALUES ($1, $2, $3)",
			m.version, m.name, m.checksum,
		); err != nil {
			return fmt.Errorf("record migration %s: %w", m.filename, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit migrations: %w", err)
	}
	return nil
}

func loadMigrations(fsys fs.FS) ([]migration, error) {
	if fsys == nil {
		return nil, errors.New("migration filesystem is required")
	}

	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations directory: %w", err)
	}

	migrations := make([]migration, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if len(entry.Name()) < 4 || entry.Name()[len(entry.Name())-4:] != ".sql" {
			continue
		}

		matches := migrationFilenamePattern.FindStringSubmatch(entry.Name())
		if matches == nil {
			return nil, fmt.Errorf("invalid migration filename %q", entry.Name())
		}
		version, err := strconv.ParseInt(matches[1], 10, 64)
		if err != nil || version <= 0 {
			return nil, fmt.Errorf("invalid migration version in %q", entry.Name())
		}

		content, err := fs.ReadFile(fsys, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", entry.Name(), err)
		}
		sum := sha256.Sum256(content)
		migrations = append(migrations, migration{
			version:  version,
			name:     matches[2],
			filename: entry.Name(),
			checksum: hex.EncodeToString(sum[:]),
			sql:      string(content),
		})
	}

	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].version < migrations[j].version
	})
	for i := 1; i < len(migrations); i++ {
		if migrations[i].version == migrations[i-1].version {
			return nil, fmt.Errorf("duplicate migration version %d", migrations[i].version)
		}
	}

	return migrations, nil
}
