# Kyro Product Roadmap

**Status:** Phase 0 planning draft
**Current authorization:** Phase 0 only. Phase 1 and later are planned, not started.

## Roadmap principles

- Secure execution and a useful run loop come before account or sharing features.
- Add infrastructure when measured need justifies it; begin with a modular Go control plane and separate isolated workers.
- Treat limits and service capacity as measurable operating decisions, not marketing claims.
- Keep code persistence opt-in and separate from ephemeral execution.

## Phase 0 — Product, design, and security planning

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

## Phase 1 — Secure execution proof

**Objective:** prove the asynchronous execution boundary and operational lifecycle before scaling language or UI scope.

**Planned deliverables:** a Linux-only sandbox evaluation; decision record for Firecracker versus gVisor; control-plane/queue/worker vertical slice; one interpreted and one compiled language; resource accounting and cleanup.

**Dependencies:** Phase 0 approval, Linux worker availability, approved retention and initial limits.

**Acceptance criteria:**

- API never executes submitted source.
- Sandbox cannot reach the public internet, metadata endpoints, or internal control-plane services.
- Duplicate queue deliveries do not create overlapping executions for one execution ID.
- Cancellation, timeout, worker crash, and output-limit paths terminate and clean up the execution boundary.
- Sandbox selection is backed by compatibility, security, and performance evidence; no plain-Docker-only design is accepted.

**Testing:** Linux integration tests, resource-limit tests, network-denial tests, lifecycle/failure tests, and documented runtime compatibility results.

## Phase 2 — Public anonymous MVP workspace

**Objective:** deliver the six-language edit/run/inspect experience with local drafts and strict anonymous abuse controls.

**Planned deliverables:** approved React/TypeScript/Vite/Monaco workspace; Go API; PostgreSQL and Redis integration; all six language adapters; SSE updates; stdin, Run/Stop, diagnostics, output controls, settings, responsive layouts.

**Dependencies:** Phase 1 execution contract and selected sandbox; approved design system and workspace mockups.

**Acceptance criteria:**

- All six language paths pass the matrix in [Compiler Engine](COMPILER_ENGINE.md).
- Frontend uses language-neutral API types and displays only measured metrics.
- Anonymous rate limits, quotas, queue backpressure, and retention are enforced.
- Local macOS development uses a mock execution service; real submitted code is not executed on the developer host.

**Testing:** unit, API/contract, integration, responsive/accessibility, and browser-based end-to-end testing against a mock runner and Linux sandbox.

## Phase 3 — Launch readiness

**Objective:** validate the public service against an agreed threat model, launch profile, and operating budget.

**Planned deliverables:** production runbooks, alerts, rate/abuse controls, deployment and rollback process, retention automation, sandbox review, support and incident procedures.

**Dependencies:** launch concurrency/region/budget decisions and a selected production sandbox.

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
| Code formatting | Only validated formatters | Expand coverage |
| Theme and editor settings | Yes, local | Sync later if approved |
| Local draft persistence | Yes | Cloud save/load later |
| Shareable URLs | No | Phase 4 |
| Accounts/authentication | No | Phase 4 |
| Multiple tabs | No | Phase 4 |
| Execution history | No | Phase 4, explicit retention |
| External packages/network | No | Separate future security decision |
