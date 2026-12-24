# Kyro Implementation Plan

**Status:** Phase 0 planning document
**Authorization:** Phase 0 only; do not start Phase 1 without a separate approval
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

## 3. Phase 1 — planned, not authorized

**Objective:** prove secure asynchronous execution on a dedicated Linux worker.

**Candidate scope:** sandbox benchmark and selection, execution lifecycle, queue/outbox, one interpreted and one compiled language, cleanup/limits, worker observability.

**Dependencies:** Phase 0 sign-off, sandbox host access, exact language releases, resource/retention policy.

**Acceptance:** security architecture gates in [Security Architecture](SECURITY_ARCHITECTURE.md) and operational lifecycle gates in [System Architecture](SYSTEM_ARCHITECTURE.md) pass.

**Testing:** Linux-only sandbox, network-denial, hostile bounded resource, failure cleanup, duplicate-delivery, and compile/runtime tests.

**Gate:** requires explicit owner approval after Phase 0 review.

## 4. Phase 2 — planned, not authorized

**Objective:** implement the approved workspace and all six language adapters.

**Dependencies:** Phase 1 execution contract and selected runtime; approved visual mockups; toolchain manifest; finalized API.

**Acceptance:** MVP requirements in [Product Requirements](PRODUCT_REQUIREMENTS.md) pass across all languages, desktop/mobile, and anonymous quota behavior.

**Testing:** component/unit, API/contract, end-to-end, accessibility, and Linux integration suites.

**Gate:** requires explicit owner approval after Phase 1.

## 5. Phase 3 — planned, not authorized

**Objective:** prepare the public service for an agreed launch profile.

**Dependencies:** operating owner, deployment target, agreed capacity/SLO/budget, security review.

**Acceptance:** security findings, fault behavior, retention, and representative load meet owner-approved criteria.

**Testing:** production-like load/failure, sandbox audit, privacy/retention verification, dependency/image review, incident/rollback rehearsal.

## 6. Phase 4+ — deferred

Potential accounts, cloud save/load, sharing, history, multiple tabs, live stdin, language servers, or dependencies require separate product and security approval. No such work is part of this plan's current authorization.

## 7. Implementation standards

- Preserve existing repository work and installed skills.
- Use strict TypeScript and idiomatic Go.
- Keep control-plane responsibilities separate from sandbox privilege.
- Pin dependencies and toolchain artifacts; avoid unnecessary abstractions.
- Use TDD vertical slices at agreed public seams.
- Do not log code, stdin, output, cookies, or secrets.
- Do not claim security or performance without test evidence.
- Do not introduce user-facing dependency/network execution without a separate threat model.

## 8. Current open decisions

1. Firecracker vs gVisor production selection.
2. Exact toolchain releases and formatter coverage.
3. Per-language resource/deadline values after benchmark.
4. Anonymous rate/quota values after abuse and capacity analysis.
5. Source, output, session, metadata, and backup retention/encryption details.
6. Deployment provider, regions, Linux worker architecture, and operating owner.
7. Launch concurrency, SLOs, and budget.
8. Final design review approval and Solar icon visual approval.

No Phase 1 or application work begins until the owner resolves or explicitly accepts the relevant decisions.
