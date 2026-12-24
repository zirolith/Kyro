# Kyro Database Design

**Status:** Phase 0 logical schema proposal
**Primary database:** PostgreSQL
**Queue/event infrastructure:** Redis; not the authoritative execution database
**MVP:** anonymous execution only, no accounts/snippets/history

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

Fields:

- `id` UUID primary key
- `token_hash` unique, never raw cookie token
- `created_at`, `expires_at`, optional `last_seen_at`
- abuse/rate metadata only where justified and privacy-reviewed

Do not retain raw IP addresses as account identity. If IP-derived rate data is retained, define truncation/TTL and disclose it.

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

Recommended logical indexes:

- `executions(session_id, created_at DESC)`
- `executions(status, created_at)` for sweeper/worker operations
- unique `(session_id, idempotency_key_hash)` over the defined idempotency retention period
- `outbox(published_at, created_at)` for pending dispatch
- `execution_payloads(expires_at)` and `execution_results(expires_at)` for cleanup

Use check/transition constraints where practical:

- Valid status set only.
- Terminal states cannot transition back to active states.
- One active fenced lease per execution ID.
- Payload/result rows reference an existing execution.

Do not add partitioning until row volume and maintenance measurements justify it.

## 5. Retention proposal — approval required

| Data | Proposal |
|---|---|
| Source/stdin payload | Delete when terminal or when queue wait expires |
| Output snapshot/event stream | Short TTL; proposal one hour |
| Execution operational metadata | Limited retention; proposal 30 days |
| Anonymous session | Expire with session policy; hash only |
| Backups | Must not silently extend code/output retention; define deletion/expiry behavior |

These are proposals, not approved retention commitments. Privacy notice, encryption, key rotation, backups, and deletion behavior must be finalized before public launch.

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
