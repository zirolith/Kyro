package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zirolith/Kyro/internal/storage/postgres"
)

func testDatabaseURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("KYRO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("KYRO_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	return url
}

func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, _ := newTestPoolWithSchema(t)
	return pool
}

func newTestPoolWithSchema(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	baseURL := testDatabaseURL(t)
	ctx := context.Background()

	admin, err := postgres.Open(ctx, baseURL, postgres.ApplicationNameAPI)
	if err != nil {
		t.Fatalf("open admin pool: %v", err)
	}

	schema := fmt.Sprintf("kyro_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatalf("create test schema: %v", err)
	}

	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})

	cfg, err := pgxpool.ParseConfig(baseURL)
	if err != nil {
		t.Fatalf("parse test config: %v", err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("create test pool: %v", err)
	}
	t.Cleanup(pool.Close)

	return pool, schema
}

func TestOpenConnectsToPostgres(t *testing.T) {
	baseURL := testDatabaseURL(t)
	ctx := context.Background()

	pool, err := postgres.Open(ctx, baseURL, postgres.ApplicationNameAPI)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("Ping() error = %v", err)
	}
}

func TestOpenSetsApplicationName(t *testing.T) {
	baseURL := testDatabaseURL(t)
	ctx := context.Background()

	for _, name := range []string{postgres.ApplicationNameAPI, postgres.ApplicationNameMigrate} {
		t.Run(name, func(t *testing.T) {
			pool, err := postgres.Open(ctx, baseURL, name)
			if err != nil {
				t.Fatalf("Open() error = %v", err)
			}
			defer pool.Close()

			var got string
			if err := pool.QueryRow(ctx, "SELECT current_setting('application_name')").Scan(&got); err != nil {
				t.Fatalf("query application_name: %v", err)
			}
			if got != name {
				t.Errorf("application_name = %q, want %q", got, name)
			}
		})
	}
}

func TestMigrateAppliesInitialSchemaAndIsIdempotent(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()

	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("second Migrate() error = %v", err)
	}

	var table string
	err := pool.QueryRow(ctx, "SELECT to_regclass('anonymous_sessions')::text").Scan(&table)
	if err != nil {
		t.Fatalf("query table existence: %v", err)
	}
	if table == "" {
		t.Fatal("anonymous_sessions table was not created")
	}

	rows, err := pool.Query(ctx, "SELECT column_name FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'anonymous_sessions'")
	if err != nil {
		t.Fatalf("query columns: %v", err)
	}
	defer rows.Close()
	var columns []string
	for rows.Next() {
		var column string
		if err := rows.Scan(&column); err != nil {
			t.Fatalf("scan column: %v", err)
		}
		columns = append(columns, column)
	}
	sort.Strings(columns)
	wantColumns := []string{"created_at", "expires_at", "id", "revoked_at", "token_hash"}
	if strings.Join(columns, ",") != strings.Join(wantColumns, ",") {
		t.Errorf("columns = %v, want %v", columns, wantColumns)
	}

	for _, table := range []string{"anonymous_sessions", "execution_jobs"} {
		var tableName string
		if err := pool.QueryRow(ctx, "SELECT to_regclass($1)::text", table).Scan(&tableName); err != nil {
			t.Fatalf("query table %s: %v", table, err)
		}
		if tableName == "" {
			t.Errorf("table %s was not created", table)
		}
	}

	for _, index := range []string{
		"anonymous_sessions_expires_at_id_idx",
		"anonymous_sessions_revoked_at_id_idx",
		"execution_jobs_expires_at_id_idx",
		"execution_jobs_session_status_id_idx",
	} {
		var indexCount int
		err = pool.QueryRow(ctx,
			"SELECT count(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname = $1",
			index,
		).Scan(&indexCount)
		if err != nil {
			t.Fatalf("query index %s: %v", index, err)
		}
		if indexCount != 1 {
			t.Errorf("%s count = %d, want 1", index, indexCount)
		}
	}

	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&count); err != nil {
		t.Fatalf("count schema_migrations: %v", err)
	}
	if count != 2 {
		t.Errorf("schema_migrations count = %d, want 2", count)
	}
}

