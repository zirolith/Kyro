package postgres_test

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zirolith/Kyro/internal/storage/postgres"
)

func TestRestrictedRuntimeRoleReadinessAndNoDDL(t *testing.T) {
	baseURL := testDatabaseURL(t)
	ctx := context.Background()
	pool, schema := newTestPoolWithSchema(t)

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}

	parsed, err := url.Parse(baseURL)
	if err != nil {
		t.Fatalf("parse test database URL: %v", err)
	}
	databaseName := strings.TrimPrefix(parsed.Path, "/")
	if databaseName == "" {
		t.Skip("test database URL has no database name")
	}

	role := fmt.Sprintf("kyro_test_api_%d", time.Now().UnixNano())
	const password = "kyro-test-password"
	roleIdent := pgx.Identifier{role}.Sanitize()
	schemaIdent := pgx.Identifier{schema}.Sanitize()
	databaseIdent := pgx.Identifier{databaseName}.Sanitize()

	if _, err := pool.Exec(ctx,
		"CREATE ROLE "+roleIdent+" LOGIN PASSWORD '"+password+"' NOSUPERUSER NOCREATEDB NOCREATEROLE",
	); err != nil {
		t.Skipf("cannot create temporary restricted role in this environment: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, "DROP OWNED BY "+roleIdent)
		_, _ = pool.Exec(cleanupCtx, "DROP ROLE "+roleIdent)
	})

	if _, err := pool.Exec(ctx, "GRANT CONNECT ON DATABASE "+databaseIdent+" TO "+roleIdent); err != nil {
		t.Fatalf("grant connect: %v", err)
	}
	if _, err := pool.Exec(ctx, "GRANT USAGE ON SCHEMA "+schemaIdent+" TO "+roleIdent); err != nil {
		t.Fatalf("grant schema usage: %v", err)
	}
	if _, err := pool.Exec(ctx, "REVOKE CREATE ON SCHEMA "+schemaIdent+" FROM "+roleIdent); err != nil {
		t.Fatalf("revoke schema create: %v", err)
	}
	if _, err := pool.Exec(ctx, "GRANT SELECT ON ALL TABLES IN SCHEMA "+schemaIdent+" TO "+roleIdent); err != nil {
		t.Fatalf("grant select: %v", err)
	}

	restrictedURL := *parsed
	restrictedURL.User = url.UserPassword(role, password)
	cfg, err := pgxpool.ParseConfig(restrictedURL.String())
	if err != nil {
		t.Fatalf("parse restricted config: %v", err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	cfg.ConnConfig.RuntimeParams["application_name"] = postgres.ApplicationNameAPI

	restrictedPool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("create restricted pool: %v", err)
	}
	t.Cleanup(restrictedPool.Close)

	if err := restrictedPool.Ping(ctx); err != nil {
		t.Skipf("temporary restricted role could not connect (local auth method): %v", err)
	}

	canCreate, err := postgres.HasSchemaCreatePrivilege(ctx, restrictedPool)
	if err != nil {
		t.Fatalf("HasSchemaCreatePrivilege() error = %v", err)
	}
	if canCreate {
		t.Fatal("restricted runtime role has schema CREATE privilege")
	}
	if err := postgres.NewReadiness(restrictedPool).Ready(ctx); err != nil {
		t.Fatalf("restricted runtime role readiness failed: %v", err)
	}
	if _, err := restrictedPool.Exec(ctx, "CREATE TABLE forbidden_runtime_table (id integer)"); err == nil {
		t.Fatal("restricted runtime role created a table, want permission error")
	}
}
