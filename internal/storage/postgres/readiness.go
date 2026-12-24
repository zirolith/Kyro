package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrSchemaNotReady indicates that the database is reachable but the expected
// read-only schema/migration check did not pass.
var ErrSchemaNotReady = errors.New("database schema is not ready")

// Readiness combines connection and read-only migration-state checks for the
// API readiness endpoint. It never performs DDL or migrations.
type Readiness struct {
	pool *pgxpool.Pool
}

// NewReadiness constructs the API readiness checker for a database pool.
func NewReadiness(pool *pgxpool.Pool) *Readiness {
	return &Readiness{pool: pool}
}

// Ready verifies database connectivity and then verifies that every embedded
// migration is recorded by version, name, and checksum. Extra applied versions
// are allowed so an older API instance does not fail readiness during a
// forward-compatible rolling deployment.
func (r *Readiness) Ready(ctx context.Context) error {
	if r == nil || r.pool == nil {
		return errors.New("database pool is required")
	}
	if err := r.pool.Ping(ctx); err != nil {
		return ErrConnection
	}
	return SchemaReady(ctx, r.pool)
}

// SchemaReady performs a read-only check of schema_migrations against the
// embedded migration set. The runtime role needs only SELECT on that table.
// Extra applied migration versions are allowed; missing or mismatched expected
// migrations fail readiness.
func SchemaReady(ctx context.Context, pool *pgxpool.Pool) error {
	if pool == nil {
		return errors.New("database pool is required")
	}
	fsys, err := embeddedMigrationFS()
	if err != nil {
		return ErrSchemaNotReady
	}
	expected, err := loadMigrations(fsys)
	if err != nil {
		return ErrSchemaNotReady
	}

	rows, err := pool.Query(ctx, "SELECT version, name, checksum FROM schema_migrations")
	if err != nil {
		return ErrSchemaNotReady
	}
	defer rows.Close()

	type appliedMigration struct {
		name     string
		checksum string
	}
	applied := make(map[int64]appliedMigration)
	for rows.Next() {
		var version int64
		var record appliedMigration
		if err := rows.Scan(&version, &record.name, &record.checksum); err != nil {
			return ErrSchemaNotReady
		}
		applied[version] = record
	}
	if err := rows.Err(); err != nil {
		return ErrSchemaNotReady
	}

	for _, migration := range expected {
		record, ok := applied[migration.version]
		if !ok || record.name != migration.name || record.checksum != migration.checksum {
			return ErrSchemaNotReady
		}
	}
	return nil
}

// HasSchemaCreatePrivilege performs a read-only check for whether the current
// runtime database role can create objects in the current schema. It is a
// diagnostic warning input for the API and is not enforcement.
func HasSchemaCreatePrivilege(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	if pool == nil {
		return false, errors.New("database pool is required")
	}
	var canCreate bool
	if err := pool.QueryRow(ctx,
		"SELECT has_schema_privilege(current_user, current_schema(), 'CREATE')",
	).Scan(&canCreate); err != nil {
		return false, ErrPrivilegeCheck
	}
	return canCreate, nil
}
