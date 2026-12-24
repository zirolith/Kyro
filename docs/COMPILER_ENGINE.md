# Kyro Compiler and Execution Engine

**Status:** Phase 0 specification
**Production sandbox:** unresolved; Firecracker and gVisor must be evaluated before selection
**Rule:** the API never executes source; every compilation and run occurs inside the selected per-execution isolation boundary

## 1. Unified execution contract

The frontend submits:

- Language ID
- Advertised toolchain release ID
- Source text
- Pre-run stdin
- Idempotency key (transport header)

The service returns one execution ID and a language-neutral state/event/result shape. It does not accept arbitrary shell commands, compiler arguments, filenames, package manifests, or network configuration.

Normalize results into:

- `status`: queued, starting, compiling, running, completed, compile_failed, runtime_failed, timed_out, resource_limited, cancel_requested, cancelled, infrastructure_failed
- `phase`: queue, sandbox_start, compile, run, cleanup
- bounded `stdout` and `stderr`
- structured diagnostics when parsable, plus bounded raw compiler stderr
- nullable exit code
- compile/runtime elapsed milliseconds
- nullable memory measurement with measurement source
- `output_truncated` and resource-limit metadata

Compiler diagnostics are best-effort. The original bounded stderr remains available. Do not expose host paths or internal identifiers in diagnostics.

## 2. Language execution matrix

All releases are pinned in immutable, versioned toolchain manifests/images. Exact versions are unresolved until compatibility and security review. The language catalog reports the enabled release and capabilities.

| Language | Toolchain/runtime | MVP source shape | Procedure | Important constraints |
|---|---|---|---|---|
| C | Pinned GNU C compiler and runtime libraries | `main.c` | Compile one file to an ephemeral executable; execute it in the same sandbox. | Fixed language standard/toolchain policy; no user-supplied flags or downloaded libraries. |
| C++ | Pinned GNU C++ compiler and runtime libraries | `main.cpp` | Compile one file to an ephemeral executable; execute it in the same sandbox. | Fixed standard/library policy; no arbitrary build system or linker arguments. |
| Python | Pinned CPython runtime | `main.py` | Interpret the file inside the sandbox. | Standard library only; no package installer/network. |
| Java | Pinned OpenJDK compiler/runtime | `Main.java` | Compile the single `Main` source; execute the resulting class in the same sandbox. | Standard JDK only; cap compiler/runtime memory independently as validated. |
| Rust | Pinned Rust compiler and standard library | `main.rs` | Compile one source file to an ephemeral executable; execute it in the same sandbox. | No Cargo dependency resolution or network; fixed edition/release policy. |
| JavaScript | Pinned Node.js runtime | `main.js` | Run the script inside the sandbox. | Runtime built-ins only; no package manager or external imports from the network. |

Every toolchain process, including compilation, is untrusted with respect to the host and runs inside the same execution boundary as the submitted source.

## 3. Standard input, output, and errors

- MVP stdin is supplied before Run and is immutable for that execution.
- Capture stdout and stderr separately, with bounded combined storage and event sizes.
- Stop or terminate on output flood according to the selected sandbox's validation results; visibly mark truncation.
- Compile errors are distinct from a successful compile followed by a nonzero program exit.
- Preserve exit code if available; process termination from timeout/resource cap is a separate status.
- Normalize temporary paths in messages to a stable virtual path.
- Do not place source or output into ordinary logs or queue task payloads.
- Output is user-controlled text; render it as text, never as trusted HTML.

## 4. Limits and timeout policy

Candidate test ceilings, not final public guarantees:

| Resource | Candidate starting point |
|---|---|
| Source | 256 KiB |
| Stdin | 64 KiB |
| Combined stdout/stderr | 128 KiB |
| CPU | One vCPU-equivalent; enforce at trusted host/sandbox layer |
| Memory | 256 MiB native-language profile; Java profile separately validated |
| Scratch storage | 32 MiB ephemeral |
| Processes/open files | Explicit small caps, candidate 32 processes and 64 descriptors |
| Compile deadline | Candidate 15 s |
| Execution deadline | Candidate 10 s |

All candidates must be calibrated against cold starts and representative examples for all six languages. Enforce wall-clock deadlines with a trusted supervisor outside the guest; guest-side timers are not sufficient. Apply limits to compiler and program processes. Phase 0 can approve candidate limits and the validation method; final public limits require Phase 1 sandbox benchmarks and owner approval before launch.

## 5. Temporary files and cleanup

- Use fixed per-execution virtual paths and a fresh writable scratch layer.
- Base toolchain is immutable/read-only; scratch and generated binaries are ephemeral.
- No writable host path is exposed to the guest.
- Destroy the execution boundary and ephemeral storage on completion, timeout, cancellation, and failure.
- A cleanup sweeper reconciles worker crashes and orphaned sandbox processes.
- Do not claim physical secure erasure; document storage encryption and retention behavior.

## 6. Formatting and highlighting

- Monaco language highlighting is a frontend capability, separate from compiler diagnostics.
- Language tokenization and worker setup must be validated for all six languages.
- Formatter availability is advertised per language in `GET /v1/languages`.
- MVP formatting is permitted only through a vetted browser-side formatter integration. Its package, language coverage, license, bundle impact, and behavior must be reviewed before enabling it.
- If no reviewed browser-side formatter is available for a language, disable the action with an explanation. No server-side formatting endpoint or formatter binary in the execution image is selected for MVP.
- Formatting operates on the local editor buffer and does not submit a compile/run job or expose source to another service.

## 7. Toolchain version management

- One active pinned release per language in MVP.
- Manifests specify toolchain image digest, language ID, release ID, source shape, and runtime profile. The language catalog separately reports any reviewed browser-side formatter capability.
- Updates are reviewed, scanned, smoke-tested, and canaried; retain a rollback artifact.
- Never resolve “latest” dynamically during execution.
- No user-controlled toolchain images or arbitrary version selection in MVP.

## 8. Per-language acceptance tests

For each language, maintain known-good output, stdin transformation, compile/syntax failure, nonzero exit, timeout, output cap, and cleanup tests. Add a language only when its image and execution profile pass the same contract tests.
