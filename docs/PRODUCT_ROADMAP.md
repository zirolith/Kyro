# Kyro Product Roadmap

**Status:** Revised for zero-infrastructure-cost, local-first development; Milestone 1 Go backend foundation and Milestone 2 session/mock-job control plane implemented and tested
**Current authorization:** Phase 0 planning is complete. Phase 1A is in progress for Milestones 1–2 only; both are verified, but Phase 1A is not complete, and later milestones/Phase 1B and later phases are deferred and not authorized.

## Roadmap principles

- Secure execution and a useful run loop come before account or sharing features.
- Keep local development at zero infrastructure cost: macOS only, no server rental or purchase, and no paid services.
- Never execute untrusted code on the host or in plain Docker. Local development uses only a deterministic mock execution service with synthetic fixtures.
- Firecracker and gVisor remain future evaluation candidates. No mock, container, or local subprocess path may be represented as secure execution.
- Real execution is a hard gate: no public or real user-code execution before a dedicated Linux sandbox evaluation passes.
- Add infrastructure when measured need and explicit owner authorization justify it; begin with a modular Go control plane and separate isolated workers.
- Treat limits and service capacity as measurable operating decisions, not marketing claims.
- Keep code persistence opt-in and separate from ephemeral execution.
- Toolchain versions, resource limits, API contracts, retention/encryption policies, and design decisions remain provisional until their named approval gates.

## Phase 0 — Product, design, and security planning

**Status:** Complete; revised for zero-infrastructure-cost, local-first development.

**Objective:** agree on product scope, design system, workspace mockups, API/data contracts, and sandbox validation gates.

**Deliverables:** the 11 Markdown documents in `docs/`, including threat model, language flows, and embedded desktop/mobile workspace wireframes.

**Dependencies:** none beyond owner review of unresolved policies and decisions.

**Acceptance criteria:**

- Confirmed and unresolved decisions are visibly distinguished.
- All six languages have a specified execution flow.
- Design system and wireframes are reviewed before frontend implementation.
- Firecracker and gVisor evaluation criteria are defined; neither is declared selected.
- No application source code, dependencies, service configuration, or infrastructure are created in Phase 0.

**Testing/review:** cross-document consistency review; technical, product, security, accessibility, and licensing review.

## Phase 1A — Local mock-backed foundation

**Status:** In progress. Milestones 1 (Go backend foundation) and 2 (anonymous sessions, strict API validation/CSRF/Origin, PostgreSQL metadata-only mock jobs, bounded lifecycle/cleanup) are implemented and tested; Phase 1A is not complete and real execution, queues/outbox, SSE event delivery, quotas and remaining Phase 1A work remain pending; zero infrastructure cost.

**Objective:** build and verify the execution contract, control plane, persistence, queue/outbox, event/SSE flow, cancellation, idempotency, quota logic, observability redaction, and mock execution service on macOS using synthetic fixtures only.

**Planned deliverables:** Go control-plane modules with a mock sandbox adapter; local PostgreSQL/Redis integration; deterministic mock execution service; state machine and lifecycle tests; SSE/event replay tests; session/CSRF/idempotency implementation with contract review during backend work; toolchain manifest schema with provisional pins; redaction and no-payload-logging tests.

**Constraints:** no compiler/runtime execution, no host subprocess fallback, no plain Docker for code, no real user code, and no Linux security or performance claims.

**Dependencies:** Phase 0 sign-off; local macOS tooling with local PostgreSQL/Redis; no Linux host required; API contract to be finalized during backend implementation; provisional toolchains and limits accepted as configuration.

**Acceptance criteria:**

- Mock execution lifecycle, duplicate delivery, idempotency, cancellation/timeout, quota/overload, and reconnect behaviors pass.
- Source, stdin, and output never appear in logs, metrics, traces, or queue payloads.
- Mock mode is explicitly dev/test-only and cannot become a production execution path.
- No real sandbox security or performance claims are made from Phase 1A.

**Testing:** Go unit/contract tests, local PostgreSQL/Redis integration tests, and mock end-to-end tests; no Linux integration claims in Phase 1A.

**Gate:** requires explicit owner approval after Phase 1A review; does not authorize Phase 1B.

## Phase 1B — Secure execution proof (Linux-gated; deferred)

**Status:** Deferred; not authorized.

**Objective:** evaluate Firecracker vs gVisor on dedicated Linux infrastructure, implement the real isolated worker/host-agent path, validate the security matrix and benchmarks, and select the runtime.

**Planned deliverables:** a Linux-only sandbox evaluation; decision record for Firecracker versus gVisor; isolated worker/host-agent integration; one interpreted and one compiled language; resource accounting and cleanup; comparative benchmark evidence.

