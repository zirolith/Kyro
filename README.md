# Kyro

Kyro is a browser-based compiler workspace for C, C++, Python, Java, Rust, and JavaScript. The project is being built local-first with zero infrastructure spend: local macOS development uses PostgreSQL and a metadata-only mock execution lifecycle. No untrusted code is executed on the developer host or in the API process.

See [`docs/`](docs/) for the product, architecture, security, API, and roadmap documents.

## Backend status — Milestone 2

Milestone 1 Go backend foundation and Milestone 2 anonymous-session/mock-job control plane are implemented; Phase 1A is **not complete**.

Implemented:

- Go modular backend under `cmd/kyro-api`, `cmd/kyro-migrate`, and `internal/`
- Environment-based configuration with numeric TCP port, canonical public origin, environment, and PostgreSQL URL validation
- Structured, privacy-safe JSON/text logging with fail-closed approved-field filtering and message allowlist
- Health endpoints: `GET /healthz` (liveness) and `GET /readyz` (PostgreSQL connectivity plus migration-state readiness)
- PostgreSQL connection pool using `pgx/v5`, distinct application names (`kyro-api`/`kyro-migrate`), and sanitized startup errors
- Separate one-shot migration command and transactional embedded migration runner
- Forward-only migration policy with checksum validation, missing/out-of-order history rejection, advisory locking, and rollback on failure/cancellation
- Anonymous session lifecycle with hash-only token persistence, deterministic CSRF derivation, exact Origin checks and explicit development/HTTPS cookie policies
- Metadata-only execution job API under `/v1`, strict request validation and size limits, session-bound idempotency and ownership checks
- Bounded mock-only job lifecycle (`queued → mock_processing → completed`, cancellation and failure reconciliation) with no source/stdin persistence
- PostgreSQL session/job schema, constraints, indexes, bounded expiry/revocation cleanup, fail-closed startup recovery and graceful shutdown
- Migrations: `000001_create_anonymous_sessions.sql` and `000002_sessions_jobs_retention.sql`

Not included in Milestone 2: frontend, real execution, compilers/interpreters/subprocesses, Redis/external queues, SSE/WebSockets, accounts, cloud profiles or snippets. Source and stdin are validated for the API contract and discarded; they are never stored or passed to the mock driver.

## Frontend status — M3.1 headless foundation

The M3.1 Headless Frontend Foundation is implemented under [`web/`](web/) and was explicitly authorized by the owner at commit `f0419df`. It provides the non-visual TypeScript/React foundation: hand-written Milestone 2 contracts and strict runtime decoders, same-origin transport, session coordination with Web Locks and IndexedDB lease fallback, source-only draft storage, immutable in-memory submission snapshots, bounded polling, unit tests, cross-browser Playwright tests, and a production bundle audit.

M3.1 does **not** include product UI, visual design implementation, fonts, icons, Monaco, real execution, SSE/WebSockets, backend or migration changes, or M3.2+ work. M3.2 and later milestones remain unauthorized unless separately approved. See [`web/README.md`](web/README.md) for workspace commands and boundaries.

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
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE anonymous_sessions, execution_jobs TO kyro_api;
SQL

export KYRO_DATABASE_URL="postgres://kyro_api@127.0.0.1:5432/kyro?sslmode=disable"
export KYRO_HTTP_ADDR="127.0.0.1:8080"          # optional; default shown
export KYRO_PUBLIC_ORIGIN="http://127.0.0.1:8080" # optional; must match browser Origin exactly
export KYRO_ENVIRONMENT="local"                # optional: local (default) or test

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
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE anonymous_sessions, execution_jobs TO kyro_api;
-- Never grant CREATE, schema ownership, or migration-role credentials to the API runtime role.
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
| `KYRO_PUBLIC_ORIGIN` | No | `http://127.0.0.1:8080` | Canonical `scheme://host[:port]` with no path/query/fragment. State-changing `/v1` requests require an exact `Origin` match. |
| `KYRO_ENVIRONMENT` | No | `local` | `local` or `test`. `production` is rejected while only mock execution exists, enforcing fail-closed production configuration. |
| `KYRO_LOG_LEVEL` | No | `info` | `debug`, `info`, `warn`, `error` |
| `KYRO_LOG_FORMAT` | No | `json` | `json` or `text` |

