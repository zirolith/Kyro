# Kyro Database Design

**Status:** Milestone 2 metadata-only session/job schema implemented; future payload/outbox/result entities remain proposals
**Primary database:** PostgreSQL
**Queue/event infrastructure:** Not used in Milestone 2; future Redis proposals remain unimplemented
**MVP:** anonymous metadata-only mock jobs in Milestone 2, no accounts/snippets/history or stored source/stdin/output

## 1. Principles

- PostgreSQL is the source of truth for accepted executions, state transitions, and queue publication intent.
- Store IDs and operational metadata in the queue, not code.
- Minimize source and output retention; treat all as sensitive.
- Use transactions for execution creation plus outbox publication intent.
- Make state changes idempotent and protect them from stale workers.
- Add schema only for an MVP need; defer user and snippet tables until those features are approved.

## 2. MVP entities

### `anonymous_sessions`

Purpose: associate an anonymous browser with quotas and its own executions.

Implemented fields (migrations `000001` and `000002`):

- `id` UUID primary key
- `token_hash` unique SHA-256 verifier, never the raw cookie token
- `created_at`, `expires_at` (30-day absolute lifetime; not extended by activity)
- `revoked_at` nullable; immediate logical revocation
- abuse/rate metadata only where justified and privacy-reviewed (none added in Milestone 2)

CSRF tokens are derived per request and are not stored in this table. Cleanup indexes are `(expires_at, id)` and a partial `(revoked_at, id) WHERE revoked_at IS NOT NULL`. Do not retain raw IP addresses as account identity. If IP-derived rate data is retained, define truncation/TTL and disclose it.

### Milestone 2 implemented `execution_jobs`

Additive migration `000002_sessions_jobs_retention.sql` creates `execution_jobs` with:

- `id` UUID primary key, `session_id` FK to `anonymous_sessions(id) ON DELETE RESTRICT`
- `idempotency_key_hash`, `request_fingerprint` each fixed 32-byte HMAC-SHA-256 values
- bounded `language_id`, server-resolved `resolved_mock_profile`
- constrained `status` (`queued`, `mock_processing`, `cancel_requested`, `completed`, `cancelled`, `infrastructure_failed`) and `phase` (`queue`, `mock_processing`, `cleanup`) with status/phase consistency checks
- `created_at`, `updated_at`, optional `started_at`, `finished_at`, `cancel_requested_at`, and `expires_at`

Constraints enforce valid language/status/phase, digest lengths, timestamp ordering, terminal-implies-finished, and unique `(session_id, idempotency_key_hash)`. Indexes are `(expires_at, id)` and `(session_id, status, id)`. No source, stdin, output, result, lease or outbox columns are created. The future entities below are not part of Milestone 2.

### `executions`

Purpose: durable lifecycle and operational metadata.

Fields:

- `id` UUID primary key
- `session_id` foreign key
- `idempotency_key_hash`
- `language_id`, `toolchain_release`
- `status`, `phase`
- `created_at`, `accepted_at`, `started_at`, `finished_at`, `expires_at`
- `worker_id`, `lease_expires_at`, monotonically increasing `fencing_token`
- `attempt_count`
- nullable `exit_code`
- `compile_duration_ms`, `run_duration_ms`
- nullable `memory_bytes`, `memory_measurement`
- `failure_code`, `output_truncated`
- `cancel_requested_at`

Do not put source/stdin in this row. Do not store raw error stack traces.
This table supports lifecycle/operations only; MVP exposes no user-facing execution-history list.

### `execution_payloads`

Purpose: temporary source/stdin required by queued/active jobs.

Fields:

- `execution_id` primary key/foreign key
- encrypted payload or separately encrypted source and stdin
- encryption/key version metadata, if application-level encryption is used
- `created_at`, `expires_at`

Access is limited to the API and worker retrieval path. Delete on terminal completion or expiry. The exact encryption/key management approach requires a Phase 0 decision.

### `execution_results`

Purpose: short-lived, bounded terminal output/result snapshot for reconnect. Live chunks are carried by the separate transient Redis event stream.

Fields:

- `execution_id` primary key/foreign key
- bounded `stdout`, `stderr` or a bounded result reference
- `output_bytes`, `output_truncated`
- `created_at`, `expires_at`

Proposed TTL is one hour, pending approval; use the same proposed TTL for the Redis event stream. Do not copy this data into logs or long-lived analytics.

### `outbox`

Purpose: reliably enqueue work after execution creation.

Fields:

- `id` primary key
- `aggregate_id` (execution ID)
- event type/version and minimal payload (execution ID only)
- `created_at`, `published_at`, `attempt_count`, `last_error_code`

Dispatcher retries publication. Duplicate publication is expected and safe.

## 3. Redis data

- Asynq queue task payload: execution ID only.
- Event stream: bounded state/output events with short TTL; no source/stdin.
- Rate-limit counters: short-lived and scoped by session/IP policy.
- Redis loss must not make PostgreSQL state ambiguous. Recovery/requeue uses outbox and lease reconciliation.

Redis persistence, event retention, and whether queue and transient events share an operational Redis deployment remain deployment decisions.

## 4. Indexes and constraints

Implemented Milestone 2 indexes:

- `execution_jobs(expires_at, id)` for bounded expired-job cleanup
- `execution_jobs(session_id, status, id)` for active-job counts and session-scoped batch selection
- unique `execution_jobs(session_id, idempotency_key_hash)`
- `anonymous_sessions(expires_at, id)` and partial `anonymous_sessions(revoked_at, id) WHERE revoked_at IS NOT NULL` for bounded session cleanup

Future logical indexes (not created in Milestone 2):

- `outbox(published_at, created_at)` for pending dispatch
- `execution_payloads(expires_at)` and `execution_results(expires_at)` for cleanup

Constraints implemented:

- Valid status/phase sets and status/phase consistency.
- Terminal states require `finished_at`; timestamps cannot predate creation; terminal-state immutability is enforced by conditional transitions.
- Unique session-scoped idempotency digest; fixed digest lengths.
- Jobs reference existing sessions with `ON DELETE RESTRICT`; cleanup must delete jobs before sessions.

Do not add partitioning until row volume and maintenance measurements justify it.

## 5. Retention implemented in Milestone 2 (approved)

| Data | Implemented policy |
|---|---|
| Source/stdin payload | Never persisted; validated and discarded |
| Output snapshot/event stream | Not implemented and never stored |
| Execution job metadata/idempotency | `LEAST(created_at + 30 days, session.expires_at)` |
| Anonymous session | 30 days absolute, not extended by activity; revocation immediate |
| Cleanup | Startup then hourly; ≤500 rows per transaction, ≤10 batches per pass, with `SKIP LOCKED`; jobs deleted before sessions; backlog retried next pass |
| Backups | Production backup retention/encryption remains a future launch decision |

Logical expiry and revocation are enforced immediately. Physical cleanup is bounded/best-effort and may lag under backlog; logs record sanitized backlog/failure events. Future real-execution source/output retention and encryption remain unimplemented proposals requiring approval before real user data.

## 6. Deferred schema

Do not create in MVP unless separately approved:

- `users`
- `snippets` / saved workspaces
- `user_preferences`
- persistent execution history
- collaboration/team membership

If added later, define owner/visibility, expiry, deletion, and access-control semantics before migrations.

## 7. Migration and operations

- Use versioned, reviewed migrations with rollback or forward-recovery procedures.
- Separate application roles by required access; the public API must not have broad database administration privileges.
- Monitor connection saturation, slow queries, cleanup lag, outbox age, and execution state/lease drift.
- Test restore and expiry behavior before production.