func TestMigrateFSAppliesInVersionOrderAndRejectsChecksumChange(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()

	fsys := fstest.MapFS{
		"000002_second.sql": {Data: []byte("CREATE TABLE second_table (id integer PRIMARY KEY);")},
		"000001_first.sql":  {Data: []byte("CREATE TABLE first_table (id integer PRIMARY KEY);")},
	}

	if err := postgres.MigrateFS(ctx, pool, fsys); err != nil {
		t.Fatalf("MigrateFS() error = %v", err)
	}

	for _, table := range []string{"first_table", "second_table"} {
		var found string
		if err := pool.QueryRow(ctx, "SELECT to_regclass($1)::text", table).Scan(&found); err != nil {
			t.Fatalf("query %s: %v", table, err)
		}
		if found == "" {
			t.Errorf("table %s was not created", table)
		}
	}

	rows, err := pool.Query(ctx, "SELECT version FROM schema_migrations ORDER BY version")
	if err != nil {
		t.Fatalf("query versions: %v", err)
	}
	var versions []int64
	for rows.Next() {
		var version int64
		if err := rows.Scan(&version); err != nil {
			t.Fatalf("scan version: %v", err)
		}
		versions = append(versions, version)
	}
	rows.Close()
	if len(versions) != 2 || versions[0] != 1 || versions[1] != 2 {
		t.Fatalf("versions = %v, want [1 2]", versions)
	}

	fsys["000001_first.sql"] = &fstest.MapFile{Data: []byte("CREATE TABLE changed (id integer PRIMARY KEY);")}
	err = postgres.MigrateFS(ctx, pool, fsys)
	if err == nil {
		t.Fatal("MigrateFS() error = nil after checksum change, want error")
	}
	if !strings.Contains(err.Error(), "modified after being applied") {
		t.Errorf("error = %q, want checksum modification error", err)
	}
}

func TestMigrateFSRejectsRemovedAppliedMigration(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()

	fsys := fstest.MapFS{
		"000001_first.sql":  {Data: []byte("CREATE TABLE first_table (id integer PRIMARY KEY);")},
		"000002_second.sql": {Data: []byte("CREATE TABLE second_table (id integer PRIMARY KEY);")},
	}
	if err := postgres.MigrateFS(ctx, pool, fsys); err != nil {
		t.Fatalf("MigrateFS() error = %v", err)
	}

	delete(fsys, "000002_second.sql")
	err := postgres.MigrateFS(ctx, pool, fsys)
	if err == nil {
		t.Fatal("MigrateFS() error = nil after removing an applied migration, want error")
	}
	if !strings.Contains(err.Error(), "missing from migration files") {
		t.Errorf("error = %q, want missing applied migration error", err)
	}
}

func TestMigrateFSRejectsOutOfOrderNewMigration(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()

	fsys := fstest.MapFS{
		"000001_first.sql": {Data: []byte("CREATE TABLE first_table (id integer PRIMARY KEY);")},
		"000003_third.sql": {Data: []byte("CREATE TABLE third_table (id integer PRIMARY KEY);")},
	}
	if err := postgres.MigrateFS(ctx, pool, fsys); err != nil {
		t.Fatalf("MigrateFS() error = %v", err)
	}

	fsys["000002_second.sql"] = &fstest.MapFile{Data: []byte("CREATE TABLE second_table (id integer PRIMARY KEY);")}
	err := postgres.MigrateFS(ctx, pool, fsys)
	if err == nil {
		t.Fatal("MigrateFS() error = nil for out-of-order migration, want error")
	}
	if !strings.Contains(err.Error(), "not greater than highest applied version") {
		t.Errorf("error = %q, want out-of-order version error", err)
	}
}

func TestMigrateFSRollsBackFailedMigration(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()

	fsys := fstest.MapFS{
		"000001_first.sql": {Data: []byte("CREATE TABLE first_table (id integer PRIMARY KEY);")},
		"000002_bad.sql":   {Data: []byte("CREATE TABLE second_table (id integer PRIMARY KEY); SELECT * FROM missing_table;")},
	}
	err := postgres.MigrateFS(ctx, pool, fsys)
	if err == nil {
		t.Fatal("MigrateFS() error = nil, want migration error")
	}

	for _, table := range []string{"first_table", "second_table", "schema_migrations"} {
		var found string
		if err := pool.QueryRow(ctx, "SELECT COALESCE(to_regclass($1)::text, '')", table).Scan(&found); err != nil {
			t.Fatalf("query %s: %v", table, err)
		}
		if found != "" {
			t.Errorf("table %s exists after failed migration transaction", table)
		}
	}
}

func TestMigrateFSRollsBackWhenContextCancelled(t *testing.T) {
	pool := newTestPool(t)

	fsys := fstest.MapFS{
		"000001_slow.sql": {Data: []byte("SELECT pg_sleep(5); CREATE TABLE cancelled_table (id integer PRIMARY KEY);")},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := postgres.MigrateFS(ctx, pool, fsys); err == nil {
		t.Fatal("MigrateFS() error = nil after context cancellation, want error")
	}

	checkCtx, checkCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer checkCancel()
	for _, table := range []string{"schema_migrations", "cancelled_table"} {
		var found string
		if err := pool.QueryRow(checkCtx, "SELECT COALESCE(to_regclass($1)::text, '')", table).Scan(&found); err != nil {
			t.Fatalf("query %s after cancellation: %v", table, err)
		}
		if found != "" {
			t.Errorf("table %s exists after cancelled migration", table)
		}
	}
}

func TestMigrateFSSerializesConcurrentStartups(t *testing.T) {
	pool := newTestPool(t)
	fsys := fstest.MapFS{
		"000001_concurrent.sql": {Data: []byte("SELECT pg_sleep(0.1); CREATE TABLE concurrent_table (id integer PRIMARY KEY);")},
	}

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- postgres.MigrateFS(context.Background(), pool, fsys)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent MigrateFS() error = %v", err)
		}
	}

	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM schema_migrations").Scan(&count); err != nil {
		t.Fatalf("count schema_migrations: %v", err)
	}
	if count != 1 {
		t.Errorf("schema_migrations count = %d, want 1", count)
	}
}

