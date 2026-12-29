# Kyro System Architecture

**Status:** Phase 0 architecture proposal plus Milestone 2 metadata-only local control plane implemented
**Confirmed boundary:** code never runs in the API process or directly on the host
**Milestone 2 boundary:** single Go API process, PostgreSQL session/job metadata, bounded metadata-only mock lifecycle; no Redis, queue/outbox, SSE, worker or real execution exists in this milestone
**Unresolved:** production sandbox choice (Firecracker vs gVisor), exact toolchain releases, deployment provider, launch SLO/capacity

## 1. Architecture overview

```text
React + TypeScript + Vite + Monaco
          │ same-origin REST + SSE
          ▼
Go modular control plane ───────── PostgreSQL
          │                         ├─ execution state
          │                         ├─ transient payload metadata
          │                         └─ transactional outbox
          └──────── Redis ──────────┘
                    ├─ Asynq task queue
                    └─ bounded, short-lived live output/event stream
                              │ execution ID only
                              ▼
                    isolated worker coordinator
                              │ narrow private control channel
                              ▼
                    sandbox host agent / runtime
                              │ one fresh boundary per run
                              ▼
                    Firecracker microVM OR gVisor sandbox
                    (decision remains open pending evaluation)
```

## 2. Trust boundaries

1. **Browser:** user-controlled code/input; no execution trust.
2. **Internet-facing API:** validates, authenticates the anonymous session, enforces quotas, and coordinates jobs; no compiler/runtime process execution and no host sandbox privileges.
3. **PostgreSQL/Redis:** private network only. Queue payloads contain IDs, not source. Treat outputs as user data.
4. **Worker coordinator:** consumes jobs and manages lifecycle; has no public ingress. It does not evaluate arbitrary source in its own process.
5. **Sandbox host agent:** smallest practical privileged component, isolated from API exposure; accepts only validated execution IDs and fixed resource profiles.
6. **Sandbox guest/process:** hostile. No credentials, host mounts, internal network, or unrestricted outbound network.

## 3. Frontend architecture

Use feature boundaries:

- `app`: routes, app shell, error boundaries.
- `features/workspace`: language selection, per-language editor model, local drafts, settings.
- `features/execution`: request lifecycle, SSE, cancel, bounded output state.
- `shared/api`: generated or contract-validated transport types.
- `shared/ui`: buttons, dialogs, status, notifications, accessible split pane.

Load Monaco lazily. Configure the editor worker path for the selected Vite build. Use model identities per language so switching does not overwrite drafts. The browser never supplies shell commands or arbitrary execution arguments.

## 4. Go control plane modules

Suggested package boundaries:

- `httpapi`: routing, request validation, response/error format.
- `session`: anonymous session issuance and verification.
- `quota`: request limits, concurrency, aggregate rate/abuse controls.
- `language`: versioned capabilities/templates/formatter flags.
- `execution`: state machine, idempotency, cancellation, result metadata.
- `storage`: PostgreSQL repositories and migrations.
- `outbox`: reliable queue publication from committed state.
- `queue`: Asynq adapter and retry policy.
- `events`: bounded execution event publication and SSE subscription.
- `sandboxclient`: authenticated client to the isolated worker/host agent.
- `observability`: structured logging, metrics, tracing, redaction.

Keep the API and worker coordinator as separate deployable processes when needed, but within the same modular codebase initially. Keep the privileged host agent independently constrained.

## 5. Execution job lifecycle

1. Validate payload size, language, toolchain release, session, and quota.
2. In a PostgreSQL transaction, create an `accepted` execution, short-lived encrypted payload, and outbox item.
3. Dispatcher publishes an Asynq job containing only the execution ID.
4. Worker atomically claims the execution, increments a fencing token, and records its lease.
5. Worker asks the host agent to create a fresh sandbox with fixed language/resource configuration.
6. Host agent supplies code and stdin through a bounded private channel; guest has no external network.
7. Sandbox supervisor captures compile output, runtime stdout/stderr, exit status, elapsed time, and any available memory measurement.
8. Bounded live events are published through Redis; a bounded terminal result snapshot and terminal state are committed to PostgreSQL once.
9. Sandbox and ephemeral files are destroyed; source/stdin payload is deleted according to the approved retention policy.
10. Lease sweeper and orphan cleanup reconcile worker crashes and missed terminal updates.

