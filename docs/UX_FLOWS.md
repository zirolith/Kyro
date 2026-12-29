# Kyro UX Flows and Workspace Mockups

**Status:** Historical Phase 0 UX flows and wireframe notes. Superseded for visual design, tokens, typography, icons, copy, layout, accessibility, responsive behavior, and licensing by the approved `docs/DESIGN_SYSTEM.md` (`a539971`), and for scope, authorization, and sequencing by `docs/IMPLEMENTATION_PLAN.md`. Retained as historical reference for journey intent and deferred-screen references; not an implementation or visual-review authority.
**Scope note:** Sections and steps describing real-execution Run/Stop behavior, compilation, streaming output, output clearing/copying, diagnostics, worker failures, timeouts, exit status, or measured metrics are retained as **future Phase 1B references**, not current Milestone 3 behavior. Current Milestone 3 uses mock-only metadata statuses and must not imply or fabricate execution output.
**MVP model:** one active file per language, local drafts, no account, pre-run stdin

## 1. Primary journey

1. User opens Kyro and lands in the workspace.
2. A useful language starter is present; user selects a language if needed.
3. User edits code and may enter stdin in the Input pane.
4. User selects Run or uses the documented shortcut.
5. UI shows queue/compile/run state, then streams bounded output and diagnostics.
6. User may stop the run, clear/copy output, edit, and rerun.
7. Draft remains local in the browser when the user changes language or reloads.

Steps 4–6 describe the future Phase 1B real-execution flow: Run/Stop behavior, compilation, streamed output, diagnostics, output clearing/copying, and rerun. They are not current Milestone 3 functionality. Approved Milestone 3 instead shows mock-only metadata status (`queued`, `mock_processing`, `cancel_requested`, `completed`, `cancelled`, `infrastructure_failed`) and never presents fabricated output, diagnostics, exit codes, timing, or memory.

No account prompt, share modal, or welcome dashboard interrupts this journey.

## 2. Desktop workspace mockup

**Historical reference only:** this Phase 0 wireframe is superseded by the approved desktop specification in `docs/DESIGN_SYSTEM.md` §2–§4. Where this section or the SVG differs, `DESIGN_SYSTEM.md` is authoritative. The Run/Stop and execution behaviors shown in this historical wireframe are **future Phase 1B real-execution references**, not current Milestone 3 functionality.

Reference viewport: 1440 × 900.

Visual artifacts: [Desktop SVG mockup](mockups/workspace-desktop.svg) · [Mobile SVG mockup](mockups/workspace-mobile.svg). These are historical static Phase 0 references, not application code, current design specifications, or final high-fidelity UI. Do not use them as visual-review authority.

```text
┌──────────────────────────────────────────────────────────────────────────────┐
│ Kyro   [ C ▾ ] [Mock only]  ● Saved in this browser [Settings] [ Run ]       │ 52
├──────────────────────────────────────────────────────────────────────────────┤
│                                                                              │
│  EDITOR — 8/12 (66.7%)                          OUTPUT — 4/12 (33.3%)        │
│ ┌───────────────────────────────────────┐   ┌─────────────────────────────┐ │
│ │ main.c                          [⋯]   │   │ [Output]  [Input]           │ │ 40
│ ├───────────────────────────────────────┤   ├─────────────────────────────┤ │
│ │  1  #include <stdio.h>                │   │                             │ │
│ │  2                                     │   │      No code was executed   │ │
│ │  3  int main(void) {                  │   │   Mock-only explanation     │ │
│ │  4      printf("Hello, Kyro!\n");     │   │                             │ │
│ │  5      return 0;                     │   │                             │ │
│ │  6  }                                  │   │                             │ │
│ │                                       │   │                             │ │
│ └───────────────────────────────────────┘   └─────────────────────────────┘ │
│                 ◀ accessible resize separator ▶                            │
├──────────────────────────────────────────────────────────────────────────────┤
│ Ln 4, Col 18                                 Ready                            │ 28
└──────────────────────────────────────────────────────────────────────────────┘
```

