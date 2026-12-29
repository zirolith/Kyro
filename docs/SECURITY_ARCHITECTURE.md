# Kyro Security Architecture

**Status:** Phase 0 threat model plus Milestone 2 metadata-only control-plane controls implemented; real execution/sandbox remains deferred and unauthorized
**Threat assumption:** submitted programs and all user-provided data are hostile
**Sandbox decision:** unresolved; Firecracker and gVisor must be evaluated before production selection
**Prohibition:** plain Docker alone is not an accepted security boundary for hostile multi-tenant code

## 1. Security objectives

1. A submitted program cannot execute inside the Go API process or directly on the host.
2. Each execution is isolated from other executions and from control-plane secrets/data.
3. Resource exhaustion is bounded and does not silently consume the worker fleet.
4. Outbound network access is disabled; internal and metadata endpoints are unreachable.
5. Source/stdin/output are handled as sensitive user data with defined retention and no routine logging.
6. Every run terminates and its sandbox is cleaned up on success, failure, timeout, cancellation, and worker loss.

## 1a. Milestone 2 implemented controls (mock-only, no code execution)

- An anonymous session is identified only by a 256-bit opaque `HttpOnly` cookie. PostgreSQL stores only its SHA-256 verifier. Sessions expire after 30 days absolute; revocation is immediate.
- CSRF tokens are deterministically derived with HMAC-SHA-256 using the raw session token and session UUID; neither raw CSRF tokens nor CSRF hashes are stored. Established-session bootstrap is concurrency-safe and does not rotate valid tokens. Missing/mismatched/legacy cookies are repaired to the same derived token; rotation follows session replacement/revocation.
- Cookies are `Path=/`, host-only, `HttpOnly`, `SameSite=Strict`, and their names/Secure flag follow the canonical public Origin scheme. HTTP origins use `kyro_session_dev`/`kyro_csrf_dev` without `Secure`; HTTPS origins use `__Host-kyro_session`/`__Host-kyro_csrf` with `Secure`. Invalid origins and production configuration are rejected while only mock execution exists. Bootstrap explicitly clears duplicate/malformed cookie sets before replacing them.
- All unsafe `/v1` routes require exact configured Origin plus CSRF header/cookie/server-token agreement. Session ownership is enforced for job reads/cancellation; foreign and nonexistent IDs return the same not-found response.
- JSON bodies are bounded before decode (2 MiB encoded; 256 KiB source and 64 KiB stdin decoded), strictly parsed, and rejected on duplicate keys, unknown fields, trailing values, explicit nulls and invalid UTF-8. Source/stdin are used only for validation and transient HMAC fingerprinting, never persisted/logged or passed to the mock driver.
- Idempotency keys are session-bound HMACs; request fingerprints use stored-profile-aware HMACs. Replay/conflict is checked before capacity admission, including under the serialized session transaction.
- Mock concurrency is bounded (4 global, 2 active per session; active statuses `queued`, `mock_processing`, `cancel_requested`) with nonblocking admission and exactly-once semaphore release. State transitions are conditional and terminal states immutable.
- Startup recovery failure is fail-closed (no listener). Shutdown stops admission, cancels mock goroutines cooperatively, reconciles remaining jobs, and exits non-zero on database reconciliation failure.
- Retention cleanup deletes expired jobs and jobs of revoked/expired sessions before sessions, bounded to 500 rows per transaction and 10 batches per pass. Logical expiry/revocation remains enforced during cleanup lag.
- Runtime database credentials retain DML only on session/job tables plus read-only `schema_migrations`; the migration role remains separate and owns DDL. Logs remain fail-closed and exclude source/stdin/output, cookies/CSRF/idempotency secrets and raw database errors.

## 2. Assets

- Host kernel, KVM, sandbox runtime, worker agent, and control plane.
- Other tenants' code, output, and execution state.
- PostgreSQL/Redis data, session tokens, deployment credentials, and secrets.
- Worker CPU, memory, storage, descriptors, process slots, queue capacity, and network.
- Integrity of toolchain images, compiler binaries, and execution result/state.
- User source, stdin, output, and privacy expectations.

