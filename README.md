# Kyro

Kyro is a browser-based compiler workspace for C, C++, Python, Java, Rust, and JavaScript. The project is being built local-first with zero infrastructure spend: local macOS development uses PostgreSQL and, in later milestones, a deterministic mock execution service. No untrusted code is executed on the developer host.

See [`docs/`](docs/) for the product, architecture, security, API, and roadmap documents.

## Backend status — Milestone 1

Milestone 1 Go backend foundation is implemented with audit corrective fixes applied and verified; Phase 1A is **not complete**.

Implemented:

- Go modular backend under `cmd/kyro-api`, `cmd/kyro-migrate`, and `internal/`
- Environment-based configuration with numeric TCP port and PostgreSQL URL validation
- Structured, privacy-safe JSON/text logging with fail-closed approved-field filtering and message allowlist
- Health endpoints: `GET /healthz` (liveness) and `GET /readyz` (PostgreSQL connectivity plus migration-state readiness)
- PostgreSQL connection pool using `pgx/v5`, distinct application names (`kyro-api`/`kyro-migrate`), and sanitized startup errors
- Separate one-shot migration command and transactional embedded migration runner
- Forward-only migration policy with checksum validation, missing/out-of-order history rejection, advisory locking, and rollback on failure/cancellation
- Initial migration: `anonymous_sessions` (per [`docs/DATABASE_DESIGN.md`](docs/DATABASE_DESIGN.md))

Not included yet: frontend, execution API, mock execution service, Redis/queue, sessions/CSRF handlers, SSE endpoints, and any real or sandboxed code execution.

## Prerequisites

- Go **1.27.5** (pinned in `go.mod`; `toolchain` is resolved by the local Go installation). If using `mise`, install with `mise install go@1.27.5`; alternatively install via Homebrew.
- PostgreSQL 18 for local development (for example `brew install postgresql@18`).

## Local setup

```sh
brew install postgresql@18
brew services start postgresql@18

createdb kyro

# 1) Run migrations with the owner/migration role.
export KYRO_MIGRATION_DATABASE_URL="postgres://$(whoami)@127.0.0.1:5432/kyro?sslmode=disable"
go run ./cmd/kyro-migrate

# 2) Create a restricted runtime role for the API (local trust-auth example).
#    The API role must never own schema objects or have DDL privileges.
psql kyro <<'SQL'
CREATE ROLE kyro_api LOGIN;
ALTER ROLE kyro_api NOSUPERUSER NOCREATEDB NOCREATEROLE;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT CONNECT ON DATABASE kyro TO kyro_api;
GRANT USAGE ON SCHEMA public TO kyro_api;
GRANT SELECT ON TABLE schema_migrations TO kyro_api;
SQL

export KYRO_DATABASE_URL="postgres://kyro_api@127.0.0.1:5432/kyro?sslmode=disable"
export KYRO_HTTP_ADDR="127.0.0.1:8080"   # optional; default shown

go run ./cmd/kyro-api
```

The API does **not** apply migrations at startup and does not read `KYRO_MIGRATION_DATABASE_URL`. Run `cmd/kyro-migrate` before starting or upgrading the API. Both commands require their own explicitly named database environment variable so runtime and migration credentials cannot be conflated.

For production-like separation, use a dedicated migration/owner role and a separate restricted runtime role. Run this setup as the database owner/administrator (adjust passwords and placeholders for your environment):

```sql
-- Schema-owning migration role (used only by cmd/kyro-migrate).
CREATE ROLE kyro_migrator LOGIN PASSWORD 'replace-with-strong-password';
ALTER DATABASE kyro OWNER TO kyro_migrator;

-- Restricted API runtime role.
CREATE ROLE kyro_api LOGIN PASSWORD 'replace-with-strong-password';
ALTER ROLE kyro_api NOSUPERUSER NOCREATEDB NOCREATEROLE;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT CONNECT ON DATABASE kyro TO kyro_api;
GRANT USAGE ON SCHEMA public TO kyro_api;
```

Run `go run ./cmd/kyro-migrate` using `KYRO_MIGRATION_DATABASE_URL` for the migrator role, then grant the runtime role only the read privilege needed for readiness (and later only the DML privileges each API feature requires):

```sql
GRANT SELECT ON TABLE schema_migrations TO kyro_api;
-- Future API tables: grant SELECT/INSERT/UPDATE/DELETE as needed; never CREATE/ownership.
```

The API logs a structured warning if its runtime role can create objects in the current schema (`has_schema_privilege(..., 'CREATE')`). **This warning is diagnostic only, not enforcement.** Production deployments must independently provision and verify a restricted runtime role; never reuse migration/owner credentials for `KYRO_DATABASE_URL`.

If you installed Go through `mise` and have not activated it in your shell, prefix commands with `mise exec go@1.27.5 --` (for example `mise exec go@1.27.5 -- go run ./cmd/kyro-api`).

Check the provisional operational endpoints:

```sh
curl -s http://127.0.0.1:8080/healthz   # {"status":"ok"}
curl -s http://127.0.0.1:8080/readyz    # {"status":"ready"} when DB + migrations are ready
```

