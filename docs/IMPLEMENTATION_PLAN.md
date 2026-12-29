# Kyro Implementation Plan

**Status:** Phase 0 complete; Phase 1A in progress (Milestone 1 foundation and Milestone 2 anonymous-session/mock-job control plane implemented and tested; M3.0 Design and Licensing Baseline approved at commit `a539971`, not visually implemented; M3.1 Headless Frontend Foundation authorized at commit `f0419df` and completed at commit `66d1312` under `web/`; Phase 1A not complete); `docs/DESIGN_SYSTEM.md` is the authoritative visual/licensing baseline over historical Phase 0 mockups; M3.2 and later Milestone 3 work not authorized; Phase 1A/1B plan revised for zero-infrastructure-cost, local-first development
**Authorization:** Phase 1A Milestone 1 and Milestone 2 implemented with corrective/review work; M3.0 Design and Licensing Baseline approved as the design/licensing baseline for subsequent frontend work; M3.1 Headless Frontend Foundation authorized by the owner at commit `f0419df` and completed at commit `66d1312` within its approved dependency footprint; product UI, visual implementation, Monaco, real execution, backend/migration changes, additional dependencies, and M3.2 and later Milestone 3 work are not authorized; Phase 1A is not complete, and later milestones/Phase 1B require separate explicit owner approval
**This document plans work; only approvals recorded here authorize implementation**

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

**Acceptance:** At Phase 0, the owner reviews the design system and historical wireframes before frontend implementation. The approved `docs/DESIGN_SYSTEM.md` baseline is authoritative; the Phase 0 wireframes and UX flows are historical references, not production UI or visual authority.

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

**Dependencies:** Phase 1A execution contract and mock-compatible API; Phase 1B selected runtime for real execution integration; approved frontend design baseline (`docs/DESIGN_SYSTEM.md`), light-theme/accessibility review, and font/icon licensing; toolchain manifest; finalized API.

**Acceptance:** MVP requirements in [Product Requirements](PRODUCT_REQUIREMENTS.md) pass across all languages, desktop/mobile, and anonymous quota behavior. Local mock-backed work must not present mock results as sandbox security evidence.

**Testing:** component/unit, API/contract, end-to-end, accessibility, and mock-backed browser suites; Linux integration suites only after Phase 1B.

**Gate:** requires explicit owner approval after Phase 1A and the frontend design/licensing review; real execution integration requires the Phase 1B gate.

### Milestone 3 — Frontend foundation (M3.1 authorized; M3.2+ not authorized)

**Status:** Architecture, scope boundaries, security constraints, and phased delivery approved in principle. M3.0 — Design and Licensing Baseline is approved by the owner at commit `a539971`; [Design System](DESIGN_SYSTEM.md) is authoritative for visual design, tokens, typography, icons, copy, accessibility, responsive behavior, and licensing, while [UX Flows](UX_FLOWS.md) and `docs/mockups/*.svg` are historical Phase 0 references wherever they conflict. M3.0 approval covers the design/licensing baseline only and does not authorize implementation, backend changes, or real execution; its outstanding validation gates remain incomplete. M3.1 — Headless Frontend Foundation was authorized by the owner at commit `f0419df` and completed at commit `66d1312` as the non-visual `web/` workspace; it does not authorize product UI, visual implementation, Monaco, real execution, backend/migration changes, or M3.2 and later Milestone 3 work. M3.2+ frontend implementation remains unauthorized pending separate explicit owner approval.

**Objective:** establish a tested, accessible frontend foundation and an honest mock-metadata control-plane slice using only the implemented Milestone 2 API. Milestone 3 does not complete Phase 2, deliver real execution, add SSE/results, or relax any Phase 1B or launch gate.

#### Required scope

- An accessible, responsive workspace shell implementing the approved visual system.
- Lazily loaded Monaco supporting the six verified language IDs, per-language models, original starter templates, local source drafts, settings, and documented shortcuts.
- A strict, contract-validated same-origin API and anonymous-session client.
- A narrow mock-metadata Run/Stop slice against the existing Go API, clearly labeled as mock execution, with no fabricated output, diagnostics, exit codes, or metrics.

**Explicitly out of scope:** backend or migration changes; `/v1/languages`; SSE; real execution; output, diagnostics, or measured metrics; formatting; accounts, history, sharing, live stdin, analytics, and production deployment. Multiple tabs are supported only for session-bootstrap coordination and draft-clear safety; cross-tab live editing and draft synchronization remain excluded.

**Optional enhancements (not gates):** local stdin persistence, resuming an active execution after reload, cross-tab live draft synchronization, per-language draft clearing, session-revocation UI, multiple simultaneous runs, and formatting. Any of these requires separate approval.

#### Verified Milestone 2 API boundary