## 3. Threat actors and scenarios

| Threat | Example impact | Required control |
|---|---|---|
| Malicious anonymous user | Fork/process/memory/output flood; queue saturation | Per-run and aggregate caps, quotas, admission control, watchdogs |
| Malicious program | Sandbox escape or host compromise | Fresh hardened boundary, least privilege, patching, monitoring, independent security review |
| Cross-tenant probing | Read another run's files/results or reuse state | Fresh per-run storage/VM, ownership checks, no mutable reuse, random IDs |
| Network pivot | Reach metadata, API, database, internal services, or internet | No guest network by default; host firewall/net namespace validation |
| Malicious compiler input | Exploit compiler/runtime or exceed resources during build | Compiler runs inside same hostile-code boundary; compile limits and patching |
| Queue/worker failure | Duplicate run, orphaned sandbox, lost final state | Idempotent claim, fencing, leases, sweeper, terminal-state constraints |
| Data disclosure | Code in logs, output retained unexpectedly, session leakage | Redaction, short TTL, access control, secure cookie, explicit privacy/retention |
| Supply-chain compromise | Modified toolchain/runtime image | Pinned digests, source provenance, scanning, review, rollback |
| API abuse | Request floods, oversized bodies, ID guessing, CSRF | TLS/WAF, request limits, quotas, session/ownership checks, CSRF/Origin controls |

## 4. Trust boundaries and controls

### Browser → API

- TLS; same-origin API where possible.
- Opaque secure anonymous session cookie; do not use client-provided user ID as authority.
- Verify ownership for read/cancel; strict request schema and body size.
- Rate limit by session and source IP; treat forwarded IP headers as trusted only from known proxy.
- Stable structured errors; never return stack traces, host paths, or credentials.
- Render output as text, not HTML.

### API → persistence/queue

- Private network and least-privilege service roles.
- Queue job payload contains execution ID only, never source/stdin/output.
- Transactional outbox prevents accepted jobs from being lost between database commit and enqueue.
- Idempotency and DB fencing protect against at-least-once queue delivery.
- Encrypt pending source/stdin at rest; expire/delete after terminal state or queue expiry.
- Keep source and output out of logs, traces, and metric labels.

### Worker → sandbox host

- Worker nodes have no public ingress and use a narrow authenticated control protocol.
- Host agent validates execution ID, selected language release, and fixed resource profile.
- Do not pass arbitrary user arguments, host paths, environment variables, or secrets.
- Dedicated unprivileged process identity and per-execution resource accounting.
- Supervisor enforces wall-clock timeout and terminates the sandbox.

### Sandbox → host/other tenants

- Evaluate one sandbox per execution; do not share mutable execution state.
- No external network device/routes. Apply host-level egress denial as defense in depth; explicitly block metadata and private control-plane ranges.
- No host filesystem mounts, container socket, credentials, device passthrough, or secrets.
- Read-only toolchain base; bounded ephemeral writable scratch.
- CPU, memory, process count, file size/storage, descriptors, and output limits are measured/enforced at appropriate host and guest layers.
- Destroy the runtime boundary after completion and on every abnormal path.

## 5. Firecracker and gVisor evaluation

Neither runtime is selected by this document.

### Firecracker

- Evaluate one fresh microVM per execution on Linux/KVM.
- Production design must include Firecracker's recommended jailer/process constraints, seccomp, namespaces, cgroups, resource caps, patched host, and host-level network filtering.
- Firecracker documentation explicitly states it does not filter guest egress traffic; host firewall policy is required.
- Trade-offs to measure: host requirements, guest boot/cold-start, memory overhead, toolchain image handling, guest/host communication, operational complexity, and cleanup reliability.
- Do not assume nested virtualization is suitable. The production host model must be validated.

### gVisor

- Evaluate `runsc` as a userspace-kernel isolation layer on Linux.
- Validate compatibility of every compiler/runtime, filesystem behavior, process limits, networking disabled mode, observability, and performance.
- Host cgroups and network policy remain necessary; gVisor documentation describes compatibility/performance trade-offs and limits of its isolation/resource model.
- Trade-offs to measure: syscall compatibility, runtime behavior, syscall overhead, operational integration, and the residual risk accepted versus microVM isolation.

