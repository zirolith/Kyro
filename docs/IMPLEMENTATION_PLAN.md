# Kyro Implementation Plan

**Status:** Phase 0 complete; Phase 1A in progress (Milestone 1 foundation and Milestone 2 anonymous-session/mock-job control plane implemented and tested; Phase 1A not complete); Phase 1A/1B plan revised for zero-infrastructure-cost, local-first development
**Authorization:** Phase 1A Milestone 1 and Milestone 2 implemented with corrective/review work; Phase 1A is not complete, and later milestones/Phase 1B require separate explicit owner approval
**This document plans work; it does not authorize implementation**

## 1. Phase 0 scope

Phase 0 creates and reviews product/design/architecture/security/API/data/testing plans. The output is the 11 requested documents. It does not create frontend/backend source, install dependencies, initialize databases/queues, or modify OpenCode configuration.

## 2. Phase 0 work packages

### P0.1 Product and policy

- Confirm MVP boundaries, anonymous access model, no-network/no-dependency policy, and deferred features.
- Propose success measures without inventing target capacity.
- Resolve code/output/session retention and public abuse policy.

**Acceptance:** confirmed decisions and open decisions are clearly labeled in product, API, database, and security docs.

### P0.2 Design system and mockups

- Define typography, palette, spacing, grid, component states, motion, icon licensing, and responsive behavior.
- Create annotated desktop and mobile workspace wireframes in [UX Flows](UX_FLOWS.md).
- Review Solar Linear icons and attribution requirement.

**Acceptance:** owner reviews the system and wireframes before any frontend implementation. The wireframes are the visual baseline; they are not production UI.

### P0.3 Architecture and contracts

- Define Go modular control plane, PostgreSQL state/outbox, Redis queue/events, asynchronous lifecycle, REST/SSE API, and anonymous-session model.
- Define database entities, idempotency, leases/fencing, error taxonomy, and retention proposal.

**Acceptance:** API, database, and architecture documents use the same fields, statuses, and lifecycle.

### P0.4 Compiler and sandbox planning

- Specify six toolchain flows and fixed single-file MVP boundaries.
- Define Firecracker/gVisor evaluation matrix and Linux worker requirements.
- Define candidate resource ceilings and a test-calibration plan without publishing capacity guarantees.

**Acceptance:** sandbox remains explicitly undecided until evidence is collected; no plain-Docker-only fallback.

### P0.5 Cross-document review

- Check all eleven documents for scope, naming, state, endpoint, retention, and security consistency.
- Record remaining decisions for owner review.

**Acceptance:** no internal contradictions remain; unresolved items are listed in the final review.

## 3. Phase 1 — Local mock-backed foundation and deferred secure execution proof

Phase 1 is split into Phase 1A (local, mock-backed, zero infrastructure cost) and Phase 1B (Linux-gated, deferred). Phase 1A does not prove sandbox security and does not authorize real code execution.

### Phase 1A — Local mock-backed foundation (in progress, not complete)

Milestone 1 status: Go backend foundation implemented (`cmd/kyro-api`, `cmd/kyro-migrate`, config, structured/privacy-safe logging, health/readiness, PostgreSQL pooling, embedded migrations, unit/integration tests) and audit corrective fixes verified.

Milestone 2 status: metadata-only mock job control plane implemented — anonymous session lifecycle with hash-only storage and deterministic CSRF derivation, exact Origin/CSRF/session ownership checks, strict bounded JSON validation, session-bound HMAC idempotency, PostgreSQL `execution_jobs` migration/constraints/indexes, bounded in-process mock lifecycle (global 4/per-session 2, no queue), fail-closed startup recovery, bounded cleanup and graceful shutdown. Explicitly excluded from Milestone 2: real code execution/compilers/subprocesses/Docker/sandbox, Redis/external queues/outbox, SSE/WebSockets, frontend, accounts/cloud profiles. Later Phase 1A scope remains pending separate approval.

**Objective:** implement and verify the asynchronous execution contract and control-plane behavior entirely on macOS against a deterministic mock execution service using synthetic fixtures only.

**Candidate scope:** modular Go control plane (`httpapi`, session, quota, language catalog, execution state machine, storage, outbox, queue, events, observability), local PostgreSQL/Redis, idempotency, lease/fencing logic, cancellation/timeout/overload handling, SSE event delivery, mock sandbox adapter/service, redaction tests, and provisional toolchain manifest schema. **Milestone 2 implemented only the session/mock-job slice using PostgreSQL; remaining candidates require separate approval.**

**Dependencies:** Phase 0 sign-off; local macOS tooling and local PostgreSQL/Redis; no Linux host required; API contract to be finalized during backend implementation; provisional toolchains and limits accepted as configuration. Milestone 2 approved local/test-only mock mode and rejects production configuration.

**Acceptance:** lifecycle and failure-state tests pass against the mock; duplicate delivery and stale-worker logic are exercised safely; source/stdin/output do not appear in logs, metrics, traces, or queue payloads; the mock backend is dev/test-only and fails closed if selected in a real execution environment; no sandbox security or performance claims are made.

**Testing:** Go unit/integration/contract tests and mock end-to-end tests; no Linux integration claims in Phase 1A.