### Desktop layout notes

- The top bar is one row, 52px high in the approved baseline; Run is the strongest action. The Run/Stop execution behavior shown in this historical flow is a **future Phase 1B real-execution reference**, not current Milestone 3 functionality.
- The approved top bar has a language selector only; a toolchain/version selector is not part of the approved baseline or verified Milestone 2 API.
- Approved draft copy is “Saved in this browser” / “Not saved in this browser,” not “Draft saved locally.”
- Approved desktop proportions are editor 8/12 (66.7%) and workbench 4/12 (33.3%), with the constraints in `DESIGN_SYSTEM.md` §2; the Phase 0 60/40 note is superseded.
- The right pane contains **Output** and **Input** tabs, with Output selected by default. Approved Output empty-state copy is “No code was executed” plus the mock-only explanation in `DESIGN_SYSTEM.md` §14.
- Real stdout/stderr output, output clearing/copying, and long-line output handling are future Phase 1B references, not Milestone 3 behavior.
- The approved status rail is 28px high on desktop/tablet with execution state, cursor/language metadata, and draft/privacy/mock profile when present; the Phase 0 `Idle`, `C17`, and 24px rail are superseded. “Ready” is the approved idle label.
- Editor minimap is off by default. Line numbers, syntax highlighting, and visible cursor position are on; final Monaco tokens remain subject to the M3.3 readability gate.
- No sidebar is included in MVP; it would add navigation without an MVP destination.

## 3. Stdin flow mockup

```text
┌──────────────────────────────────────────┐
│ [Output]   [Input ●]                     │
├──────────────────────────────────────────┤
│ Standard input for the next run.         │
│ Stays in memory; not saved in drafts.    │
│                                          │
│ 42                                       │
│ hello                                    │
│                                          │
└──────────────────────────────────────────┘
```

Approved Input help copy is: “Standard input is sent with the next run. It stays in memory only and is not saved in drafts.” Live stdin is deferred, Milestone 3 mock jobs do not execute input, and real execution using stdin is a future Phase 1B reference.

## 4. Running and result states — future Phase 1B reference

**Historical/future reference only:** the flow below describes real-execution Run/Stop behavior, compilation, streamed output, output clearing/copying, diagnostics, worker failures, timing, and memory metrics. It is retained as a **future Phase 1B** reference, not current Milestone 3 behavior or approved Milestone 3 copy. It must not be implemented or displayed in Milestone 3. Current Milestone 3 uses only the mock-only metadata statuses and copy in `DESIGN_SYSTEM.md` §12 and §14.

```text
┌──────────────────────────────────────────┐
│ [Output ●]   [Input]                     │
├──────────────────────────────────────────┤
│ Compiling…                      [Stop]    │
│                                          │
│ Output is streamed here as it is produced│
│                                          │
├──────────────────────────────────────────┤
│ 0.18 s     Memory: unavailable           │
└──────────────────────────────────────────┘
```

**Future Phase 1B real-execution behavior (not Milestone 3):**

- Queued: “Waiting for an execution worker…”; queue-full response offers a retry hint only if the service provides one.
- Compiling/running: show phase and elapsed time; do not invent a percentage.
- Completed: show exit status, duration, and measured memory if available.
- Compile failure: show compiler diagnostics separately from runtime output.
- Timeout/resource limit: name the limit reached without exposing host details.
- Cancelled: report that the run was stopped.
- Output overflow: stop or truncate according to the agreed policy and visibly mark truncation.

## 5. Mobile workspace mockup

**Historical reference only:** this Phase 0 mobile wireframe is superseded by the approved mobile specification in `docs/DESIGN_SYSTEM.md` §3–§4.

Reference viewport: 390 × 844 (historical Phase 0 reference); approved design tests use a 360px design viewport and require 320px reflow.

