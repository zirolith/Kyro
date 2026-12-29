# Kyro API Specification

**Status:** Milestone 2 mock-only API implemented; real-execution, queue/SSE, language-catalog and frontend contracts remain provisional and not authorized/implemented
**Approval status:** The Milestone 2 mock-only endpoints, session/CSRF behavior, idempotency and retention rules are implemented as recorded in §2, §3 and §7. Real-execution/SSE details remain provisional proposals and may not be treated as implemented contracts.
**API version:** `/v1` (mock-only control-plane contract)
**MVP identity:** anonymous browser session; no accounts
**Execution:** mock metadata lifecycle only in Milestone 2; real execution remains asynchronous and excluded from this milestone

## Contract status

- **Implemented in Milestone 2:** `POST /v1/session`, `DELETE /v1/session`, `POST /v1/executions`, `GET /v1/executions/{id}`, and `DELETE /v1/executions/{id}` with the metadata-only mock lifecycle and exact Origin/CSRF/session ownership behavior documented below.
- **Not implemented in Milestone 2:** `GET /v1/languages`, SSE events, real execution jobs, output/diagnostics results, or any real compiler/runtime integration. These remain subject to later approval.
- **Mandatory requirements:** same-origin HTTPS in production, strict body limits, anonymous session ownership checks, Origin/CSRF protection, idempotency bound to the session, no arbitrary commands/flags/paths/network options, no source/stdin/output in logs/metrics/storage, text-only output rendering when results are later implemented, and no disclosure of internal details must not be weakened.
- **Finalization:** Mock-only decisions are recorded here; any future real-execution contract must be explicitly approved before clients or handlers depend on it.

## 1. API conventions

- Same-origin HTTPS in production; JSON request/response bodies.
- Execution submission is asynchronous and returns `202 Accepted` only after durable acceptance.
- API errors use a stable machine-readable `code`, user-safe `message`, `request_id`, and optional field errors.
- Never return stack traces, host paths, internal addresses, or secret values.
- Apply strict body limits before decoding.
- Require idempotency for execution submission; bind idempotency keys to the anonymous session.
- Verify session ownership on every execution read, event stream, and cancellation request.
- Use `Cache-Control: no-store` for execution payload/result responses.

Exact endpoint and payload details in these conventions are provisional and may be refined during Phase 1A backend implementation; the security, ownership, limits, redaction, and no-internal-disclosure requirements remain mandatory.

## 2. Anonymous session

Implemented Milestone 2 policy:

- `POST /v1/session` creates or reuses a session and returns `csrf_token` plus `expires_at`. It requires an exact configured Origin and an empty body.
- Sessions have a 30-day absolute lifetime and are not extended by activity. Session tokens are 256-bit random opaque values; PostgreSQL stores only their SHA-256 verifier.
- The CSRF token is deterministically derived as HMAC-SHA-256 over a versioned domain and session UUID using the raw session token as key, encoded as unpadded base64url. It is returned by bootstrap and delivered in the CSRF cookie; no raw CSRF token or CSRF hash is stored. Bootstrap repairs missing/mismatched cookies by returning the same derived token, so concurrent tabs for an established session converge without token rotation. Rotation occurs only by revoking and replacing the session.
- Cookies use `Path=/`, no `Domain`, `HttpOnly`, and `SameSite=Strict`; policy follows the canonical public Origin scheme. HTTP origins use `kyro_session_dev` and `kyro_csrf_dev` without `Secure`; HTTPS origins use `__Host-kyro_session` and `__Host-kyro_csrf` with `Secure`. Invalid origins and production startup are rejected because only mock execution exists. Duplicate or malformed session cookies are explicitly cleared and replaced with a new session pair; duplicate/mismatched CSRF cookies are cleared and repaired to the derived token.
- Unsafe methods require exact Origin plus `X-Kyro-CSRF` matching both the CSRF cookie and the server-derived token, compared in constant time.
- `DELETE /v1/session` revokes immediately, requests cancellation for active jobs, and clears cookies after commit.
- Cookie-less simultaneous initial bootstraps are required to be single-flighted by a future browser client; established-session bootstrap is concurrency-safe.

The session identifies a quota/ownership principal, not a user account. Bearer secrets are never placed in URLs.