**Gate:** requires explicit owner approval after Phase 1A review; does not authorize Phase 1B.

### Phase 1B — Secure execution proof (Linux-gated, deferred, not authorized)

**Objective:** evaluate Firecracker vs gVisor on dedicated Linux infrastructure and integrate the real isolated worker/host-agent execution path.

**Candidate scope:** sandbox evaluation on a Linux host, cleanup/resource/network isolation tests, one compiled and one interpreted language, worker observability, comparative benchmark, and runtime selection.

**Dependencies:** Phase 1A completion; explicit owner authorization and Linux host access/budget; verified toolchain versions and artifact checksums; approved retention/encryption and resource-limit policies; no plain Docker or host execution.

**Acceptance:** security architecture gates in [Security Architecture](SECURITY_ARCHITECTURE.md) and operational lifecycle gates in [System Architecture](SYSTEM_ARCHITECTURE.md) pass; runtime selection is backed by compatibility, security, and performance evidence.

**Testing:** Linux-only sandbox, network-denial, hostile bounded resource, lifecycle/failure, cleanup, duplicate-delivery, and compile/runtime tests.

**Gate:** no real user-code execution or production launch until this phase passes and the owner approves the runtime selection. Not scheduled while the project remains local-only and zero-infrastructure-cost.

## 4. Phase 2 — planned, not authorized

**Objective:** implement the approved workspace and all six language adapters.

**Dependencies:** Phase 1A execution contract and mock-compatible API; Phase 1B selected runtime for real execution integration; approved frontend design, light-theme/accessibility review, font/icon licensing, and workspace mockups; toolchain manifest; finalized API.

**Acceptance:** MVP requirements in [Product Requirements](PRODUCT_REQUIREMENTS.md) pass across all languages, desktop/mobile, and anonymous quota behavior. Local mock-backed work must not present mock results as sandbox security evidence.

**Testing:** component/unit, API/contract, end-to-end, accessibility, and mock-backed browser suites; Linux integration suites only after Phase 1B.

**Gate:** requires explicit owner approval after Phase 1A and the frontend design/licensing review; real execution integration requires the Phase 1B gate.

## 5. Phase 3 — planned, not authorized

**Objective:** prepare the public service for an agreed launch profile.

**Dependencies:** Phase 1B runtime selection and completed execution proof; operating owner, deployment target, agreed capacity/SLO/budget, and security review; explicit infrastructure authorization (none is provisioned under the zero-cost local approach).

**Acceptance:** security findings, fault behavior, retention, and representative load meet owner-approved criteria.

**Testing:** production-like load/failure, sandbox audit, privacy/retention verification, dependency/image review, incident/rollback rehearsal.

## 6. Phase 4+ — deferred

Potential accounts, cloud save/load, sharing, history, multiple tabs, live stdin, language servers, or dependencies require separate product and security approval. No such work is part of this plan's current authorization.

## 7. Implementation standards

- Preserve existing repository work and installed skills.
- Use strict TypeScript and idiomatic Go.
- Keep control-plane responsibilities separate from sandbox privilege.
- Keep local development zero-infrastructure-cost on macOS; do not provision or purchase services without explicit approval.
- Local macOS development uses the mock execution service exclusively; never add a host subprocess runner or plain-Docker execution path.
- Keep local PostgreSQL/Redis limited to control-plane development; they are never used as code-isolation boundaries.
- Keep the mock adapter isolated behind the same sandbox-client interface future isolated workers will use; production/real-execution configuration must reject mock mode explicitly.
- Pin dependencies and toolchain artifacts; treat toolchain pins and resource limits as provisional until verified and benchmarked; avoid unnecessary abstractions.
- Use TDD vertical slices at agreed public seams.
- Do not log code, stdin, output, cookies, or secrets.
- Use synthetic fixtures only during local development; do not use real user-submitted code.
- Do not claim security or performance without test evidence.
- Do not introduce user-facing dependency/network execution without a separate threat model.

## 8. Current open decisions

1. Firecracker vs gVisor production selection — deferred to Phase 1B.
2. Exact toolchain releases and formatter coverage — provisional; verify versions and artifact checksums at implementation start.
3. Per-language resource/deadline values — provisional config now; final values after Phase 1B benchmarks.
4. Anonymous rate/quota values for public launch — before launch (Milestone 2 uses fixed local mock capacity limits, not launch quotas).
5. Source, output, session, metadata, backup retention, and encryption/key-management details — Milestone 2 approved 30-day session/job metadata retention and no source/stdin/output persistence; future real-execution output retention/encryption and backup policy still require approval before any real user data or launch.
6. Deployment provider, regions, Linux worker architecture, operating owner, and budget — deferred; required before Phase 1B or launch.
7. Launch concurrency, SLOs, and budget — deferred.
8. Final design review, light-theme/accessibility review, font/icon licensing, and Solar icon approval — deferred to frontend design phase.
9. Final API contract approval — deferred to backend implementation phase.
10. Phase 1B authorization and Linux host access — pending future owner decision.

No Phase 1A implementation or later work begins until the owner explicitly approves it. Phase 1B additionally requires Linux infrastructure authorization and resolution of the relevant decisions above.