```text
┌──────────────────────────────┐
│ Kyro    [C ▾] [Run] [⋯]      │
├──────────────────────────────┤
│ [Code]    [Input]    [Output]│
├──────────────────────────────┤
│ main.c                   [⋯] │
├──────────────────────────────┤
│  1  #include <stdio.h>       │
│  2                            │
│  3  int main(void) {          │
│  4    printf("Hello");        │
│  5    return 0;               │
│  6  }                         │
│                              │
│                              │
├──────────────────────────────┤
│ Ln 4, Col 18  Ready  Mock    │
└──────────────────────────────┘
```

The approved mobile top bar layout includes brand, compact language selector, Run/Stop, and a 44px overflow menu for Settings/Shortcuts. `Mock only` moves into the status rail below 768px, and the status rail has min-height 32px and keeps execution and draft state visible. Pane switching retains scroll/editor state.

**Future Phase 1B real-execution reference behavior:** mobile Run/Stop activation, replacing Run with Stop while a real execution is active, keeping controls clear of editor content and the on-screen keyboard, and real output clearing/copying belong to future Phase 1B real-execution behavior, not current Milestone 3 functionality. Current Output is the mock-only empty state; real selectable/copyable output is future Phase 1B scope.

## 6. Keyboard and settings flows

**Future Phase 1B real-execution reference behavior:** the `Ctrl/Cmd+Enter` Run and `Ctrl/Cmd+Shift+Enter` Stop execution behavior in this historical flow is a future Phase 1B reference, not current Milestone 3 functionality. Current mock-only execution behavior and shortcut implementation are governed by `DESIGN_SYSTEM.md` and `IMPLEMENTATION_PLAN.md`.

- `Ctrl/Cmd+Enter` (future Phase 1B real-execution reference): run the active program when focus is in workspace chrome outside the Monaco editor; inside Monaco, preserve the editor’s native text-editing binding.
- `Ctrl/Cmd+Shift+Enter` (future Phase 1B real-execution reference): dedicated Stop shortcut when focus is in workspace chrome outside the Monaco editor; inside Monaco, preserve the editor’s native text-editing binding.
- `Escape`: conventional dialog/menu dismissal and editor behavior only; never stops an execution.
- `Ctrl/Cmd+S`: persist the local draft and suppress the browser Save Page action while the workspace is active.
- Shortcut reference lists all bindings and platform-specific modifier names.
- Approved Settings sections are Appearance (System/Light/Dark), Editor (font size, word wrap, tab size), Shortcuts, Local drafts, and Credits & licenses. Avoid adding unapproved options.

## 7. Error and recovery flows

**Future Phase 1B reference:** the entire table below — including Run/Stop and stop-confirmation behavior, queue/worker failures, compilation errors and diagnostics, timeout/resource caps, and network-disconnect recovery — describes real-execution infrastructure and is retained only as a **future Phase 1B** reference, not current Milestone 3 behavior. Current Milestone 3 uses mock-only statuses and safe API outcomes from `DESIGN_SYSTEM.md` §12 and §14.

| Condition | User-facing behavior |
|---|---|
| Invalid/oversized request | Explain the field/limit; preserve editor content. |
| Queue at capacity | Explain that execution was not accepted; allow an explicit retry. |
| Worker unavailable | Show service unavailable, preserve code/input, do not claim a run started. |
| Compile error | Show bounded diagnostics and return to editable state. |
| Timeout/resource cap | Show the specific category and preserve source/stdin. |
| Stop requested | Show stopping state, then cancelled only after supervisor confirms termination. |
| Network disconnect | Reconnect to the same execution ID; do not automatically submit a new run. |

## 8. Deferred screens

- Snippet library/share page: only after privacy, visibility, ownership, expiry, and abuse rules are approved.
- Account/profile/history: only after cloud persistence and retention are approved.
- Collaboration, multi-file projects, and live stdin are not part of MVP.
