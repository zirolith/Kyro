# Kyro API Specification

**Status:** Provisional API contract proposal; final contract approval occurs during Phase 1A backend implementation
**Approval status:** No endpoint, payload, or behavior in this document is an approved contract unless explicitly marked approved. Security requirements in this document remain mandatory and may not be weakened without explicit owner approval.
**API version:** `/v1` (provisional)
**MVP identity:** anonymous browser session; no accounts
**Execution:** asynchronous; pre-run stdin; no live stdin

## Contract status

- **Approved contracts:** none finalized yet.
- **Provisional proposals:** all endpoint paths, request/response fields, cookie/session and CSRF mechanics, idempotency behavior, execution status semantics, SSE behavior, error mappings, and retention values described below are proposals pending Phase 1A backend implementation review.
- **Mandatory requirements:** same-origin HTTPS in production, strict body limits, anonymous session ownership checks, Origin/CSRF protection, idempotency bound to the session, no arbitrary commands/flags/paths/network options, no source/stdin/output in logs/metrics/queue payloads, text-only output rendering, and no disclosure of internal details must not be weakened.
- **Finalization:** API contract decisions may be finalized during Phase 1A backend implementation. Approved decisions must be recorded in this document or an ADR before clients or handlers depend on them.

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

The browser receives an opaque, secure, HttpOnly, SameSite cookie over TLS. The session identifies a quota principal, not a user account. Store only a verifier/hash server-side if persistence is needed. Rotate/expire according to the approved session policy.

Enforce Origin/CSRF checks for state-changing requests. Do not put bearer secrets in URLs. SSE should use the same-origin cookie and per-execution ownership checks.

The session-bootstrap endpoint, cookie name/TTL, CSRF token issuance/validation, and rotation schedule are provisional and may be finalized during Phase 1A backend implementation. Session ownership checks, Origin/CSRF enforcement, secure HttpOnly cookie handling, hash-only server-side storage, and the prohibition on bearer secrets in URLs remain mandatory.

## 3. Endpoints

Endpoint paths, payload fields, and examples in this section are provisional proposals and may be finalized during Phase 1A backend implementation, including any explicit session-bootstrap endpoint. Security, ownership, bounded-output, and no-payload-disclosure requirements remain mandatory.

### `GET /v1/languages`

Returns the currently enabled language and toolchain capabilities.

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

### `POST /v1/executions`

Creates an asynchronous run. Requires the `Idempotency-Key` header.

Request:

```json
{
  "language": "python",
  "toolchain_release": "configured-release-id",
  "source": "print(input())",
  "stdin": "hello\n"
}
```

Response: `202 Accepted`

```json
{
  "id": "opaque-execution-id",
  "status": "queued",
  "events_url": "/v1/executions/opaque-execution-id/events",
  "status_url": "/v1/executions/opaque-execution-id"
}
```

Validation:

- Language and toolchain release must exactly match enabled capabilities.
- Source and stdin are bounded. Stdin may be empty; source validation follows the selected language contract.
- No user-provided command, compiler flags, environment, package manifest, file path, or network option.
- Rate limits and quota checked before durable acceptance.
- Source/stdin are encrypted while pending/running and deleted under the approved retention policy.

### `GET /v1/executions/{id}`

Returns current state or bounded terminal summary owned by the session:

```json
{
  "id": "opaque-execution-id",
  "status": "completed",
  "phase": "cleanup",
  "exit_code": 0,
  "compile_duration_ms": 31,
  "run_duration_ms": 12,
  "memory_bytes": null,
  "memory_measurement": null,
  "stdout": "hello\n",
  "stderr": "",
  "output_truncated": false,
  "created_at": "timestamp",
  "finished_at": "timestamp"
}
```

Do not fabricate memory metrics. While active, a bounded current snapshot may be read from the transient event store; terminal output is available from the short-lived result record. Result availability is subject to the applicable short retention period, which remains provisional pending approval before real user data. Whether a status response includes a terminal output snapshot or requires event replay is also provisional and will be finalized during Phase 1A backend implementation. This is not an execution-history listing feature.