**Dependencies:** Phase 1A completion; explicit owner authorization and Linux host access/budget; verified toolchain versions and artifact checksums; approved retention/encryption and resource-limit policies; no plain-Docker or host-execution fallback.

**Acceptance criteria:**

- API never executes submitted source.
- Sandbox cannot reach the public internet, metadata endpoints, or internal control-plane services.
- Duplicate queue deliveries do not create overlapping executions for one execution ID.
- Cancellation, timeout, worker crash, and output-limit paths terminate and clean up the execution boundary.
- Sandbox selection is backed by compatibility, security, and performance evidence; no plain-Docker-only design is accepted.

**Testing:** Linux-only sandbox, network-denial, hostile bounded resource, lifecycle/failure, cleanup, duplicate-delivery, and compile/runtime tests, with documented runtime compatibility results.

**Gate:** no real user-code execution or production launch until this phase passes and the owner approves the runtime selection.

## Phase 2 — Public anonymous MVP workspace

**Status:** Planned, not authorized.

**Objective:** deliver the six-language edit/run/inspect experience with local drafts and strict anonymous abuse controls.

**Planned deliverables:** approved React/TypeScript/Vite/Monaco workspace; Go API; PostgreSQL and Redis integration; all six language adapters; SSE updates; stdin, Run/Stop, diagnostics, output controls, settings, responsive layouts. Local frontend and end-to-end work against the mock execution service may proceed after the frontend design/licensing gate; real execution integration remains blocked by Phase 1B.

**Dependencies:** Phase 1A execution contract and mock-compatible API; Phase 1B selected runtime for real execution integration; approved frontend design, light-theme/accessibility review, font/icon licensing, and workspace mockups; toolchain manifest; finalized API.

**Acceptance criteria:**

- All six language paths pass the matrix in [Compiler Engine](COMPILER_ENGINE.md).
- Frontend uses language-neutral API types and displays only measured metrics.
- Anonymous rate limits, quotas, queue backpressure, and retention are enforced.
- Local macOS development and mock-backed UI testing use only the deterministic mock execution service; no real submitted code is executed on the developer host.
- Mock results are never presented as sandbox security evidence.

**Testing:** unit, API/contract, integration, responsive/accessibility, and browser-based end-to-end testing against a mock runner; Linux integration suites only after Phase 1B.

## Phase 3 — Launch readiness

**Status:** Deferred; not authorized.

**Objective:** validate the public service against an agreed threat model, launch profile, and operating budget.

**Planned deliverables:** production runbooks, alerts, rate/abuse controls, deployment and rollback process, retention automation, sandbox review, support and incident procedures.

**Dependencies:** Phase 1B runtime selection and completed execution proof; launch concurrency/region/budget decisions; operating owner; explicit infrastructure authorization (none is provisioned under the zero-cost local approach).

**Acceptance criteria:**

- Representative load and burst tests pass at an owner-approved safety margin.
- No unresolved critical/high security findings remain.
- Worker crash, Redis/DB outage, queue saturation, and sandbox cleanup paths are understood and observable.
- Capacity and performance statements are supported by measurements and scoped to the tested configuration.

**Testing:** load, fault injection, security review, privacy/retention verification, dependency/image review, and production-like end-to-end smoke tests.

## Phase 4 — Persistence and sharing

**Objective:** add durable user value only after account, visibility, and deletion policies are defined.

**Potential deliverables:** accounts, cloud save/load, explicit execution history, shareable snippets with public/unlisted/private controls, multiple editor tabs.

**Dependencies:** product approval, identity provider/approach, data-retention policy, abuse controls for public content.

**Acceptance criteria:** ownership checks, revocation/deletion, expiry, visibility behavior, and retention are covered by user-visible copy and tests.

**Testing:** authorization/IDOR, sharing, deletion/expiry, migration, backup/restore, and privacy review.

## Phase 5 — Measured capability expansion

**Potential work:** additional toolchain versions, interactive stdin, language-server features, more project files, or collaboration.

**Gate:** require evidence of demand, sandbox compatibility, cost, and security impact before committing to any item. Network or package access requires a separate threat-model and design review.

## Feature disposition

| Feature | MVP | Later |
|---|---:|---:|
| Six supported languages, templates, syntax highlighting | Yes | More versions later |
| Run/Stop, pre-run stdin, output/errors/status | Yes | Live stdin later |
| Real execution of untrusted code | No during local mock development | Requires Phase 1B gate and Phase 3 launch readiness |
| Code formatting | Only validated formatters | Expand coverage |
| Theme and editor settings | Yes, local | Sync later if approved |
| Local draft persistence | Yes | Cloud save/load later |
| Shareable URLs | No | Phase 4 |
| Accounts/authentication | No | Phase 4 |
| Multiple tabs | No | Phase 4 |
| Execution history | No | Phase 4, explicit retention |
| External packages/network | No | Separate future security decision |
