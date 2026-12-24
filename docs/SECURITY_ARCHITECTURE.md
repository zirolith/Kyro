# Kyro Security Architecture

**Status:** Phase 0 threat-model draft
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

Proposed, not yet approved:

- Source/stdin encrypted while queued/running and deleted on terminal state or queue expiry.
- Event/output data bounded and retained briefly (proposal: one hour) for reconnect.
- Operational metadata kept for limited retention (proposal: 30 days), without source/output.
- No code or output in application logs, standard traces, or metrics.
- Cloud saves and execution history are excluded from MVP.

Approve exact TTLs, encryption/key management, backups, deletion behavior, and privacy notice before production.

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