### `GET /v1/executions/{id}/events`

Server-Sent Events. Requires same-origin anonymous session and execution ownership. Event IDs support reconnect if the event store still retains the stream.

Event types:

- `state`: status/phase transition
- `stdout`: bounded output chunk
- `stderr`: bounded output chunk
- `diagnostic`: structured compiler diagnostic when available
- `metrics`: final/updated measured metrics
- `terminal`: completed, compile_failed, runtime_failed, timed_out, resource_limited, cancelled, or infrastructure_failed

Events never include source code, secrets, host details, or arbitrary HTML. Live event chunks are held in a bounded short-lived Redis event stream; a bounded terminal result snapshot is retained in PostgreSQL with the same proposed one-hour TTL. Both TTLs require approval. After expiry, execution metadata may remain for operations, but output is no longer available.

SSE event names, fields, event-ID/reconnect cursor behavior, and snapshot-versus-replay details are provisional and may be finalized during Phase 1A backend implementation. Same-origin session ownership, bounded event size, no source/secrets in events, and short retention limits remain mandatory.

### `DELETE /v1/executions/{id}`

Requests cancellation. Returns `202` with `cancel_requested` while the supervisor terminates the sandbox. Return terminal `cancelled` only after termination is confirmed. Repeated cancellation is idempotent.

### Deferred endpoints

No snippet, account, cloud-save, history, collaboration, dependency, or live-stdin endpoints are included in MVP.

## 4. Status values

`queued`, `starting`, `compiling`, `running`, `completed`, `compile_failed`, `runtime_failed`, `timed_out`, `resource_limited`, `cancel_requested`, `cancelled`, `infrastructure_failed`.

Transitions are monotonic. A terminal state cannot be overwritten by a stale worker. `cancel_requested` is not terminal.

Status values and monotonic transition rules are the intended semantics; the exact mapping of nonzero exit codes, runtime failures, resource-limit truncation precedence, and terminal-result details is provisional and subject to Phase 1A backend implementation review. Terminal-state immutability and supervisor-confirmed cancellation remain mandatory.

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

- Enforce body/input limits from the configured execution profile; numeric values are provisional until approved before real user data.
- Use same-origin/CORS allowlist and CSRF/Origin controls.
- Protect public endpoints with rate, concurrency, and aggregate quotas.
- Do not expose raw Redis/PostgreSQL errors.
- Apply idempotency to retries and reconnect logic.
- Avoid storing output longer than the applicable result TTL, which remains provisional pending approval.
- Do not include source, stdin, stdout, session ID, or execution ID as metric labels.

## 7. Provisional contract decisions and approval path

The following decisions remain provisional and may be finalized during Phase 1A backend implementation:

- Exact toolchain release identifiers and version negotiation.
- Final source/input/output ceilings and per-language deadlines; proposed values are configuration pending approval.
- Exact anonymous quota windows and response headers.
- Event and output retention duration, and whether a status response includes an output snapshot or requires event replay.
- Exact session-bootstrap endpoint, cookie name/TTL, CSRF token delivery/validation, and rotation schedule, without weakening session ownership, Origin/CSRF enforcement, or HttpOnly/Secure cookie requirements.
- Exact idempotency key format, replay/conflict response shapes, and retention period, without weakening session binding or duplicate-execution prevention.
- Exact mapping of nonzero exits, runtime failures, resource limits, and truncation/limit precedence, without weakening monotonic transitions or terminal-state immutability.
- SSE event field details and reconnect cursor behavior, without weakening same-origin session ownership, bounded events, payload redaction, or retention limits.
- Exact error codes and HTTP mappings, without weakening the stable machine-readable error envelope or no-internal-disclosure rules.
- The production sandbox and guest/host I/O protocol, deferred to Phase 1B.

API contract decisions may be finalized during Phase 1A backend implementation rather than before it. Until explicitly approved and recorded in this document or an ADR, these items are provisional proposals and must not be treated as committed contracts. No Phase 1B real-code execution, Linux sandbox evaluation, or production launch is authorized by this document.
