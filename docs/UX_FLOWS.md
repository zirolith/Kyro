# Kyro UX Flows and Workspace Mockups

**Status:** Phase 0 wireframes; visual review required before frontend implementation
**MVP model:** one active file per language, local drafts, no account, pre-run stdin

## 1. Primary journey

1. User opens Kyro and lands in the workspace.
2. A useful language starter is present; user selects a language if needed.
3. User edits code and may enter stdin in the Input pane.
4. User selects Run or uses the documented shortcut.
5. UI shows queue/compile/run state, then streams bounded output and diagnostics.
6. User may stop the run, clear/copy output, edit, and rerun.
7. Draft remains local in the browser when the user changes language or reloads.

No account prompt, share modal, or welcome dashboard interrupts this journey.

## 2. Desktop workspace mockup

Reference viewport: 1440 × 900. Proportions are initial visual targets, to be reviewed at the breakpoint test points in the design system.

Visual artifacts: [Desktop SVG mockup](mockups/workspace-desktop.svg) · [Mobile SVG mockup](mockups/workspace-mobile.svg). These are static design references, not application code or final high-fidelity UI.

```text
┌──────────────────────────────────────────────────────────────────────────────┐
│ Kyro     [ C ▾ ] [version ▾]     ● Draft saved locally   [Settings] [ Run ] │ 52
├──────────────────────────────────────────────────────────────────────────────┤
│                                                                              │
│  EDITOR — 60%                                  INPUT / OUTPUT — 40%           │
│ ┌───────────────────────────────────────┐   ┌─────────────────────────────┐ │
│ │ main.c                          [⋯]   │   │ [Output]  [Input]           │ │ 40
│ ├───────────────────────────────────────┤   ├─────────────────────────────┤ │
│ │  1  #include <stdio.h>                │   │                             │ │
│ │  2                                     │   │  Output appears here after  │ │
│ │  3  int main(void) {                  │   │  you run the program.       │ │
│ │  4      printf("Hello, Kyro!\n");     │   │                             │ │
│ │  5      return 0;                     │   │                             │ │
│ │  6  }                                  │   │                             │ │
│ │                                       │   │                             │ │
│ │                                       │   │                             │ │
│ └───────────────────────────────────────┘   └─────────────────────────────┘ │
│                 ◀ accessible resize separator ▶                            │
├──────────────────────────────────────────────────────────────────────────────┤
│ Ln 4, Col 18             C17                 Idle                            │ 24
└──────────────────────────────────────────────────────────────────────────────┘
```

### Desktop layout notes

- The top bar is one row; Run is the strongest action. Stop replaces or disables Run while an execution is active.
- Language and advertised toolchain release are explicit. Unsupported or temporarily disabled releases cannot be selected.
- “Draft saved locally” is a local persistence status, not a cloud-save promise.
- Main editor takes approximately 60% of the width. The right pane takes approximately 40%.
- The right pane contains **Output** and **Input** tabs. Output is selected by default. Input copy states that stdin is supplied before Run.
- Output uses a monospace surface and wraps or horizontally scrolls long lines without widening the whole page.
- Editor minimap is off by default. Line numbers, syntax highlighting, and visible cursor position are on.
- The bottom strip shows useful editor/execution metadata without duplicating toolbar labels.
- No sidebar is included in MVP; it would add navigation without an MVP destination.

## 3. Stdin flow mockup

```text
┌──────────────────────────────────────────┐
│ [Output]   [Input ●]                     │
├──────────────────────────────────────────┤
│ Provide input before you run the program.│
│                                          │
│ 42                                       │
│ hello                                    │
│                                          │
│                                          │
└──────────────────────────────────────────┘
```

The UI makes clear that editing stdin after a run starts does not affect that run. Live stdin is deferred.

## 4. Running and result states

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

- Queued: “Waiting for an execution worker…”; queue-full response offers a retry hint only if the service provides one.
- Compiling/running: show phase and elapsed time; do not invent a percentage.
- Completed: show exit status, duration, and measured memory if available.
- Compile failure: show compiler diagnostics separately from runtime output.
- Timeout/resource limit: name the limit reached without exposing host details.
- Cancelled: report that the run was stopped.
- Output overflow: stop or truncate according to the agreed policy and visibly mark truncation.

## 5. Mobile workspace mockup

Reference viewport: 390 × 844. The mobile UI is a single-column workbench, not a compressed desktop split.

```text
┌──────────────────────────────┐
│ Kyro       [C ▾]      [Run]  │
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
│ Ln 4, Col 18     ● Idle       │
└──────────────────────────────┘
```

The mobile Run action stays visible when practical, but must not cover editor content or the on-screen keyboard. Stop replaces Run while active. Pane switching retains scroll/editor state. Output remains selectable and copyable.

## 6. Keyboard and settings flows

- `Ctrl/Cmd+Enter`: run the active program when focus is in workspace chrome outside the Monaco editor; inside Monaco, preserve the editor’s native text-editing binding.
- `Ctrl/Cmd+Shift+Enter`: dedicated Stop shortcut when focus is in workspace chrome outside the Monaco editor; inside Monaco, preserve the editor’s native text-editing binding.
- `Escape`: conventional dialog/menu dismissal and editor behavior only; never stops an execution.
- `Ctrl/Cmd+S`: persist the local draft and suppress the browser Save Page action while the workspace is active.
- Shortcut reference lists all bindings and platform-specific modifier names.
- Settings popover/dialog includes theme, editor font size, word wrap, tab size, and shortcut reference. Avoid adding unapproved options.

## 7. Error and recovery flows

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
