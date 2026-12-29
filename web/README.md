# Kyro Web — M3.1 Headless Frontend Foundation

This workspace contains the non-visual M3.1 frontend foundation. It intentionally has no product UI, visual styling, fonts, icons, Monaco integration, or real execution.

## Requirements

- Node 24.x, matching the repository `.mise.toml` (`node = "24"`)
- npm (lockfile is committed)

## Commands

```sh
npm ci
npm run typecheck
npm run lint
npm run test:unit
npm run build
npm run audit:bundle
npx playwright install chromium firefox webkit
npm run test:browser
```

`npm run verify` runs typecheck, lint, unit tests, production build, bundle audit, and the Chromium/Firefox/WebKit browser suite.

On macOS 27, Playwright's bundled Firefox needs an isolated app-data home to avoid the TCC-protected default Firefox directory. `playwright.config.ts` sets `CFFIXED_USER_HOME` only for the Firefox project to a process-scoped temporary directory. Chromium and WebKit projects are unchanged.

## Structure

- `src/shared/api/` — hand-written Milestone 2 contracts, strict runtime decoders, same-origin transport, session bootstrap client, execution client, safe error mapping.
- `src/features/session/` — in-memory `SessionCoordinator`, Web Locks lock, IndexedDB lease fallback, fail-closed selection.
- `src/features/workspace/drafts/` — `DraftStore` interface, record validation/migration, IndexedDB implementation with generation-checked save/clear.
- `src/features/execution/` — immutable in-memory submission snapshots and bounded metadata `ExecutionPoller`.
- `src/app/main.tsx` — inert React mount seam only; no product UI.
- `tests/unit/` — Vitest tests for contracts, transport, recovery policy, idempotency, polling, and record rules.
- `tests/browser/` — test-only harness and Playwright specs; excluded from production build.

## Security and behavior notes

- Session tokens and CSRF values live only in HttpOnly cookies and in-memory coordinator state. They are never persisted or logged.
- Idempotency keys and source/stdin submission snapshots remain in memory only. Source drafts are the only persisted user content, in IndexedDB.
- Same-session `403 csrf_invalid` recovery is limited to one controlled attempt with an unchanged session fingerprint. `401 unauthorized` never auto-bootstraps or retries submissions or old-job observation.
- Ambiguous submissions/DELETEs return explicit ambiguous outcomes. DELETE cancellation is never automatically repeated; explicit GET can reconcile confirmed server metadata.
- `GET` polling never bootstraps a new session on `401` and stops on terminal, unauthorized, not-found, contract, or window-expiry outcomes.
- When both Web Locks and IndexedDB coordination are unavailable, session bootstrap fails closed and sends no `/v1/session` request.
- The production bundle audit fails if test harnesses, fixture references, test-only dependencies, or source maps appear in `dist/`.