## 3. Endpoints

The mock-only endpoints below are implemented as specified. Other endpoint examples in this section remain future proposals. Security, ownership, bounded-output, and no-payload-disclosure requirements remain mandatory.

### `GET /v1/languages` — not implemented in Milestone 2

Proposed endpoint that would return enabled language and toolchain capabilities.

Example shape:

```json
{
  "languages": [
    {
      "id": "c",
      "label": "C",
      "toolchain_release": "configured-release-id",
      "template_id": "hello",
      "capabilities": {
        "stdin": true,
        "format": false,
        "memory_metric": false
      },
      "availability": "enabled"
    }
  ]
}
```

The example value is illustrative; exact toolchain releases and formatter support remain unresolved. Do not advertise a version that is not present in the worker image.

### `POST /v1/executions` — implemented mock-only contract

Creates a metadata-only mock job. Requires the session, exact Origin, CSRF header/cookie, `application/json`, and exactly one printable-ASCII `Idempotency-Key` header.

Request (unknown fields, duplicate keys, trailing JSON, invalid UTF-8 and explicit nulls are rejected):

```json
{
  "language": "python",
  "source": "print(input())",
  "stdin": "hello\n"
}
```

`toolchain_release` is not client-controlled in Milestone 2; the server resolves a fixed mock profile (`kyro-mock-v1/<language>`). Source/stdin are validated at 256 KiB/64 KiB decoded limits, used transiently for fingerprinting, and discarded. They are never persisted or passed to the mock driver.

Response: `202 Accepted` for a new job, `200 OK` plus `Idempotency-Replayed: true` for an exact replay.

```json
{
  "id": "opaque-execution-id",
  "status": "queued",
  "phase": "queue",
  "language": "python",
  "mock_profile": "kyro-mock-v1/python",
  "execution_mode": "mock",
  "created_at": "timestamp",
  "updated_at": "timestamp",
  "expires_at": "timestamp",
  "status_url": "/v1/executions/opaque-execution-id"
}
```

Validation and idempotency:

- `language` is one of `c`, `cpp`, `python`, `java`, `rust`, `javascript`; `source` is required and non-empty; `stdin` is optional and normalized to empty.
- No user-provided command, compiler flags, environment, package manifest, file path, or network option is accepted.
- Idempotency is scoped to the session with HMAC key binding and a separate HMAC-SHA-256 fingerprint over language, exact decoded source/stdin bytes and the resolved mock profile. Reusing a key with a different request returns `409 idempotency_conflict`; matching replay creates no row and consumes no capacity. Replay comparison uses the profile stored on the original job.
- Idempotency replay/conflict is checked before per-session and global capacity rejection, including under the serialized creation transaction.
- Source/stdin are never stored or encrypted because no payload is retained in this milestone; real-execution retention/encryption remains a future decision.

### `GET /v1/executions/{id}` — implemented mock-only contract

Returns current metadata state only when the session owns the job. Foreign and nonexistent IDs return the same `404 not_found`. The response has the same metadata shape as submission plus optional `started_at`, `finished_at` and `cancel_requested_at`. It never contains source, stdin, stdout, stderr, diagnostics, exit code or fabricated execution metrics. Expired/revoked sessions are unauthorized; `Cache-Control: no-store` is mandatory.

### `GET /v1/executions/{id}/events` — not implemented in Milestone 2

Proposed Server-Sent Events contract for a later milestone. No SSE endpoint exists in Milestone 2. Requires same-origin anonymous session and execution ownership when later implemented. Event IDs support reconnect if the event store still retains the stream.

Event types:

- `state`: status/phase transition
- `stdout`: bounded output chunk
- `stderr`: bounded output chunk
- `diagnostic`: structured compiler diagnostic when available
- `metrics`: final/updated measured metrics
- `terminal`: completed, compile_failed, runtime_failed, timed_out, resource_limited, cancelled, or infrastructure_failed

Events never include source code, secrets, host details, or arbitrary HTML. Live event chunks are held in a bounded short-lived Redis event stream; a bounded terminal result snapshot is retained in PostgreSQL with the same proposed one-hour TTL. Both TTLs require approval. After expiry, execution metadata may remain for operations, but output is no longer available.