The API now verifies migration readiness before binding its listener and fails startup when recovery from a previous process cannot be committed. `/readyz` remains a read-only endpoint for runtime health checks.

### Anonymous session and mock API

- `POST /v1/session` creates or reuses an anonymous session. It requires an exact allowed Origin, sets `HttpOnly` session and CSRF cookies, and returns only the derived CSRF token and expiry. Cookie policy follows the canonical `KYRO_PUBLIC_ORIGIN` scheme: HTTP uses `kyro_session_dev`/`kyro_csrf_dev` without `Secure`; HTTPS uses `__Host-kyro_session`/`__Host-kyro_csrf` with `Secure`. Both use `SameSite=Strict`, `Path=/` and no `Domain`. Invalid origins, duplicate/malformed cookie sets and production configuration with mock-only execution are rejected or replaced fail-closed.
- `DELETE /v1/session` revokes the session immediately, requests cancellation for its active jobs, and clears cookies after the transaction commits.
- `POST /v1/executions` requires the session, exact Origin, CSRF header/cookie, `Idempotency-Key`, and strict JSON containing only `language`, `source`, and optional `stdin`. Source is validated and discarded; no source/stdin/output is stored or passed to the mock lifecycle.
- `GET /v1/executions/{id}` and `DELETE /v1/executions/{id}` require session ownership. Foreign and nonexistent job IDs return the same not-found response.
- Mock-mode jobs use metadata-only states: `queued`, `mock_processing`, `cancel_requested`, `completed`, `cancelled`, `infrastructure_failed`. Responses include `execution_mode: "mock"` and never claim that submitted code ran.

Sessions expire after 30 days absolute; job metadata expires after at most 30 days or at session expiry, whichever is earlier. Cleanup runs at startup and hourly in bounded batches (500 rows, at most 10 batches per pass), deleting jobs before sessions. A cleanup backlog is retried later; logical expiry/revocation is enforced immediately.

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

The current HTTP server uses global read/write timeouts (15 seconds) for the non-streaming health and `/v1` endpoints. SSE is not implemented in Milestone 2. Future streaming routes must use per-route deadlines through `http.ResponseController` rather than relying on the server-wide `WriteTimeout`; the request-logging response wrapper preserves `http.Flusher` and `Unwrap()` for that purpose.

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
internal/config/               Environment, origin, and redacted configuration validation
internal/execution/            Metadata-only job contract, fingerprinting and bounded mock lifecycle
internal/httpapi/              HTTP routing, cookies, CSRF/Origin checks, validation and stable errors
internal/logging/              Structured slog setup, fail-closed field filtering, message allowlist
internal/secureid/             Random UUID/token generation and canonical UUID validation
internal/session/              Anonymous session issuance, hashing and deterministic CSRF derivation
internal/storage/postgres/     Pool lifecycle, readiness, repositories, cleanup, migration runner
internal/storage/postgres/migrations/  Versioned SQL migrations
web/                           M3.1 headless frontend foundation (no product UI or Monaco)
```

## Milestone 2 decisions and limits

- Direct dependency: `github.com/jackc/pgx/v5 v5.13.0`; no new dependency was added for Milestone 2.
- Mock execution is metadata-only and available only in `local`/`test`; no subprocess, compiler, interpreter, container, sandbox, Redis, external queue, SSE, WebSocket, or frontend was added as part of Milestone 2.
- Session and job cleanup retention values are bounded at 30 days as documented above; cleanup is asynchronous/best-effort with logical revocation/expiry enforced immediately.
- Global mock concurrency is limited to 4 jobs per process and 2 active jobs per session with no waiting queue. Startup marks stale nonterminal jobs `infrastructure_failed`; shutdown reconciles remaining jobs and exits non-zero if reconciliation fails.
- The API runtime role must not hold DDL privileges; migrations run only through `cmd/kyro-migrate` with `KYRO_MIGRATION_DATABASE_URL`. Runtime DML is limited to session and job tables plus read-only `schema_migrations` access for readiness.
- Logging uses a fixed allowlist of code-owned event messages and approved fields; source, stdin, output, cookies, CSRF/idempotency secrets, request bodies and raw database errors are never logged.