`/healthz` and `/readyz` are provisional operational endpoints and are not part of the versioned `/v1` API contract. `/readyz` checks DB connectivity and verifies all embedded migrations by version, name, and checksum using read-only access to `schema_migrations`; missing or mismatched migrations return `503` with no error details. Extra applied migration versions are allowed for forward-compatible rolling deployments. `/healthz` remains a liveness check independent of schema state.

### Environment variables

| Variable | Required | Default | Notes |
|---|---:|---|---|
| `KYRO_DATABASE_URL` | API runtime | — | PostgreSQL URL for the restricted API runtime role; never logged |
| `KYRO_MIGRATION_DATABASE_URL` | `cmd/kyro-migrate` only | — | PostgreSQL URL for the migration role; never used by the API and never logged |
| `KYRO_HTTP_ADDR` | No | `127.0.0.1:8080` | `host:port`; TCP port must be numeric 1–65535. The default binds loopback only. Setting an empty host (for example `:8080`) explicitly binds **all interfaces**; use only when intentional. |
| `KYRO_LOG_LEVEL` | No | `info` | `debug`, `info`, `warn`, `error` |
| `KYRO_LOG_FORMAT` | No | `json` | `json` or `text` |

### Logging field contract

Log messages are a finite, code-owned allowlist of constants in `internal/logging`. Unknown messages are redacted as `[REDACTED_MESSAGE]`. Logging attributes are fail-closed: only explicitly approved keys with validated concrete scalar values are emitted: `http_addr`, `error_class`, `dependency`, `method`, `route`, `status`, `duration_ms`, and `bytes`. Unknown keys, invalid values, groups, maps, structs, errors, arbitrary `slog.Any` values, and custom `slog.LogValuer` values are dropped without invoking `LogValue()` or preserving key names. Adding a new operational field or message requires an explicit allowlist update and tests.

## Migration policy

- Migrations are embedded, forward-only SQL files under `internal/storage/postgres/migrations/`.
- All pending migrations run in a single PostgreSQL transaction under a transaction-scoped advisory lock, so concurrent starters serialize.
- Applied migrations are checksum-recorded in `schema_migrations`; editing an applied migration is rejected.
- Removing an applied migration file or adding a new migration whose version is not greater than the highest applied version is rejected.
- Rollback is by forward-recovery migration unless a separately reviewed rollback is introduced.
- Operations that cannot run inside a transaction (for example `CREATE INDEX CONCURRENTLY`) are not supported by this runner.
- Database integration tests exercise migration idempotency, checksums, removed/out-of-order history, rollback on failure/cancellation, concurrent startup, readiness, and restricted-role behavior.

## Streaming and timeout note

The current HTTP server uses global read/write timeouts (15 seconds) for the non-streaming health endpoints. SSE is not implemented in Milestone 1. Future streaming routes must use per-route deadlines through `http.ResponseController` rather than relying on the server-wide `WriteTimeout`; the request-logging response wrapper preserves `http.Flusher` and `Unwrap()` for that purpose.

## Testing

Unit tests run with no database configured:

```sh
go test ./...
```

PostgreSQL integration tests are isolated by creating and dropping temporary schemas in a dedicated test database. They skip automatically when `KYRO_TEST_DATABASE_URL` is unset:

```sh
createdb kyro_test
export KYRO_TEST_DATABASE_URL="postgres://$(whoami)@127.0.0.1:5432/kyro_test?sslmode=disable"
go test ./... -count=1
go test -race ./...
go vet ./...
go build ./...
```

The restricted-role integration test also attempts to create and connect a temporary `NOSUPERUSER NOCREATEDB NOCREATEROLE` role. It skips with an explicit message when the test database user lacks role-creation privileges or local auth prevents the temporary role from connecting.

Formatting and static checks:

```sh
gofmt -l .
go vet ./...
go build ./...
```

## Project layout

```text
cmd/kyro-api/                  API process entrypoint
cmd/kyro-migrate/              One-shot database migration command
internal/config/               Environment configuration, validation, and redacted LogValue
internal/logging/              Structured slog setup, fail-closed field filtering, message allowlist
internal/httpapi/              HTTP routing, health/readiness, request logging
internal/storage/postgres/     Pool lifecycle, readiness checks, privilege check, migration runner
internal/storage/postgres/migrations/  Versioned SQL migrations
```

## Milestone 1 decisions and limits

- Direct dependency: `github.com/jackc/pgx/v5 v5.13.0` for PostgreSQL pooling/connectivity; no migration framework dependency (small embedded runner instead).
- No Redis, queue, frontend, SSE, or execution engine is introduced in Milestone 1.
- The API runtime role must not hold DDL privileges; migrations run only through `cmd/kyro-migrate` with `KYRO_MIGRATION_DATABASE_URL`. The DDL-capability warning is diagnostic, not enforcement.
- Logging uses a fixed allowlist of code-owned event messages and approved fields; unknown messages/keys/arbitrary values are dropped rather than claimed to be sanitized.
- Retention/encryption/key-management and final API contracts remain proposed and are finalized in later Milestones as documented in `docs/IMPLEMENTATION_PLAN.md` and `docs/API_SPECIFICATION.md`.