SSE event names, fields, event-ID/reconnect cursor behavior, and snapshot-versus-replay details are provisional and may be finalized during Phase 1A backend implementation. Same-origin session ownership, bounded event size, no source/secrets in events, and short retention limits remain mandatory.

### `DELETE /v1/executions/{id}` — implemented mock-only contract

Requests cancellation of an owned job. A queued/processing job transitions to `cancel_requested` (`202 Accepted`); terminal jobs return their existing state (`200 OK`). The mock driver conditionally confirms `cancelled`; terminal states are immutable. Repeated cancellation is idempotent. No sandbox exists in Milestone 2.

### Deferred endpoints

No snippet, account, cloud-save, history, collaboration, dependency, or live-stdin endpoints are included in MVP.

## 4. Status values

Milestone 2 metadata-only statuses: `queued`, `mock_processing`, `cancel_requested`, `completed`, `cancelled`, `infrastructure_failed`. Future real-execution proposals (`starting`, `compiling`, `running`, `compile_failed`, `runtime_failed`, `timed_out`, `resource_limited`) are not accepted or emitted by Milestone 2.

Allowed mock transitions: `queued → mock_processing → completed`; cancellation of `queued`/`mock_processing` transitions to `cancel_requested` then `cancelled`; startup/shutdown/failure reconciliation terminalizes nonterminal jobs as `infrastructure_failed`, except shutdown converts `cancel_requested` to `cancelled`. Terminal states are immutable. `cancel_requested` is not terminal.

Future real-execution transition/result mapping remains provisional and unimplemented. Terminal-state immutability remains mandatory.

## 5. Error responses

Example:

```json
{
  "error": {
    "code": "quota_exceeded",
    "message": "You have reached the current run limit. Try again later.",
    "request_id": "request-id",
    "fields": []
  }
}
```

Expected HTTP classes include malformed/unsupported input, unauthorized or inaccessible execution, rate/quota rejection, not found, queue overload, and internal service failure. Do not disclose whether another session owns an execution ID.

## 6. Limits and security behavior

- Milestone 2 enforces a 2 MiB encoded JSON cap with separate 256 KiB source and 64 KiB stdin decoded limits. Strict JSON rejects duplicate keys, unknown fields, trailing values, explicit nulls and invalid UTF-8.
- State-changing routes require exact configured Origin and CSRF header/cookie verification; no wildcard CORS is enabled.
- Global mock concurrency is capped at 4 in-flight jobs per process and 2 active jobs per session (active = `queued`, `mock_processing`, `cancel_requested`), with no waiting queue. Per-session and global capacity rejection happen only after idempotency replay/conflict checks.
- Do not expose raw Redis/PostgreSQL errors. Stable error envelope includes machine code, safe message, request ID and optional field errors.
- Apply idempotency to submission retries; same key/same body replays current metadata, same key/different body is `409`.
- Never include source, stdin, stdout, session/cookie/CSRF values, idempotency keys or execution IDs as log/metric fields.
- Real-execution quotas, SSE reconnect and output/result TTLs remain unimplemented proposals for later milestones.

## 7. Contract decisions and approval path

### Implemented Milestone 2 resolutions

- Anonymous quota values for public launch are not implemented; local mock capacity limits are 4 global/2 per session.
- Session bootstrap endpoint, cookie names/policy, deterministic CSRF derivation/repair, and session-bound hash-only storage are implemented above.
- Idempotency key format, HMAC binding/fingerprints, replay/conflict behavior and 30-day retention cap are implemented above.
- Source/stdin are never persisted in Milestone 2; job metadata/retention is capped at 30 days or session expiry.
- Mock statuses, conditional transitions, startup recovery and shutdown reconciliation are implemented above.
- Basic error codes/mappings are implemented for the mock routes; raw internal errors are never exposed.

### Remaining provisional/future items (not authorized by Milestone 2)

- Real-execution per-language resource/deadline ceilings and quota windows.
- Output/diagnostic/result retention and whether future status responses include result snapshots.
- Future real-execution status mapping, diagnostics, SSE event fields/reconnect cursors and live result delivery.
- The production sandbox and guest/host I/O protocol, deferred to Phase 1B; no real execution is authorized or implemented.