The frontend contract is limited to behavior verified in `internal/httpapi`, `internal/execution`, and `internal/session`:

- `POST /v1/session` requires an exact configured `Origin` and an empty body; returns only `csrf_token` and `expires_at`; sets HttpOnly session and CSRF cookies; reuses valid sessions and repairs invalid cookie pairs. It requires no CSRF header.
- `POST /v1/executions` requires exact `Origin`, session cookie, a single matching `X-Kyro-CSRF`, one `Idempotency-Key` of 1–128 printable ASCII characters, and `Content-Type: application/json` with optional UTF-8 charset. Its strict JSON body accepts only `language`, non-empty `source`, and optional string `stdin`. UTF-8 limits are 256 KiB source, 64 KiB stdin, and 2 MiB encoded body. It returns `202` for a new mock job and `200` with `Idempotency-Replayed: true` for an exact replay.
- `GET /v1/executions/{id}` requires the session cookie and returns metadata; foreign, nonexistent, or inaccessible jobs return the same `404 not_found`.
- `DELETE /v1/executions/{id}` requires `Origin`, session, matching CSRF cookie/header, and an empty body; returns `202` when the result is `cancel_requested`, otherwise `200` with current metadata. No idempotency header is required.
- Job metadata contains `id`, `status`, `phase`, `language`, `mock_profile`, `execution_mode`, `created_at`, `updated_at`, `expires_at`, and `status_url`, plus optional `started_at`, `finished_at`, and `cancel_requested_at`. `execution_mode` is always `mock`; statuses are `queued`, `mock_processing`, `cancel_requested`, `completed`, `cancelled`, and `infrastructure_failed`; phases are `queue`, `mock_processing`, and `cleanup`. No source, stdin, output, diagnostics, or result fields exist.
- Error responses use `{"error":{"code","message","request_id","fields"?}}`, with verified codes `invalid_request`, `unauthorized`, `origin_not_allowed`, `csrf_invalid`, `not_found`, `idempotency_conflict`, `payload_too_large`, `unsupported_media_type`, `session_concurrency_limit`, `internal_error`, `mock_capacity_exhausted`, and `service_unavailable`.
- JSON responses use `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, and JSON content type; every request receives `X-Request-ID`. No `Retry-After` header is implemented. `/v1/languages`, SSE, output, and diagnostics are absent and must not be called or simulated.
- `DELETE /v1/session` exists but has no Milestone 3 UI. Requests remain same-origin; no CORS or proxy behavior may weaken the exact Origin/session/CSRF contract.

#### Milestone 3 work phases

Every phase is independently reviewable and ends at its exit gate. M3.1 is headless; no visual implementation may begin before M3.0 approval.

**M3.0 — Design and licensing baseline (approved)**
- **Entry:** Current design, UX, and architecture documents.
- **Owner-approved design decisions and deliverables (approved at `a539971`):** M3.0 — Design and Licensing Baseline approved based on `docs/DESIGN_SYSTEM.md` and `docs/IMPLEMENTATION_PLAN.md`. The approved baseline includes final dark/light monochrome tokens and functional/focus colors; contrast method and thresholds from actual token values; typography/font hosting decision with licensing requirements; exact Solar Linear SVG asset inventory and attribution requirements; mandatory monochrome syntax-readability protocol with representative six-language samples; responsive/real-browser validation requirements; layout deviations; mock/status language; local-draft disclosures and clear-drafts UX; no component library; and design-baseline sign-off (the historical Phase 0 SVG mockups are superseded by `DESIGN_SYSTEM.md`). `docs/UX_FLOWS.md` and `docs/mockups/*.svg` remain historical Phase 0 references and are superseded by `DESIGN_SYSTEM.md` wherever they conflict.
- **Defined mandatory validation requirements (approved as requirements; not evidence of completion):** exact font release files/checksums/OFL notices must be verified before vendoring; exact 24 Solar SVG files/checksums/final attribution must be verified and vendored; automated token-contrast regression must be implemented and pass both themes; six-language Monaco syntax-readability gate must be completed and reviewed before final Monaco tokens are locked; responsive/real-browser/mobile-editing/IME/on-screen-keyboard/keyboard/screen-reader accessibility validation must be completed. Defined methods, thresholds, protocols, and samples are approved baseline definitions, not proof that a validation gate passed.
- **Validation gates actually completed:** No outstanding M3.0 validation gate has recorded completion evidence in the repository. Font/icon verification and vendoring, automated contrast regression, the Monaco readability gate, and real-browser/accessibility validation remain incomplete and must not be described as passed. Owner approval and the defined requirements above are not validation evidence.
- **Exit gate:** M3.0 baseline approved at `a539971`; this is a hard prerequisite for visual implementation (M3.2–M3.4) and remains subject to the mandatory validation gates above, which remain incomplete. M3.1 subsequently received separate explicit owner authorization at `f0419df` and was completed at `66d1312`; M3.2 and later phases still require separate explicit authorization.

**M3.1 — Headless frontend foundation**
- **Entry:** Milestone 3 authorized and frontend dependency footprint approved; no visual approval required.
- **Deliverables:** `web/` npm project with strict TypeScript and build/test/lint checks; hand-written contract types, runtime response validation, same-origin transport, and error mapping; operation-specific session recovery in failure-isolated `SessionCoordinator`; `DraftStore` interface and IndexedDB implementation; bounded polling controller; cross-tab/storage tests; production bundle audit. No styled product UI, fonts, icons, or visual assets.
- **Acceptance:** unit and contract tests verify exact headers/body/response handling and operation-specific 401/403 behavior; browser tests prove cross-tab bootstrap serialization and storage failure behavior across Chromium, Firefox, and WebKit; no source, stdin, cookies, CSRF values, or idempotency keys leak into logs or unintended storage; production build excludes all test harnesses, test-only dependencies, and development tooling.
- **Exit gate:** review of headless modules, interfaces, tests, and production bundle audit.
- **Owner approval and status:** M3.1 — Headless Frontend Foundation was explicitly authorized by the owner at commit `f0419df` and completed at commit `66d1312` as the non-visual `web/` workspace within the approved dependency footprint. This authorization covers the headless non-visual foundation only; it does not authorize product UI, visual implementation, Monaco, real execution, backend/migration changes, additional dependencies, or M3.2 and later work. M3.1 completion does not complete any outstanding M3.0 validation gate.

#### M3.1 implementation plan (authorized at `f0419df`)

The owner explicitly authorized M3.1 and its approved dependency footprint at commit `f0419df`. This plan remains the scope boundary for the headless `web/` foundation only; it does not authorize product UI, visual design implementation, Monaco, real execution, backend or migration changes, additional dependencies, or M3.2 and later work.

##### Proposed `web/` structure

```text
web/
  package.json / package-lock.json        # exact pinned versions, Node 24
  tsconfig.json / tsconfig.node.json
  vite.config.ts                          # production app build only
  vitest.config.ts
  playwright.config.ts                    # test-only config; never imported by app
  eslint.config.js
  index.html                              # minimal app host; no product UI
  src/
    app/main.tsx                          # inert React mount seam only
    shared/api/                           # contracts, decoders, errors, transport, clients
    features/session/                     # coordinator, Web Locks, IndexedDB lease
    features/workspace/drafts/            # DraftStore interface, records, IndexedDB impl
    features/execution/                   # immutable submission snapshot, bounded poller
  tests/
    unit/                                 # Vitest tests and in-memory fakes
    browser/                              # Playwright specs and test-only harness
    support/                              # test-only API fixture, injected clocks/fakes
  scripts/
    audit-production-bundle.mjs           # Node built-ins only; post-build audit
```

Test harnesses and fixtures live under `web/tests/`, never under `web/src/`. Production `vite.config.ts` defines only `index.html` as the Rollup input and must not import test configs, harness files, or the test API fixture. Playwright uses its own test server/config path.

##### Exact dependencies and versioning

- **Runtime:** `react`, `react-dom` only. React is mounted in M3.1 for one narrow purpose: to prove the approved React/TypeScript/Vite toolchain end to end (JSX transform, `createRoot` mount/unmount, production build) and establish the inert application root where M3.2 will mount the real shell. `src/app/main.tsx` renders no product UI, tokens, CSS framework, assets, or Monaco; the test harness is separate and test-only.
- **Development:** `vite`, `@vitejs/plugin-react`, `typescript`, `@types/react`, `@types/react-dom`, `@types/node`, `vitest`, `@playwright/test`, `eslint`, `@eslint/js`, `typescript-eslint`, `eslint-plugin-react-hooks`, `globals`.
- **Deferred until their milestone:** `monaco-editor` (M3.3); `jsdom`, Testing Library packages, and `@axe-core/playwright` (M3.2/M3.3 UI tests). No schema library, MSW, fake-indexeddb, state/router/UI library, or font/icon package is added.
- Record exact dependency versions in both `package.json` and `package-lock.json`, commit the lockfile, and verify a clean `npm ci`. Before installing, confirm the active `node --version` is Node 24.x matching `.mise.toml` (`node = "24"`), add the matching `engines` constraint, and record the compatibility check. Install browser binaries separately with Playwright during authorized implementation.

##### API, session, and operation-specific recovery architecture

- **Contracts/transport:** hand-written strict types and runtime decoders for the verified Milestone 2 session/execution shapes and error envelope; reject unknown/malformed fields; map errors to typed safe outcomes. Relative same-origin `/v1` requests, `credentials: "same-origin"`, `cache: "no-store"`, no manual cookie/Origin headers, per-request timeouts/abort covering body reads.
- **`SessionCoordinator`:** holds CSRF only in memory; in-tab single-flight; exclusive Web Locks lock `kyro-session-bootstrap-v1`; IndexedDB lease fallback (dedicated DB, random owner, 8s TTL, 2s conditional renewal, conditional release, ≤10s acquisition, ≤6s bootstrap timeout, lease-loss abort); fail closed if neither mechanism works. Never share tokens between tabs or persist them.
- **Operation-specific recovery policy:** recovery is decided per operation, never as a generic retry wrapper.
  - **`403 csrf_invalid` on a state-changing operation** may trigger one controlled recovery bootstrap and one retry only when the existing session remains valid. The refreshed bootstrap result must match the active session identity already held (same derived CSRF token and expiry); if no prior session fingerprint exists or the result differs, treat it as a session change and do not retry. Reuse the exact original request and idempotency snapshot/key. A second failure stops.
  - **`401 unauthorized` never triggers an automatic bootstrap or retry** of a submission or existing-job request under a new session. Return an explicit `session_expired`/reauthentication-required outcome. A later user-initiated Run after new bootstrap is a new logical submission with a new idempotency key.
  - **Cancellation (`DELETE`) and ambiguous cancellation outcome:** may use the same-session `403 csrf_invalid` recovery once; it must not recover/retry after `401`. A network, timeout, or abort failure after cancellation dispatch returns an explicit ambiguous cancellation outcome. Do not automatically issue another `DELETE` request. When the existing session remains valid, permit an explicit `GET` of the same job to reconcile its confirmed server state. A `GET` `401` terminates observation and reports session expiration without bootstrapping a new session. Never report cancellation success without confirmed server metadata. Existing CSRF, idempotency, session, and API contracts are unchanged.
  - **`GET /v1/executions/{id}`** has no CSRF-protected state change and never auto-recovers/replays. `401` is terminal for that observation.
  - **Ambiguous submit outcome:** a network/timeout/abort failure after dispatch returns explicit `ambiguous`, retains the immutable in-memory snapshot (same key/payload), and never automatically creates a new submission. Explicit retry is allowed only with the same session/idempotency scope and identical serialized payload. If the session was lost/changed or safe replay cannot be established, return an explicit ambiguous outcome requiring user action; never bootstrap a new session and replay the same logical submission or generate a replacement key automatically. Snapshots are never persisted and disappear on reload/tab close.

##### DraftStore and polling

- **`DraftStore`:** explicit load/save/clear result unions (`found`, `not_found`, `corrupt`, `newer_schema`, `unavailable`; `saved`, `cleared_elsewhere`, `newer_schema`, `quota_exceeded`, `unavailable`; `cleared`, `unavailable`). IndexedDB stores source drafts per language plus a monotonic generation in one transaction; clear deletes drafts and increments generation; stale writes return `cleared_elsewhere` without writing; older schemas migrate transactionally, newer schemas are never overwritten, malformed records do not throw; blocked/quota/open failures map to typed outcomes. Only source drafts are stored; stdin/tokens/keys/active execution state are never persisted.
- **`ExecutionPoller`:** first `GET` after 300ms; delay ×1.5 to 5s cap with ±20% jitter; reset to 300ms on status change; single in-flight request; 5s per-request timeout; stop on terminal status, unmount, new run, or explicit stop; 5-minute automatic window with explicit `refreshNow()` starting a new bounded window; transient network/timeout/5xx backoff 1s×2 capped at 10s within the window. `401` stops observation and reports session expired without bootstrapping or retrying the old job; `404`/other 4xx/contract failure stops safely. Poller uses the shared API client’s `GET` policy (`none` for 401 recovery) so behavior is consistent.

##### Implementation sequence and tests

1. **Workspace/tooling:** create `web/`, exact pinned dependencies/lockfile, strict TypeScript/Vite/Vitest/Playwright/ESLint configs, minimal inert React `main.tsx`, test-only harness separation, Node 24 verification. No visual UI.
2. **API contracts/decoders:** exact types, strict response/error validation, unit tests for all verified shapes and invalid inputs.
3. **Transport/execution client:** same-origin fetch, timeout/abort, submit/get/cancel, error mapping, immutable submission snapshot, ambiguous-outcome policy; unit tests for exact headers/body/status/replay/conflict and no auto resubmission.
4. **SessionCoordinator + Web Locks:** in-memory single-flight, operation-specific recovery policy, Web Locks adapter; fake-clock unit tests.
5. **IndexedDB lease fallback:** atomic lease/renewal/release, expiry takeover, lease-loss abort, fail-closed behavior; unit and browser tests.
6. **DraftStore:** record schema/migration, generation-checked save/clear, IDB implementation and typed failures; unit/browser tests.
7. **ExecutionPoller:** fake-clock unit tests for intervals/jitter/backoff/cancel/timeout/terminal/window/manual refresh/401 stop; shortened-timer browser test.
8. **Cross-browser integration and bundle audit:** Chromium/Firefox/WebKit tests for Web Locks, forced IndexedDB fallback, concurrent tabs, lease expiry/release, draft clear safety, storage/privacy assertions; production build audit.

**Required browser-test coverage:** Chromium, Firefox, and WebKit using a test-only same-origin M2 API fixture (validating Origin/cookies/CSRF/idempotency and contract statuses). Tests must cover concurrent first bootstrap, established-session reuse, forced IndexedDB fallback with Web Locks present, lease expiry/release, fail-closed when both mechanisms are unavailable, draft persistence/clear generation across tabs, unavailable/quota storage, 401 stop with no automatic recovery/retry, and no sensitive data in browser storage/logs. Fixture tests are not a substitute for M3.4 real Go API/PostgreSQL end-to-end tests.

**Production bundle exclusion and audit requirement:** `npm run build` produces only the production app graph from `index.html`/`src/app/main.tsx`. A required post-build `scripts/audit-production-bundle.mjs` (Node built-ins only) must fail verification if the Vite manifest or emitted bundle includes any `tests/`, harness, fixture, or test-only module; references test/dev packages (`vitest`, `@playwright/test`, `jsdom`, Testing Library, `@axe-core`); or ships test-only control endpoints/markers. Source maps for test content are not emitted. The audit is part of the required verification command, and its result is reviewed at the M3.1 exit gate.

**Local verification commands (for authorized implementation later):**

```sh
cd web
node --version                       # must match .mise.toml Node 24.x
npm ci
npm run typecheck
npm run lint
npm run test:unit
npm run build
npm run audit:bundle
npx playwright install chromium firefox webkit   # once per environment
npm run test:browser
cd ..
go test ./... -count=1
git diff --check
```

**M3.1 exit criteria:**

- The headless `web/` workspace, modules, interfaces, tests, lockfile, and bundle audit are reviewed and accepted.
- Strict TypeScript, lint, unit tests, build, production bundle audit, and Chromium/Firefox/WebKit browser suites pass.
- Operation-specific recovery tests prove `403 csrf_invalid` allows at most one same-session recovery/retry with identical key/payload, while `401` never auto-bootstraps/retries submissions or old-job polling; ambiguous writes remain explicit and in-memory only.
- No product UI, design implementation, Monaco, SSE/WebSockets, real execution, backend/migration changes, or unapproved dependencies are introduced.
- M3.1 authorization and dependency footprint were explicitly approved by the owner at commit `f0419df` before implementation began.

**M3.2 — Visual system and accessible shell**
- **Entry:** M3.0 approved baseline (`a539971`; outstanding validation gates remain incomplete) and M3.1 completed (`66d1312`); explicit owner M3.2 authorization is still required before implementation.
- **Deliverables:** approved tokens/themes/typography/icons and accessible primitives; app shell per approved `docs/DESIGN_SYSTEM.md` specifications (historical Phase 0 `docs/UX_FLOWS.md` and `docs/mockups/*.svg` are not visual authority), with top bar, desktop resizable split, compact/mobile single-column navigation, status strip, and empty Input/Output states; system-preference theme initialization, explicit local theme choice, reduced-motion support, and error boundary.
- **Acceptance:** visual review against the approved `docs/DESIGN_SYSTEM.md` baseline; automated contrast regression test reads actual theme token values and verifies text, non-text boundaries, focus, status, and disabled pairs in both themes; keyboard, focus, dialog, tab, and splitter tests; responsive checks at 320, 360, 768, 1024, 1280, and 1440 px; shell usable before Monaco loads. Outstanding M3.0 validation gates applicable to M3.2 (font/icon verification, contrast regression, responsive/keyboard/accessibility evidence) remain incomplete until recorded evidence exists; M3.0 gates not applicable to M3.2 (such as the Monaco readability gate) are not marked complete by M3.2 acceptance. No validation gate may be described as passed without recorded evidence.
- **Exit gate:** visual and accessibility review sign-off.

**M3.3 — Editor, drafts, settings, and shortcuts**
- **Entry:** M3.2 accepted and M3.1 `DraftStore` available.
- **Deliverables:** lazy Monaco with distinct per-language models and starter templates for `c`, `cpp`, `python`, `java`, `rust`, and `javascript`; draft autosave/restore and privacy-aware status; clear-drafts flow; quota/corruption handling; theme, font size, word wrap, tab size, and shortcut-reference settings; workspace-scoped Run (`Ctrl/Cmd+Enter`), Stop (`Ctrl/Cmd+Shift+Enter`), and save (`Ctrl/Cmd+S`); Escape reserved for dialog/menu dismissal and editor behavior.
- **Acceptance:** language switching preserves models/drafts; reload restores saved drafts when storage works; storage failures leave editing usable in memory with explicit status; clearing is safe across open tabs; shortcuts do not override Monaco’s native `Ctrl/Cmd+Enter`/`Ctrl/Cmd+Shift+Enter` text-editing bindings; the mandatory six-language light/dark monochrome syntax-readability gate passes or approved controlled Monaco-only semantic hues are recorded, and syntax/selection/error contrast passes automated checks; real-browser validation covers Monaco selection/editing, IME, on-screen keyboard, Run/Stop accessibility, mock disclosure visibility, no horizontal overflow, and keyboard/screen-reader behavior at 320, 360, 768, 1024, and 1440 px; source never appears in console logs.
- **Exit gate:** editor, privacy, persistence, syntax-readability, keyboard, and responsive validation review.

**M3.4 — Mock execution vertical slice**
- **Entry:** M3.1–M3.3 accepted; Milestone 2 Go API and PostgreSQL run locally in `local`/`test` mock mode.
- **Deliverables:** Run/Stop controls using the verified metadata endpoints; explicit mock-mode identification and unavailable-output state; immutable-submission idempotency; cross-tab session coordination; bounded metadata polling; safe error, limit, replay, and ambiguous-outcome handling.
- **Acceptance:** Playwright tests against the real Go API and PostgreSQL cover bootstrap, concurrent tabs, submit/replay/conflict, Stop/cancellation states, expiry/CSRF recovery, polling stop/backoff, and absence of fake results. Reload never automatically resubmits and does not claim a run was cancelled, completed, or recovered.
- **Exit gate:** integration and browser-test review.

**M3.5 — Hardening and handoff**
- **Entry:** M3.1–M3.4 accepted.
- **Deliverables:** cross-browser session-coordination, draft, responsive, and real-device validation tests; manual keyboard, focus, zoom, reduced-motion, contrast, and screen-reader smoke checks; explicit evidence for mobile Monaco selection/editing, IME, on-screen keyboard, and mock disclosure visibility; local run instructions (Go API/PostgreSQL plus same-origin Vite proxy preserving `Origin`); documentation of privacy behavior, browser fallbacks, and limitations.
- **Acceptance:** required cross-browser session-coordination, draft, responsive, and mobile-editing suites/checklists pass in Chromium, Firefox, and WebKit plus real-device IME/keyboard validation; screenshots alone are not accepted; existing Go tests/race/vet/build remain passing; no backend or migration changes; final independent review finds no open critical accessibility, security, or contract issue.
- **Exit gate:** Milestone 3 accepted.

#### Failure-isolated interfaces

- **`DraftStore`:** small load/save/clear boundary owned by the workspace layer. It returns explicit outcomes such as saved, unavailable, quota exceeded, corrupt record, and cleared elsewhere instead of leaking IndexedDB exceptions. Storage loss degrades to memory-only drafts with visible status and never blocks editing, rendering, or Monaco models.
- **`SessionCoordinator`:** small ensure/invalidate/recover boundary owned by the API/session layer. It serializes bootstrap, holds the CSRF token in memory, and returns explicit ready, coordination-unavailable, timeout, or server/contract-error outcomes. Coordinator failure disables session-dependent actions with an actionable message; it cannot break the editor, drafts, or shell.
- The IndexedDB and Web Locks/lease implementations stay private behind these interfaces so alternative/fallback implementations and tests do not spread storage or lock details through UI code.

#### Cross-tab session coordination

- Use one in-tab single-flight promise plus an exclusive Web Locks lock (`kyro-session-bootstrap-v1`) as the primary mechanism. Each holder performs `POST /v1/session`, so later tabs see the first tab's HttpOnly cookies and reuse the same session; no token sharing or storage is needed.
- Web Locks requires a secure context; verified browser support is Chrome/Edge 69+, Firefox 96+, and Safari 15.4+ (MDN browser-compat data). HTTPS and localhost/127.0.0.1 development qualify; non-secure LAN development falls back.
- When Web Locks is unavailable, use an atomic IndexedDB lease with a random owner ID, 8-second expiry, 2-second conditional renewal, and conditional release. Acquisition retries every 150–500 ms with jitter for at most 10 seconds; bootstrap HTTP timeout is 6 seconds. Lease loss aborts/discards the in-flight response. Crashed tabs recover through lease expiry.
- If neither Web Locks nor IndexedDB is usable, do not start a session and disable Run with an explicit explanation. No unserialized fallback is allowed. Editing and memory-only drafts remain available.
- Coordination timeout/failure releases the lock/lease, leaves no token in memory, and sends no `/v1/executions` request. There is no automatic bootstrap retry loop. A lost response may leave cookies or an unused orphan session; the next explicit retry calls `POST /v1/session` again, which reuses cookies when present.
- A `401 unauthorized` or `403 csrf_invalid` from a protected request may trigger at most one fresh bootstrap and one retry of that same user action; `origin_not_allowed` is not retried.

#### Immutable submission and ambiguous-outcome retries

- Each logical run creates one immutable in-memory submission snapshot containing a generated idempotency key and the exact `language`, `source`, and `stdin` values. Retries reserialize only from that snapshot: the same key and identical payload are mandatory.
- The immutable submission snapshot (idempotency key and exact payload) is retained in memory for explicit retries while the page remains open. It is never persisted to `localStorage`, IndexedDB, or any other storage. On page reload or tab closure, the snapshot is discarded.
- Reload must never automatically resubmit an ambiguous request or generate a replacement idempotency key for that previous logical run.
- If a `POST /v1/executions` outcome is ambiguous (timeout, abort, lost connection, or response unreadable after sending), the client does not automatically create or submit a new job. Only an explicit retry of that same logical submission is allowed, reusing the key and payload so the server can replay or conflict.
- A `401`/`403 csrf_invalid` happens before job submission and may be retried once after re-bootstrap using the same key and payload. A `409 idempotency_conflict` is surfaced and never silently retried with a new key. Any edit or new Run is an explicit new logical submission with a new key.
- Keys, payloads, and result metadata are never logged or written to browser storage. The UI must not claim acceptance until the API returns job metadata.

#### Local draft privacy and persistence

- Source drafts are stored per language in plaintext IndexedDB; stdin is memory-only in Milestone 3. Preferences use `localStorage`. Session/CSRF tokens, idempotency keys, and active execution state are never stored.
- Status copy distinguishes “Saved in this browser” from “Not saved in this browser”. Settings explain that drafts are unencrypted in this browser profile, unsynced, persist until cleared or removed by the browser, and that running sends source/stdin to the API for validation/fingerprinting and discard.
- “Clear local drafts” uses confirmation, deletes all draft records and increments a store generation in one transaction, and resets the current workspace to templates. Other open tabs check the generation before writing; on mismatch they refuse to save, stop autosave for stale state, and warn without discarding in-memory text.
- Quota/transaction failures and blocked or unavailable IndexedDB preserve in-memory editing, report unsaved status, and stop automatic retry until the next edit or explicit clear. Malformed records are handled without crashing; older schemas migrate transactionally; newer unknown versions are never overwritten. One draft per language, last-write-wins, with no history or live sync.

#### Bounded mock-status polling

- Poll only the mock metadata endpoint: first `GET` after 300 ms, delay grows by 1.5× to a 5-second cap with ±20% jitter, reset to 300 ms on an observed status change. Only one request is in flight; schedule after completion.
- Per-request deadline is 5 seconds including body read. Abort on terminal status, unmount, new run, or observation cancellation.
- Stop automatic polling after 5 minutes from submission, retaining the last confirmed state and offering explicit “Refresh status” that starts a new bounded window.
- On network/timeout or unexpected transient server failures, keep the last confirmed state, show “Unable to refresh status”, and retry with 1-second exponential backoff capped at 10 seconds within the same overall window. Do not assume `Retry-After`.
- `401` stops polling and reports that the session expired and the job is no longer accessible without bootstrapping for the old job. `404`, other 4xx, or invalid response shape stop automatic polling with a safe error.
- Stop sends `DELETE` once. A `202` means stopping/cancel-requested and polling continues; a terminal `200` ends immediately. An ambiguous DELETE outcome never displays “cancelled” and may be explicitly retried because the server operation is idempotent.

#### Proposed frontend dependencies

Package versions are locked only during authorized implementation; none are approved for installation by this document. `web/` uses npm with the already-pinned Node 24.

- Runtime: `react`, `react-dom` (documented framework); `monaco-editor` directly with lazy Vite workers (no wrapper/plugin).
- Build/typecheck: `vite`, `@vitejs/plugin-react`, `typescript`, `@types/react`, `@types/react-dom`, `@types/node`.
- Unit/component tests: `vitest`, `jsdom`, `@testing-library/react`, `@testing-library/dom`, `@testing-library/user-event`.
- Browser/accessibility tests: `@playwright/test` (browser binaries installed separately during implementation), `@axe-core/playwright`.
- Lint: `eslint`, `@eslint/js`, `typescript-eslint`, `eslint-plugin-react-hooks`, `globals`.

Deliberately omitted: UI/CSS frameworks, component kits, routers, state/query libraries, schema libraries, Monaco wrappers/plugins, icon/font packages, MSW, and Prettier. Approved fonts/icons are vendored with notices instead of added as packages.

#### Cross-browser verification

- Playwright Chromium, Firefox, and WebKit suites must cover concurrent-tab first bootstrap, established-session reuse, lock/lease release, and failures.
- Force the IndexedDB lease path and verify it runs even where Web Locks exists, in addition to exercising native Web Locks. Exercise simultaneous initial bootstraps in multiple pages of one browser context/origin, lease expiry after an interrupted holder, conditional release, and the final fail-closed path when coordination is unavailable.
- Cover draft persistence, clear-drafts generation checks across tabs, and mock Run/Stop/polling at the agreed viewport sizes. Full functional suites may remain Chromium-first, but cross-browser tests for these coordination and fallback paths are required before M3.5 acceptance.
- Real-browser validation at 320, 360, 768, 1024, 1280, and 1440 px must exercise Monaco editing/selection, IME composition, on-screen keyboard behavior, Run/Stop access, status/mock-only disclosure visibility, no horizontal page overflow, and keyboard/screen-reader behavior. Screenshots alone are not sufficient; M3.5 records device/browser, steps, results, and resolved defects.

#### Milestone 3 owner approvals and gates

Two explicit owner decisions gate Milestone 3: (1) authorization of the bounded Milestone 3 scope and frontend dependency footprint, which the owner granted for M3.1 Headless Frontend Foundation at commit `f0419df` (completed at `66d1312`) and which remains required for M3.2 and later work or any expanded implementation, and (2) approval of the M3.0 design/licensing package including draft privacy disclosure and clear-drafts UX. The M3.0 Design and Licensing Baseline was approved at commit `a539971`; `docs/DESIGN_SYSTEM.md` is authoritative for visual design and licensing, while historical Phase 0 UX flows and SVG mockups are superseded wherever they conflict. M3.0 approval is an owner-approved design/licensing decision only: it does not authorize M3.2+ implementation, backend changes, or real execution, and it is not evidence that any mandatory validation requirement was completed. All mandatory validation gates listed under M3.0 remain incomplete; no M3.0 validation gate is recorded as passed. The M3.1 authorization covers only the headless non-visual `web/` foundation and does not authorize product UI, Monaco, additional dependencies, or M3.2+. Polling timings, lock/lease choices, storage schema, directory name, package versions, and fallback mechanics are implementation details and do not require separate owner gates.

## 5. Phase 3 — planned, not authorized

**Objective:** prepare the public service for an agreed launch profile.

**Dependencies:** Phase 1B runtime selection and completed execution proof; operating owner, deployment target, agreed capacity/SLO/budget, and security review; explicit infrastructure authorization (none is provisioned under the zero-cost local approach).

**Acceptance:** security findings, fault behavior, retention, and representative load meet owner-approved criteria.

**Testing:** production-like load/failure, sandbox audit, privacy/retention verification, dependency/image review, incident/rollback rehearsal.

## 6. Phase 4+ — deferred

Potential accounts, cloud save/load, sharing, history, cross-tab live editing and draft synchronization, live stdin, language servers, or dependencies require separate product and security approval. No such work is part of this plan's current authorization.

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
8. Milestone 3 M3.0 design/licensing baseline — **owner-approved at commit `a539971`** based on `docs/DESIGN_SYSTEM.md` and `docs/IMPLEMENTATION_PLAN.md`; `docs/UX_FLOWS.md` and `docs/mockups/*.svg` remain historical Phase 0 references superseded by `DESIGN_SYSTEM.md`. The approval establishes design decisions and defined mandatory requirements only. No validation gate is recorded complete; all remain incomplete: exact font/Solar icon asset verification, notices and attribution; reproducible contrast checks from actual token values; six-language Monaco syntax-readability gate; responsive/real-browser/mobile-editing/IME/on-screen-keyboard/accessibility validation. Approval does not by itself authorize M3.2+ implementation, dependencies, backend changes, or real execution.
9. Final API contract approval — deferred to backend implementation phase.
10. Phase 1B authorization and Linux host access — pending future owner decision.
11. Milestone 3 implementation authorization and frontend dependency footprint — M3.1 Headless Frontend Foundation authorized by the owner at commit `f0419df` and completed at commit `66d1312` under `web/` within the approved footprint; product UI, Monaco, real execution, additional dependencies, backend/migration changes, and M3.2+ work remain unauthorized pending separate explicit owner approval.

No Phase 1A implementation or later work begins until the owner explicitly approves it. M3.0 baseline approval at `a539971` satisfies only the design/licensing gate, and its outstanding mandatory validation gates remain incomplete; M3.1 Headless Frontend Foundation was separately authorized at `f0419df` and completed at `66d1312` within its approved scope and footprint, while M3.2 and later Milestone 3 work remain unauthorized until separate explicit scope/dependency authorization. Phase 1B additionally requires Linux infrastructure authorization and resolution of the relevant decisions above.
