# Kyro Product Requirements

**Status:** Phase 0 planning draft, incorporating approved product decisions
**Scope:** Product requirements for the initial public, anonymous compiler MVP
**Not in scope:** Application implementation, infrastructure initialization, or Phase 1 work

## 1. Product summary

Kyro is a browser-based workspace for writing, running, and inspecting small programs in C, C++, Python, Java, Rust, and JavaScript. The product is a focused developer tool: the default screen is the compiler workspace, not a marketing page or generic dashboard.

Arbitrary submitted programs are hostile input. Execution must occur asynchronously in an isolated sandbox, never in the Go API process or directly on the host. Outbound networking and dependency installation are disabled for the MVP.

## 2. Target users and primary jobs

| User | Job to be done |
|---|---|
| Developer validating an idea | Quickly run a small program without installing or configuring a local toolchain. |
| Developer reproducing a behavior | Paste a program and stdin, run it, and inspect stdout, stderr, exit status, or compiler diagnostics. |
| Learner or interviewer | Start from a language template, make edits, and rerun with predictable behavior. |

The MVP is not a replacement for a local IDE, a project hosting service, a package registry, or a full language-server environment.

## 3. Product principles

1. Make the edit → provide input → run → inspect loop direct.
2. Show execution state and failures in plain, actionable language.
3. Keep code, output, and controls readable during long sessions.
4. Make execution limits and data retention explicit.
5. Treat every submitted program as hostile, regardless of user identity.
6. Prefer a small reliable MVP over premature collaboration, accounts, or distributed services.

## 4. Confirmed requirements

- Public anonymous access for the initial MVP.
- Strict request rate limits, per-session/IP quotas, concurrency controls, and abuse prevention.
- Evaluate Firecracker and gVisor before selecting the production sandbox. Plain Docker is not an accepted hostile multi-tenant security boundary.
- Local application development on macOS; use a mock execution service until a dedicated Linux sandbox worker is available.
- Pre-run stdin in MVP; no interactive stdin while a program is running.
- No outbound network access from submitted programs.
- No external package installation or arbitrary dependencies in MVP.
- No accounts, cloud saves, collaboration, or execution history in MVP.
- Preserve editor drafts locally in the browser.
- Solar Linear icons may be used if visual review succeeds; include CC BY 4.0 attribution.
- Complete design system and workspace mockups are Phase 0 deliverables and must precede frontend implementation.

## 5. MVP functional requirements

### Workspace and editing

- Open directly into a usable compiler workspace.
- Support the six languages listed in §6 with one advertised, pinned toolchain release per language.
- Provide language-specific starter templates and syntax highlighting.
- Provide line numbers, editor settings, keyboard shortcuts, and local draft persistence.
- Provide an explicit format action only for languages whose formatter is included and validated; expose formatter capability through the language catalog.
- Preserve each language's local draft when switching languages.
- Provide light and dark themes; initially follow system preference and persist an explicit user choice locally.

### Execution

- Submit source and pre-run stdin to an asynchronous execution API.
- Display queued, starting, compiling, running, completed, failed, timed-out, and cancelled states.
- Provide Run and Stop actions. Stop requests cancellation; the trusted supervisor is responsible for terminating the sandbox.
- Display stdout, stderr, compiler diagnostics, exit code, elapsed time, and memory only when the runtime measures it.
- Bound source, stdin, execution time, resource use, and combined output.
- Support copy and clear actions for output.
- Use one language-independent execution contract in the frontend.

### Abuse prevention

- Require an anonymous browser session and apply limits by session and source IP.
- Enforce maximum request sizes, queued and concurrent run counts, per-run resource limits, and aggregate quotas.
- Reject unsupported languages, toolchain versions, arguments, or dependency requests.
- Provide a clear queue-full or quota-reached response; do not silently drop work.
- Keep secrets, source, stdin, and output out of application logs and metric labels.

## 6. Language scope

| Language | MVP shape | Dependencies |
|---|---|---|
| C | One source file, compile, execute | Standard toolchain only |
| C++ | One source file, compile, execute | Standard toolchain only |
| Python | One script, interpret | Standard library only |
| Java | One `Main` source file, compile, execute | JDK standard library only |
| Rust | One source file, compile, execute | Standard library only; no Cargo dependency resolution |
| JavaScript | One script, run with the selected server-side runtime | Runtime built-ins only |

Exact toolchain releases, compile/runtime deadlines, and validated formatter support remain Phase 0 decisions. They must be pinned in versioned manifests before implementation.

## 7. Non-goals for MVP

- User accounts, OAuth, team access, cloud-saved snippets, or cross-device sync.
- Shareable URLs, public snippet discovery, comments, or collaboration.
- Persistent execution history.
- Multiple source files, build systems, arbitrary compiler flags, package managers, or network downloads.
- Live stdin, debugging, profiling, language servers, or guaranteed semantic diagnostics.
- Unrestricted CPU, memory, process, storage, output, or execution time.
- A security claim that any single sandbox runtime makes arbitrary execution risk-free.

## 8. Proposed defaults requiring product confirmation

These are proposed defaults, not user-approved retention or capacity guarantees:

- Store source/stdin only while a run is pending or active; delete on terminal completion or queue expiry.
- Keep bounded output in a transient event/result store for a short TTL (proposal: one hour) for reconnect behavior.
- Keep operational execution metadata for a limited period (proposal: 30 days), without source or output.
- Candidate per-run limits for test calibration: 256 KiB source, 64 KiB stdin, 128 KiB combined output; one vCPU; 256 MiB memory for native-language profiles and a separately validated Java profile; 32 MiB scratch; bounded process and file-descriptor counts; separate compile and execution deadlines.
- Set aggregate anonymous quotas only after sandbox benchmarking and launch demand are known.

All proposals above require review before launch. They are not throughput or performance guarantees.

## 9. MVP acceptance criteria

1. Each of the six languages passes a documented compile/run or interpreter smoke test, including stdin and output.
2. Compile failures, nonzero exits, timeouts, resource-limit events, cancellation, and infrastructure failures are distinguishable in the UI and API.
3. A browser refresh/reconnect has defined behavior and does not create a duplicate run.
4. Switching languages preserves local drafts.
5. Source, stdin, and output are not written to ordinary logs.
6. Every execution is isolated by the selected runtime, has outbound networking disabled, and is cleaned up on completion, cancellation, timeout, and worker failure.
7. Rate limits and quotas return a documented, actionable response.
8. Desktop and mobile workspace layouts, keyboard operation, reduced motion, and light/dark states are reviewed before frontend implementation.

## 10. Success measures to define

Measure accepted-run rate, queue wait, time to first event, terminal outcomes by language, cancellation/timeout rates, resource saturation, abuse signals, and user return behavior. Numeric SLOs and launch capacity are intentionally unspecified until demand, budget, and worker benchmarks are agreed.

## 11. Related documents

- [Product roadmap](PRODUCT_ROADMAP.md)
- [UX flows and workspace mockups](UX_FLOWS.md)
- [Design system](DESIGN_SYSTEM.md)
- [System architecture](SYSTEM_ARCHITECTURE.md)
- [Compiler engine](COMPILER_ENGINE.md)
- [Security architecture](SECURITY_ARCHITECTURE.md)
- [API specification](API_SPECIFICATION.md)
- [Database design](DATABASE_DESIGN.md)
- [Testing strategy](TESTING_STRATEGY.md)
- [Implementation plan](IMPLEMENTATION_PLAN.md)