Asynq documents at-least-once delivery. DB claim/lease/fencing and terminal-state idempotency are mandatory. Queue uniqueness must not be treated as the correctness boundary.

## 6. API and event transport

See [API Specification](API_SPECIFICATION.md). Initial protocol:

- REST submit, inspect, and cancel.
- SSE for queued/phase/output/terminal events.
- Pre-run stdin in the submission body; no live stdin endpoint in MVP.
- Reconnect by execution ID/event cursor; never resubmit merely because a stream disconnected.
- `GET /v1/languages` returns capabilities from pinned manifests.

## 7. Data and persistence

- PostgreSQL is authoritative for execution state and outbox.
- Redis/Asynq is delivery infrastructure, not the sole source of truth.
- Redis live event data is bounded and short-lived; do not include source in queue or event payloads. A bounded terminal output snapshot may be stored in PostgreSQL for the same proposed one-hour TTL.
- Source/stdin are encrypted while pending/running and removed on terminal completion/expiry.
- Output and metadata retention remain proposed pending owner approval; see [Database Design](DATABASE_DESIGN.md).
- Cloud snippets/accounts are deferred.

## 8. Error handling and resilience

- Use typed error categories and stable API error codes.
- Avoid surfacing infrastructure addresses, host paths, stack traces, or secrets.
- Queue submission is transactional through an outbox to avoid a committed execution with lost queue work.
- Duplicate deliveries are safe; worker lease expiry and fencing prevent stale workers from overwriting newer state.
- Queue saturation returns explicit overload; no silent drop.
- API, worker, queue, and sandbox health are independently observable.
- Cancellation is asynchronous: do not show terminal `cancelled` until the supervisor confirms termination.

## 9. Observability

Log request ID, execution ID, state transition, language ID, worker ID, and bounded operational error class. Never log source, stdin, stdout/stderr, session secrets, or authorization cookies.

Metrics include queue depth/wait, per-language compile/run time, status counts, timeouts, output truncations, cancellation latency, worker/sandbox creation and cleanup, resource use, DB/Redis health, and rejected quota events. Avoid user IDs, source, and execution IDs as metric labels.

Numeric SLOs and capacity targets require an agreed launch profile and load test; none are asserted here.

## 10. Deployment and local development

### Local macOS

- Frontend, Go control plane, PostgreSQL, and Redis may run as local development dependencies after implementation approval.
- Use a mock execution service by default.
- Real submitted code requires a dedicated Linux sandbox worker; no host subprocess fallback.
- Do not assume Docker Desktop supplies Firecracker/KVM or a production-equivalent gVisor boundary.

### Staging/production

- Static frontend and stateless API behind TLS/WAF/reverse proxy.
- Private PostgreSQL and Redis.
- Dedicated Linux worker hosts in a private, restricted subnet; no public ingress.
- Outbound policy denies access from guests and blocks metadata/internal destinations.
- Versioned toolchain artifacts, immutable base images, least-privilege service identities, patching, backups, retention automation, and rollback.
- Begin with a single Linux architecture/worker class; expand based on compatibility and measured load.

## 11. Scalability without premature microservices

- Horizontally scale stateless API replicas and worker capacity separately.
- Apply fair scheduling per anonymous session and global admission control.
- Start with one logical execution queue; partition/pool by language only if metrics justify it.
- Keep PostgreSQL as state authority; add pooling/partitioning only after measurement.
- Treat Redis availability and persistence configuration as explicit operational choices.
- Do not reuse mutable sandboxes across executions. Consider prewarmed immutable bases only after isolation and benchmark evidence.

## 12. Architecture references

- [Firecracker design](https://github.com/firecracker-microvm/firecracker/blob/main/docs/design.md)
- [Firecracker production host setup](https://github.com/firecracker-microvm/firecracker/blob/main/docs/prod-host-setup.md)
- [gVisor security model](https://gvisor.dev/docs/architecture_guide/security/)
- [gVisor production guide](https://gvisor.dev/docs/user_guide/production/)
- [Asynq documentation](https://github.com/hibiken/asynq)