func TestAnonymousSessionsConstraints(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}

	now := time.Now().UTC()
	validID := "00000000-0000-0000-0000-000000000001"
	if _, err := pool.Exec(ctx,
		"INSERT INTO anonymous_sessions (id, token_hash, created_at, expires_at) VALUES ($1, $2, $3, $4)",
		validID, []byte("token-hash-1"), now, now.Add(time.Hour),
	); err != nil {
		t.Fatalf("insert valid session: %v", err)
	}

	if _, err := pool.Exec(ctx,
		"INSERT INTO anonymous_sessions (id, token_hash, created_at, expires_at) VALUES ($1, $2, $3, $4)",
		"00000000-0000-0000-0000-000000000002", []byte("token-hash-1"), now, now.Add(time.Hour),
	); err == nil {
		t.Error("duplicate token_hash insert succeeded, want unique violation")
	}

	if _, err := pool.Exec(ctx,
		"INSERT INTO anonymous_sessions (id, token_hash, created_at, expires_at) VALUES ($1, $2, $3, $4)",
		"00000000-0000-0000-0000-000000000003", []byte{}, now, now.Add(time.Hour),
	); err == nil {
		t.Error("empty token_hash insert succeeded, want check violation")
	}

	if _, err := pool.Exec(ctx,
		"INSERT INTO anonymous_sessions (id, token_hash, created_at, expires_at) VALUES ($1, $2, $3, $4)",
		"00000000-0000-0000-0000-000000000004", []byte("token-hash-2"), now, now,
	); err == nil {
		t.Error("expires_at equal to created_at insert succeeded, want check violation")
	}
}

func TestReadinessEmptySchemaFails(t *testing.T) {
	pool := newTestPool(t)
	if err := postgres.NewReadiness(pool).Ready(context.Background()); !errors.Is(err, postgres.ErrSchemaNotReady) {
		t.Fatalf("Ready() error = %v, want ErrSchemaNotReady", err)
	}
}

func TestReadinessUnmigratedSchemaFails(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, `CREATE TABLE schema_migrations (
		version BIGINT PRIMARY KEY,
		name TEXT NOT NULL,
		checksum TEXT NOT NULL,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`)
	if err != nil {
		t.Fatalf("create schema_migrations: %v", err)
	}

	if err := postgres.NewReadiness(pool).Ready(ctx); !errors.Is(err, postgres.ErrSchemaNotReady) {
		t.Fatalf("Ready() error = %v, want ErrSchemaNotReady", err)
	}
}

func TestReadinessMigratedSchemaSucceeds(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	if err := postgres.NewReadiness(pool).Ready(ctx); err != nil {
		t.Fatalf("Ready() error = %v, want nil", err)
	}
}

func TestSchemaReadyRejectsMissingOrMismatchedMigrations(t *testing.T) {
	cases := []struct {
		name   string
		update string
	}{
		{"missing row", "DELETE FROM schema_migrations WHERE version = 1"},
		{"mismatched name", "UPDATE schema_migrations SET name = 'renamed' WHERE version = 1"},
		{"mismatched checksum", "UPDATE schema_migrations SET checksum = 'bad-checksum' WHERE version = 1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pool := newTestPool(t)
			ctx := context.Background()
			if err := postgres.Migrate(ctx, pool); err != nil {
				t.Fatalf("Migrate() error = %v", err)
			}
			if _, err := pool.Exec(ctx, tc.update); err != nil {
				t.Fatalf("update schema_migrations: %v", err)
			}
			if err := postgres.SchemaReady(ctx, pool); !errors.Is(err, postgres.ErrSchemaNotReady) {
				t.Fatalf("SchemaReady() error = %v, want ErrSchemaNotReady", err)
			}
		})
	}
}

func TestSchemaReadyAllowsExtraAppliedVersions(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	if _, err := pool.Exec(ctx,
		"INSERT INTO schema_migrations (version, name, checksum) VALUES ($1, $2, $3)",
		int64(999), "future_migration", "future-checksum",
	); err != nil {
		t.Fatalf("insert extra applied version: %v", err)
	}
	if err := postgres.SchemaReady(ctx, pool); err != nil {
		t.Fatalf("SchemaReady() error = %v, want nil for extra applied version", err)
	}
}

func TestHasSchemaCreatePrivilegeForOwner(t *testing.T) {
	pool := newTestPool(t)
	canCreate, err := postgres.HasSchemaCreatePrivilege(context.Background(), pool)
	if err != nil {
		t.Fatalf("HasSchemaCreatePrivilege() error = %v", err)
	}
	if !canCreate {
		t.Fatal("HasSchemaCreatePrivilege() = false for owning test user, want true")
	}
}
