# Kyro Design System

**Status:** Phase 0 proposal; visual review required before frontend implementation
**Product surface:** compiler workspace, not a generic dashboard

## 1. Design direction

Kyro should feel like a quiet, precise workbench: the code and output are the content, while the surrounding UI is compact and predictable. The distinctive cue is a restrained jade execution signal on a mineral-slate foundation. Avoid decorative gradients, glowing effects, repeated cards, and motion without meaning.

No decorative illustrations are required. The interface should be functional before expressive; visual character comes from typography, measured spacing, and the execution-state treatment.

## 2. Color tokens

These proposed values are starting tokens; the final palette requires contrast testing with actual component states.

| Token | Dark | Light | Purpose |
|---|---|---|---|
| `canvas` | `#111A20` | `#F2F5F4` | Main app background |
| `surface` | `#1A252C` | `#FFFFFF` | Editor and primary panes |
| `surface-raised` | `#26343C` | `#E8EFED` | Menus, selected rows, popovers |
| `text-primary` | `#E7EEEF` | `#202A2E` | Main UI copy |
| `text-secondary` | `#A0AFB3` | `#5C6B70` | Supporting labels |
| `accent` | `#83D1BE` | `#006D63` | Primary action, focus, active state |

Additional semantic tokens:

- `border-subtle`: dark `#35454C`, light `#C5D2CF`
- `border-strong`: dark `#61727A`, light `#87989B`
- `success`, `warning`, and `error`: select accessible semantic values during visual QA; pair with text/icon, never communicate by hue alone.
- Focus rings must be visible against both the canvas and raised surfaces.

Contrast acceptance: check text, controls, focus rings, editor selection, diagnostic states, and disabled states against WCAG 2.2 AA before frontend implementation. Do not rely on opacity-only contrast.

## 3. Typography

### Proposed families

- UI: **IBM Plex Sans**, with system sans-serif fallbacks.
- Editor and numeric metrics: **IBM Plex Mono**, with system monospace fallbacks.
- Verify font distribution terms and include required notices before bundling.

### Scale and use

| Style | Size / line height | Weight | Use |
|---|---:|---:|---|
| Compact | 12 / 16 px | 400–500 | Hints and secondary metadata |
| Control | 13 / 18 px | 500 | Buttons, selectors, short labels |
| Body | 14 / 20 px | 400 | General interface and diagnostics |
| Panel title | 16 / 24 px | 600 | Input/Output pane headings |
| Dialog title | 20 / 28 px | 600 | Settings and confirmation dialogs |
| Editor | 13.5–14 / 21 px | 400 | Code, default; user-adjustable |
| Metrics | 12–13 / 18 px | 400 | Tabular-numeric runtime data |

Use sentence case and stable terminology. Avoid tiny uppercase labels and decorative typographic contrast. Code must remain legible at 100% zoom; support browser zoom without clipping controls.

## 4. Spacing, grid, and geometry

- Base unit: 4 px. Preferred spacing steps: 4, 8, 12, 16, 24, 32, 40 px.
- App top bar: 52 px high; pane header: 40 px; status strip: 24 px.
- Desktop workspace: full available viewport; no marketing-page max-width.
- Wide desktop: editor 60%, output/input 40%, user-resizable with an accessible separator.
- Compact desktop: keep minimum viable pane widths; switch to stacked panes when the split becomes cramped.
- Mobile: single-column, one primary panel visible at a time; use Code/Input/Output navigation.
- Border radius: 4 px for controls, 6 px for menus/dialogs; no rounded-card treatment on every region.
- Use one-pixel separators and surface changes for hierarchy; avoid shadows except where needed to distinguish a floating menu.
- Align toolbar controls, pane titles, editor gutter, output baseline, and status strip to a consistent 4 px grid.

Breakpoint values are design test points, not device guarantees: 1280 px, 1024 px, 768 px, and narrow 360 px.

## 5. Iconography and assets

- Proposed family: Solar Linear from [D2 Icons](https://icons.d2studio.dev/icons), subject to visual review.
- D2’s [license page](https://icons.d2studio.dev/docs/license) lists Solar under CC BY 4.0 and requires attribution, a license link, and a note if icons are modified. Proposed notice (adjust the modification statement to match shipped assets):

  > Icons: based on Solar by 480 Design (https://www.figma.com/community/file/1166831539721848736), licensed under CC BY 4.0 (https://creativecommons.org/licenses/by/4.0/). Source: https://icons.d2studio.dev/icons. Changes: [describe changes or state “none”].

- Use one family and one visual style; avoid mixing sticker/pixel/outline families.
- Standard sizes: 16 px inline/compact, 18 px toolbar, 20 px prominent action.
- Icon-only controls require accessible names and tooltips; do not use decorative icons where text is clearer.
- Keep license notice with the shipped asset inventory and third-party notices.

## 6. Components and states

Core components:

- `AppShell`, `WorkspaceToolbar`, `LanguagePicker`, `RunButton`, `StopButton`
- `EditorPane`, `EditorToolbar`, `EditorSettingsPopover`, `PaneSplitter`
- `InputPane`, `OutputPane`, `OutputConsole`, `DiagnosticList`
- `ExecutionStatus`, `ExecutionMetrics`, `QuotaNotice`
- `ShortcutDialog`, `Toast`, `ConfirmDialog`, `EmptyState`

States must have visible text and semantics: idle, queued, starting, compiling, running, completed, compile failure, nonzero exit, timeout, resource limit, cancelled, queue full, disconnected, and internal service failure.

Buttons must have distinct enabled, hover, pressed, focus-visible, and disabled states. Disabled actions explain why where useful. Destructive or interrupting actions receive confirmation only when the action is irreversible; stopping a run should be immediate.

## 7. Motion

- Typical action feedback: 120–180 ms; use opacity/transform or a small color transition.
- Do not animate code, output text, or entire panes during normal interaction.
- Compile/run state may use a subtle non-looping transition; progress indication must not imply a known percentage when none exists.
- Success/failure state changes should be immediate and readable; optional icon feedback must be brief.
- Respect `prefers-reduced-motion`; remove nonessential movement and looping indicators.

## 8. Accessibility and content

- Keyboard access to language selection, editor actions, pane switching, dialogs, and splitter.
- Visible focus at all times; meaningful accessible names and status announcements.
- Preserve editor keyboard behavior; document application shortcuts and avoid trapping focus.
- Use plain language: “Compilation failed,” “Time limit reached,” and actionable next steps.
- Errors identify the phase and user-relevant cause without exposing host paths, stack traces, or infrastructure details.
- Empty states guide the next action. Do not blame or apologize to the user.

## 9. Responsive acceptance

- At 1280 px and wider, editor and output/input can be shown side by side.
- At 1024 px, labels and controls do not overlap; panes remain usable.
- At 768 px and below, panels switch to a single-column workflow.
- At 360 px, toolbar actions remain reachable and output text wraps or scrolls within its pane.
- Keyboard, screen-reader status, reduced-motion, zoom, and high-contrast behavior are reviewed before implementation.

## 10. Workspace mockups

See [UX Flows](UX_FLOWS.md) for annotated desktop and mobile wireframes and [Implementation Plan](IMPLEMENTATION_PLAN.md) for the mockup review gate.