### Selection gate

Document a comparative test report and owner decision before production execution. If either runtime fails compatibility, resource, or security requirements, revise the design; do not silently fall back to plain Docker. The security review must evaluate the whole host configuration and control plane, not only the runtime name.

## 6. Candidate resource and abuse limits

See [Compiler Engine](COMPILER_ENGINE.md) for candidate per-execution ceilings. Limits are not final until measured. In addition:

- Limit queued and concurrent executions per anonymous session and globally.
- Enforce request-body and output-event size caps.
- Reject unsupported toolchain IDs and all dependency/network requests.
- Apply a maximum queue wait/expiry and overload response.
- Cap logs and telemetry; attacker-controlled stderr must not exhaust storage.
- Establish IP/session reputation and abuse-response procedures before public launch.
- Do not add CAPTCHA or account requirements without product/security review; this remains an unresolved abuse-control option.

## 7. Data protection and retention

Implemented in Milestone 2:

- Public API source/stdin are validated and discarded; no payload, output or event table exists and nothing is passed to the mock driver.
- Job metadata and idempotency digests retain for at most 30 days from creation, capped at owning-session expiry. Sessions have a 30-day absolute lifetime; revocation immediately blocks access.
- Cleanup runs at startup and hourly in bounded batches, deleting job rows before session rows and tolerating backlog. Backups/restore policy and public privacy notice remain future launch work.
- No source, stdin, output, cookies, CSRF/idempotency secrets or raw database errors appear in application logs, traces, or metrics.

Still proposed for future milestones (not approved/implemented):

- Source/stdin encryption while queued/running and deletion on terminal state or queue expiry.
- Bounded output event/result retention (proposal: one hour) and reconnect snapshots.
- Cloud saves and execution history are excluded from MVP.

Approve exact future TTLs, encryption/key management, backup deletion behavior, and privacy notice before real-user execution or public launch.

## 8. Sandbox validation matrix

Run only in an authorized, isolated test environment. Test cases should verify expected denial/termination outcomes rather than rely on claims.

| Test family | Expected evidence |
|---|---|
| Network | Internet, DNS, metadata, loopback-to-host, private control-plane, and cross-tenant destinations are unreachable. |
| Filesystem | Host paths/secrets are not visible; scratch is bounded and discarded. |
| Resource exhaustion | CPU loop, memory growth, process creation, output flood, large files, and descriptor growth are capped/terminated. |
| Lifecycle | Success, compile failure, timeout, cancel, worker kill, and runtime crash all clean up. |
| Isolation | Concurrent jobs cannot read/write another job's source, scratch, output, or state. |
| Protocol | Guest cannot forge execution IDs, choose arbitrary command/arguments, or talk to queue/database. |
| Observability | No source/stdin/output appears in ordinary logs, traces, or metric labels. |
| Supply chain | Toolchain digest, scan/review result, provenance, and rollback artifact are recorded. |

## 9. Security release gates

- Written threat-model review by product and security owners.
- Firecracker/gVisor comparison with reproducible compatibility and resource measurements.
- No unresolved critical/high findings in the selected sandbox/control-plane review.
- Linux-host patching, access, incident, and cleanup runbooks.
- Automated checks for network denial, resource caps, ownership, retention, and secret/log redaction.
- Independent security assessment before opening production execution broadly.

## 10. References

- [gVisor security model](https://gvisor.dev/docs/architecture_guide/security/)
- [gVisor compatibility](https://gvisor.dev/docs/user_guide/compatibility/)
- [gVisor production guide](https://gvisor.dev/docs/user_guide/production/)
- [Firecracker design](https://github.com/firecracker-microvm/firecracker/blob/main/docs/design.md)
- [Firecracker production host setup](https://github.com/firecracker-microvm/firecracker/blob/main/docs/prod-host-setup.md)
- [Firecracker prerequisites](https://github.com/firecracker-microvm/firecracker/blob/main/docs/getting-started.md)
