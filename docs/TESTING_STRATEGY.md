# Kyro Testing Strategy

**Status:** Phase 0 strategy updated after Milestone 2
**Current state:** Milestone 1/2 Go backend and PostgreSQL/mock control-plane tests exist and run; frontend/real sandbox suites remain future work
**Execution test environment:** dedicated isolated Linux worker for future real execution; local macOS/Milestone 2 uses only a metadata-only mock lifecycle with no code execution

## 1. Quality principles

- Test behavior at public seams, not private implementation details.
- Build vertical slices with test-first development where behavior is understood.
- Test both success and failure/cleanup behavior.
- Keep security and resource tests isolated from production and from developer hosts.
- Do not claim production capacity or security from unit tests alone.

## 2. Unit tests

### Frontend

- Language capability selection and unsupported-state display.
- Draft save/restore and language switching.
- Execution status reducer/state machine.
- Event chunk handling and output truncation.
- Keyboard shortcut behavior and preference persistence.

### Go

- Input validation and size checks.
- State-machine transitions and terminal-state immutability.
- Idempotency and lease/fencing decisions.
- Quota/admission decisions.
- Language manifest lookup and capability response.
- Error classification/diagnostic normalization.
- Retention and deletion scheduling.

### Test quality

Use known-good fixtures independently from implementation logic. Do not assert private helper call counts as a proxy for user-visible behavior.

## 3. Integration and contract tests

- PostgreSQL migrations, transactions, constraints, bounded cleanup and restricted-role DML/no-DDL permissions (implemented for Milestone 2).
- Milestone 2 session ownership, exact Origin, CSRF derivation/header/cookie checks, strict body/input validation, HMAC idempotency replay/conflict, active-status concurrency, cancellation/completion races, startup recovery and shutdown reconciliation (implemented).
- Milestone 2 HTTP end-to-end flow against real PostgreSQL with cookie jar, metadata-only mock responses and no source/stdin/log leakage (implemented).
- Future: execution creation plus transactional outbox dispatch; Asynq duplicate delivery/retry/worker crash recovery; Redis event reconnect/expiry; SSE contract tests; sandbox protocol validation. These are not part of Milestone 2.
- API/OpenAPI contract compatibility and generated client types, if generation is selected for later milestones.

## 4. Language integration matrix

Run on the actual Linux sandbox candidate, not on the macOS API host. For **each** C, C++, Python, Java, Rust, and JavaScript image, test:

1. Known-good output.
2. Pre-run stdin behavior.
3. Syntax/compile error, where applicable.
4. Nonzero exit.
5. Compile and runtime deadlines.
6. Output cap and truncation/termination behavior.
7. Memory/process/file caps.
8. Cancellation.
9. Clean temporary state after success and failure.
10. Toolchain release identification in result metadata.

Run the same behavioral contract against Firecracker and gVisor during sandbox evaluation where compatible. Record failures and differences.

## 5. Frontend and end-to-end tests

Once an application exists:

- Exercise language selection, local draft preservation, stdin, run/stop, output, diagnostics, copy/clear, settings, and reload behavior.
- Use a deterministic mock execution service for UI tests.
- Use an actual Linux sandbox only in controlled integration/staging tests.
- Check desktop, tablet, mobile, keyboard-only, reduced-motion, zoom, and light/dark states.
- Test accessibility names, focus order, live status announcements, and contrast.
- Test disconnect/reconnect without accidental duplicate execution.

Playwright is the planned browser test tool. The current configured Playwright MCP could not launch because Chrome is missing; resolve this only after implementation is authorized. Do not install dependencies during Phase 0.

## 6. Security testing

In an authorized isolated environment, verify:

- Submitted source never runs in the API process or directly on the host.
- Guest cannot reach internet, DNS, metadata, internal APIs, DB, Redis, or another execution.
- Host files/secrets are not visible; scratch cannot escape its limit.
- CPU, memory, process, file, descriptor, wall-clock, and output caps work under hostile workloads.
- Compile toolchain is under the same isolation boundary as the program.
- Cancellation/timeouts kill the sandbox and cleanup runs after worker crashes.
- Output is rendered as text and cannot inject active markup.
- IDs, session ownership, idempotency, CSRF, quotas, and rate-limit bypass cases are tested.
- Source/stdin/output do not appear in logs, traces, or high-cardinality metrics.
- Toolchain image digests, patching, and rollback are traceable.

Use safe, bounded test fixtures. Never run destructive or uncontrolled stress cases against shared infrastructure.

## 7. Load and resilience testing

After launch demand and SLOs are approved:

- Test realistic mixtures of all six languages, cold sandbox starts, queue bursts, and sustained concurrency.
- Measure queue wait, time to first event, completion outcomes, worker utilization, DB/Redis saturation, and cleanup lag.
- Exercise API/worker restarts, Redis interruption, DB transient failure, queue duplication, worker termination, and sandbox startup failure.
- Verify backpressure rejects work explicitly and recovers without losing accepted jobs.
- Run at an agreed safety margin over forecast peak; no capacity number is asserted before these tests.

## 8. Release gates

- All language smoke cases pass for the active toolchain digests.
- No known critical/high security findings remain for a public execution release.
- Retention and deletion tests pass.
- Accessibility and responsive review passes on approved mockups and implementation.
- Load results and alert thresholds are reviewed against owner-approved launch objectives.
- Rollback and incident response are rehearsed.
