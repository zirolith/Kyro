# Kyro M3.0 Design and Licensing Package

**Status:** Approved M3.0 Design and Licensing Baseline (approved at commit `a539971`; approval recorded in `docs/IMPLEMENTATION_PLAN.md`). Supersedes the Phase 0 design-system proposal and is authoritative over the historical Phase 0 UX flows and SVG mockups wherever they conflict. This baseline does not by itself authorize implementation, dependency installation, backend changes, or asset vendoring beyond separately approved milestones.
**Product surface:** compiler workspace, not a generic dashboard

This package separates **verified facts**, **design decisions**, and **validation gates/open questions**. It retains the approved Milestone 3 scope: monochrome application chrome, accessible workspace shell, lazy Monaco, local drafts, settings/shortcuts, and the mock-only execution slice.

## 1. Design philosophy and visual direction

**Design decision — a monochrome instrument, not a dashboard.**

Kyro is a quiet, precise workbench. The code editor dominates; controls and metadata frame it. Identity comes from typography, a disciplined mineral-neutral palette, asymmetric composition, precise rules, and consistent state treatment—not gradients, glows, rounded cards, or multi-color accents.

- **Color:** neutral mineral greys/greens carry the interface. Hue is reserved for functional status meaning and destructive confirmation, always paired with text and an icon.
- **Surfaces:** flat planes separated by 1px rules and tonal steps. Workspace panes are not floating cards. Rounding is reserved for controls, menus, and dialogs.
- **Composition:** full-viewport asymmetric 12-column desktop grid; editor spans 8 columns, workbench 4 columns. No centered marketing container.
- **Typography:** IBM Plex Sans for UI; JetBrains Mono for code and metadata. No Inter, no serif display type, no italic treatments.
- **Icons:** Solar Linear from D2 Studio Icons, one family throughout, using exact pinned SVG assets and verified attribution.
- **Motion:** short, directional, non-bouncy transitions that explain state or layering only.
- **Mock honesty:** persistent mock-mode disclosure, no terminal simulation, no fabricated output, diagnostics, exit codes, timing, or memory.

## 2. Desktop workspace specification

Reference viewport: **1440 × 900**.

| Region | Specification |
|---|---|
| **Top bar** | 52px high; `bg.surface`; 1px bottom `border.subtle`; 20px side padding. |
| **Brand** | Grid columns 1–2: 20px Solar mark + “Kyro” wordmark, 17/24px 600. |
| **Language selector** | Starts column 3; 32px high; `radius.sm` (4px); `bg.raised`; `border.strong`; `type.control`; language name + `alt-arrow-down-linear` (16px). |
| **Mock badge** | Neutral outlined 24px chip beside language on desktop/tablet: **“Mock only”**. Moves into the status rail below 768px. Never a colored pill. |
| **Settings** | Right-aligned before Run. Icon + “Settings” at ≥1024px; icon-only 36px control with accessible name and tooltip below 1024px. |
| **Run / Stop** | Rightmost primary action; 36px high desktop; min-width 88px. Run uses `play-linear` + “Run”. Active execution replaces it with `stop-linear` + “Stop” in the same position, strong neutral filled style, no confirmation. |
| **Editor pane** | Grid columns 1–8, default **66.7%** of workspace width; minimum 560px. Full-height `bg.surface`; no card radius. 40px pane header shows filename and quiet language label. |
| **Splitter** | 8px hit area centered on a 1px `border.subtle` divider; visible focus; vertical `role="separator"`; keyboard-adjustable. |
| **Workbench** | Grid columns 9–12, default **33.3%**, minimum width 320px. Output/Input tabs. |
| **Status rail** | 28px high; full-width bottom; `bg.inset`; 1px top `border.subtle`; aligns to the same 12-column grid. |
| **Settings dialog** | Max-width 560px; `radius.lg` (8px); 1px `border.strong`; overlay shadow; 24px padding; max-height `calc(100dvh - 32px)` with internal scroll. |
| **Confirm dialog** | Max-width 440px; same radius/border/shadow; used for “Clear local drafts”. |

### Split and resizing

- Default editor/workbench ratio: **8/12 : 4/12 = 66.7% : 33.3%**.
- Clamp editor to **56%–72%** while preserving editor ≥560px and workbench ≥320px.
- Double-click splitter resets to 66.7%. Focused splitter: Left/Right moves 16px; Shift moves 64px; Home/End clamp; Up/Down for stacked tablet splitter.
- Drag and keyboard resize update immediately (0ms); no transition on pane contents.
- Below 1024px, use a stacked vertical layout instead of side-by-side panes.

### Workbench and states

- **Tabs:** Output (default) and Input in a 40px header; active tab has text primary + 2px underline; no pill tabs.
- **Output empty state:** upper-third balance with 24–32px inset, `list-linear` (24px), heading “No code was executed”, and mock-only explanation. No terminal chrome, fake log lines, or fabricated cursors.
- **Input pane:** full-height monospace textarea; 16px padding; JetBrains Mono 14/21px; spellcheck off; placeholder/help copy; mobile input font-size **16px** to avoid browser auto-zoom; stdin memory-only.
- **Loading Monaco:** shell/pane chrome renders immediately; editor region shows static neutral placeholder and “Loading editor…”. No shimmer. If Monaco fails, inline error with Retry; drafts remain untouched.
- **Notices:** at the top of editor/workbench with 16px inset, 1px neutral border, functional status background tint only, icon + text. No colored card borders.
- **Settings dialog sections:** Appearance (System/Light/Dark); Editor (font size, word wrap, tab size); Shortcuts; Local drafts; Credits & licenses.

## 3. Tablet and mobile layout specification

### Tablet: 768–1023px

- 4-column grid, 12px gutter, 16px side inset.
- Top bar remains 52px: brand, language selector, Settings icon, Run/Stop.
- Workspace stacks vertically: editor top default **58%** (min 320px), workbench bottom default **42%** (min 220px), horizontal accessible splitter.
- Output/Input tabs remain in the workbench; no Code tab because the editor is directly above.
- Primary touch controls target 44px.
- Status rail remains 28px; profile/cursor metadata can collapse into workbench metadata.

### Mobile: 320–767px

- 4-column grid, 8px gutter, 12px side inset. Design test viewport is 360px; WCAG reflow must hold at 320px.
- Top bar: brand mark/wordmark, compact language selector, Run/Stop, and a 44px overflow menu (`menu-dots-linear`) for Settings and Shortcuts. Settings opens full-screen below 768px with a 52px header and close control.
- **“Mock only” moves into the status rail** so it stays visible at 360px.
- 44px pane switcher: **Code / Input / Output** with `code-linear`, `keyboard-linear`, `list-linear` + labels. One panel visible; active panel fills space above the status rail.
- No horizontal splitter on mobile. Editor minimum height 240px; code scrolls internally.
- Status rail: min-height 32px; can grow to two lines; execution state and saved/unsaved draft state are never hidden.
- No hover-only controls. Run/Stop stays in the top bar and never covers editor text or the on-screen keyboard.
- Switching tabs preserves Monaco content/undo and draft content.

## 4. Grid and spacing system

- Base unit: **4px**. Spacing: `0, 4, 8, 12, 16, 20, 24, 32, 40, 48px` (`--kyro-space-0`…`--kyro-space-9`).
- Desktop: 12 columns, 12px gutter, 20px outer inset. No centered max-width wrapper.
- Tablet/mobile: 4 columns, 12px/8px gutter, 16px/12px outer inset.
- Editor spans columns **1–8**; workbench **9–12**. Brand occupies columns 1–2; language starts column 3; actions anchor to columns 10–12.
- Status rail alignment: columns 1–4 execution state; 5–8 cursor/language when space allows; 9–12 draft/privacy state and mock profile when a job exists.
- Structural dimensions: top bar **52px**, pane header **40px**, status rail **28px** desktop/tablet and min **32px** mobile, editor gutter target **52px**, editor top padding **12px**, workbench inset **16px**, empty-state inset **24px vertical / 28px horizontal** desktop and 20px mobile.
- Breakpoints: `sm 480`, `md 768`, `lg 1024`, `xl 1280`. Validate at 320, 360, 768, 1024, 1280 and 1440px.

## 5. Color tokens and contrast

All text tokens are opaque; no text contrast relies on opacity.

### Core semantic tokens

| Token | Light | Dark | Use |
|---|---|---|---|
| `--kyro-bg-canvas` | `#ECEFEA` | `#0D1110` | App background |
| `--kyro-bg-surface` | `#F8F9F7` | `#141918` | Editor, top bar, panes |
| `--kyro-bg-raised` | `#FFFFFF` | `#1C2421` | Controls, selected rows |
| `--kyro-bg-inset` | `#E7ECE8` | `#101514` | Status rail, inset panels |
| `--kyro-bg-overlay` | `#FCFDFB` | `#1A211E` | Menus, dialogs |
| `--kyro-bg-hover` | `#E3E9E5` | `#1F2925` | Hover |
| `--kyro-bg-active` | `#D8E0DB` | `#26332E` | Pressed/active |
| `--kyro-bg-disabled` | `#E1E6E2` | `#222A27` | Disabled controls |
| `--kyro-text-primary` | `#151A18` | `#EDF2EF` | Primary copy |
| `--kyro-text-secondary` | `#4E5955` | `#B5C0BA` | Supporting copy |
| `--kyro-text-muted` | `#5E6A65` | `#93A09A` | Metadata, placeholder |
| `--kyro-text-disabled` | `#59645F` | `#7D8983` | Disabled text |
| `--kyro-border-subtle` | `#CFD7D1` | `#2A3530` | Structural rules |
| `--kyro-border-strong` | `#7A8781` | `#63716B` | Control boundaries |
| `--kyro-border-disabled` | `#C3CCC6` | `#39443F` | Disabled boundary |
| `--kyro-focus-ring` | `#0E1714` | `#F2F7F4` | 2px focus outline |
| `--kyro-selection-bg` | `#C7D5CE` | `#34423D` | Selection |
| `--kyro-selection-text` | `#101613` | `#F2F6F3` | Selected text |
| `--kyro-action-primary-bg` | `#1B2521` | `#E7EFEA` | Primary action |
| `--kyro-action-primary-hover` | `#2B3933` | `#F4F8F5` | Primary hover |
| `--kyro-action-primary-pressed` | `#0F1714` | `#CBD6D0` | Primary pressed |
| `--kyro-action-primary-text` | `#F6F8F6` | `#101613` | Primary label/icon |
| `--kyro-action-danger-bg` | `#8C2424` | `#E19A9A` | Destructive confirmation |
| `--kyro-action-danger-hover` | `#762020` | `#F0B0B0` | Destructive hover |
| `--kyro-action-danger-pressed` | `#5E1919` | `#C98484` | Destructive pressed |
| `--kyro-action-danger-text` | `#FCF8F8` | `#240B0B` | Destructive label |
| `--kyro-scrim` | `rgba(11,16,14,0.40)` | `rgba(0,0,0,0.62)` | Modal backdrop |
| `--kyro-shadow-overlay` | `0 12px 32px rgba(11,16,14,0.16), 0 2px 6px rgba(11,16,14,0.10)` | `0 16px 40px rgba(0,0,0,0.45), 0 2px 8px rgba(0,0,0,0.30)` | Dialogs/menus only |

### Functional status tokens

| Status | Light fg / bg | Dark fg / bg |
|---|---|---|
| Success | `#175C3B` / `#E4F0E9` | `#8DD8B0` / `#16251E` |
| Warning | `#6B4A0E` / `#F6ECD5` | `#E7C27A` / `#2A2115` |
| Danger/error | `#8C2424` / `#F7E3E1` | `#F29A9A` / `#2D1919` |
| Information | `#1F4E78` / `#E3EDF6` | `#A9C7E8` / `#182331` |

Status is always icon + wording, never hue alone. Status fills may appear inside callouts with neutral borders; never use colored card borders. Secondary/ghost buttons use transparent/surface backgrounds, `text-primary`, `border-strong`, hover `bg-hover`, pressed `bg-active`.

### Monaco theme tokens — provisional pending readability gate

These monochrome values are the starting Monaco token proposal. **Final Monaco syntax tokens require the mandatory readability validation in §11 before approval.**

| Token | Light | Dark |
|---|---|---|
| `--kyro-editor-bg` | `#F8F9F7` | `#141918` |
| `--kyro-editor-gutter-bg` | `#F1F4F1` | `#101514` |
| `--kyro-editor-gutter-text` | `#5A6761` | `#87948E` |
| `--kyro-editor-line-highlight` | `#EDF1EE` | `#1A2220` |
| `--kyro-editor-line-highlight-border` | `#D3DDD7` | `#2B3632` |
| `--kyro-editor-text` | `#18201C` | `#E3EBE7` |
| `--kyro-editor-keyword` | `#0B120F` | `#F4F8F6` |
| `--kyro-editor-string` | `#3E4A45` | `#BCC8C2` |
| `--kyro-editor-number` | `#2A3732` | `#D4DED8` |
| `--kyro-editor-comment` | `#4E5A54` | `#A6B2AC` |
| `--kyro-editor-type` | `#1F2C27` | `#CFDAD4` |
| `--kyro-editor-function` | `#242F2B` | `#E6EEEA` |
| `--kyro-editor-operator` | `#4A5651` | `#B5C0BA` |
| `--kyro-editor-punctuation` | `#3F4B46` | `#A9B5AF` |
| `--kyro-editor-invalid` | `#8C2424` | `#F29A9A` |
| `--kyro-editor-selection` | `#C7D5CE` | `#34423D` |
| `--kyro-editor-selection-text` | `#101613` | `#F2F6F3` |
| `--kyro-editor-cursor` | `#101613` | `#F2F6F3` |
| `--kyro-editor-indent-guide` | `#CFD9D3` | `#2D3934` |
| `--kyro-editor-whitespace` | `#C3CEC8` | `#3A4741` |
| `--kyro-editor-find-match` | `#D6E0DA` | `#2F4038` |
| `--kyro-editor-find-match-active` | `#BED0C8` | `#3D554A` |
| `--kyro-editor-bracket-match` | `#7A8781` | `#9AA9A2` |
| `--kyro-editor-scrollbar` | `#B7C3BD` | `#3A4741` |
| `--kyro-editor-scrollbar-hover` | `#8E9C96` | `#56655E` |

## 6. Reproducible contrast verification

Contrast is a regression-tested property, not a one-time manual claim.

### Required calculation and thresholds

- Every check uses the WCAG 2.2 relative-luminance formula on the actual token values (`#RRGGBB`, not screenshots and not approximate composited colors).
- Text tokens: **≥4.5:1** on every background where they can appear. Large/bold titles still meet 4.5:1.
- Non-text control boundaries, focus indicators, selection indicators where needed to identify state: **≥3:1** against adjacent colors.
- Status icon/text: **≥4.5:1** on its status background and on surface; never use hue alone.
- Disabled content: explicit tokens, target **≥3:1** (and current proposal is >4:1); disabled controls must also have an explanatory accessible text when actionability is unclear.
- Monaco syntax classes: **≥4.5:1** on editor background, line highlight, selection background where applicable, and current-line highlight.
- Alpha/opacity is prohibited for producing text color tokens. Focus rings must pass on canvas, surface, raised and inset.

### Representative pass table (computed from the proposed token values)

| Pair | Light | Dark |
|---|---:|---:|
| Primary text on canvas / surface | 15.18 / 16.67 | 16.79 / 15.69 |
| Secondary text on surface | 6.89 | 9.49 |
| Muted text on surface / inset | 5.34 / 4.71 | 6.54 / 6.79 |
| Strong border on surface (≥3:1) | 3.54 | 3.47 |
| Focus ring on surface (≥3:1) | 17.27 | 16.40 |
| Primary action text on bg | 14.76 | 15.65 |
| Danger action text on bg | 8.33 | 8.24 |
| Selection text / selection bg | 12.07 | 9.66 |
| Disabled text / disabled bg | 4.87 | 4.04 |
| Status success/warning/danger/info on status bg | 6.82 / 6.85 / 7.12 / 7.32 | 9.55 / 9.34 / 7.80 / 9.08 |
| Editor comment minimum across editor bg / line highlight / selection | 4.75 | 4.81 |
| Editor gutter text on gutter bg | 5.34 | 5.84 |

### Monaco syntax contrast audit

Every syntax token below is calculated against all applicable backgrounds: editor background, current-line highlight, and selection background. All pairs must meet ≥4.5:1.

| Monaco token | Light editor bg | Light line highlight | Light selection | Dark editor bg | Dark line highlight | Dark selection |
|---|---:|---:|---:|---:|---:|---:|
| `--kyro-editor-text` | 15.75 | 14.59 | 10.96 | 14.64 | 13.38 | 8.68 |
| `--kyro-editor-keyword` | 17.95 | 16.63 | 12.49 | 16.59 | 15.15 | 9.84 |
| `--kyro-editor-string` | 8.76 | 8.11 | 6.10 | 10.30 | 9.41 | 6.11 |
| `--kyro-editor-number` | 11.76 | 10.89 | 8.18 | 12.89 | 11.78 | 7.65 |
| `--kyro-editor-comment` | 6.82 | 6.32 | 4.75 | 8.11 | 7.41 | 4.81 |
| `--kyro-editor-type` | 13.73 | 12.72 | 9.56 | 12.38 | 11.31 | 7.34 |
| `--kyro-editor-function` | 13.11 | 12.14 | 9.12 | 15.04 | 13.75 | 8.92 |
| `--kyro-editor-operator` | 7.25 | 6.72 | 5.05 | 9.49 | 8.67 | 5.63 |
| `--kyro-editor-punctuation` | 8.62 | 7.99 | 6.00 | 8.39 | 7.67 | 4.98 |
| `--kyro-editor-invalid` | 8.31 | 7.70 | 5.78 | 8.35 | 7.63 | 4.95 |

Backgrounds used: light `#F8F9F7` / `#EDF1EE` / `#C7D5CE`; dark `#141918` / `#1A2220` / `#34423D`. Selection text (`#101613` light, `#F2F6F3` dark) on selection background is 12.07:1 / 9.66:1.

### Automated regression requirement

Before visual implementation is accepted, a token-contrast test must read the single source of truth for theme tokens (not duplicate hand-maintained values), compute all required text/non-text pairs, and fail on any threshold breach with pair names and ratios. It must cover both themes, focus, status, disabled states, selection, and Monaco syntax tokens. Tests must be part of the normal frontend verification command, not an optional script. Automated tests supplement—not replace—the visual/accessibility readability review in §11.

## 7. Typography and licensing

**Design decision — IBM Plex Sans for UI; JetBrains Mono for code/metadata.**

| Role | Family | Size / line-height | Weight | Tracking |
|---|---|---|---:|---:|
| Dialog title | IBM Plex Sans | 20 / 28px | 600 | −0.01em |
| Panel title | IBM Plex Sans | 16 / 24px | 600 | −0.005em |
| Body | IBM Plex Sans | 14 / 20px | 400 | 0 |
| Body strong | IBM Plex Sans | 14 / 20px | 500 | 0 |
| Control/button | IBM Plex Sans | 13 / 18px | 500 | 0 |
| Compact copy | IBM Plex Sans | 12 / 16px | 400 | 0 |
| Label | IBM Plex Sans | 12 / 16px | 500 | 0 |
| Editor | JetBrains Mono | 14 / 21px default; 12–20px user adjustable | 400 | 0 |
| Code metadata/metrics | JetBrains Mono | 12 / 18px | 400 | 0 |

- Fallbacks: UI `"IBM Plex Sans", ui-sans-serif, system-ui, -apple-system, "Segoe UI", sans-serif`; code `"JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, monospace`.
- No italic fonts, no serif display treatments, no uppercase eyebrow labels, no UI text below 12px.
- Controls/buttons/tabs/status labels use `white-space: nowrap`; flexible containers use `min-width: 0`; filenames, IDs and profiles truncate with ellipsis and a full accessible name/tooltip. Body/errors wrap normally; request IDs use `overflow-wrap: anywhere`.
- Code wraps only when Word wrap is enabled; otherwise scrolls inside the editor.

### Verified licenses and requirements

| Asset | Authoritative source | License and requirements |
|---|---|---|
| IBM Plex Sans | https://github.com/IBM/plex | SIL OFL 1.1: https://github.com/IBM/plex/blob/master/LICENSE.txt. Header: `Copyright © 2017 IBM Corp. with Reserved Font Name "Plex"`. Self-hosting/redistribution is allowed with the copyright and OFL notice; fonts may not be sold by themselves. **Reserved Font Name restriction:** modified versions/subset builds must not use the reserved name “Plex” without written permission. Do not assume arbitrary modification or subsetting under the original name is permitted. |
| JetBrains Mono | https://github.com/JetBrains/JetBrainsMono | SIL OFL 1.1: https://github.com/JetBrains/JetBrainsMono/blob/master/OFL.txt. Header: `Copyright 2020 The JetBrains Mono Project Authors`. Self-host/redistribute with copyright and OFL notice; fonts may not be sold by themselves. Keep the exact distributed files unless a reviewed modification plan satisfies OFL terms. |

**Vendoring gate:** before any font asset is vendored, record the exact official release/tag, exact WOFF2 filenames, SHA-256 checksums, and the accompanying `OFL.txt`/copyright notice. Vendor unmodified official files only. Subsetting or renaming requires explicit license review; do not create a subset under IBM’s reserved name. No font package dependency is proposed.

## 8. Iconography: exact Solar assets and licensing

**Design decision — retain Solar Linear from D2 Studio Icons as the preferred family, using pinned SVG assets from `@icons-d2/svg@0.1.0`.**

### Verified source and modification distinction

- Original artwork: **Solar** by **480 Design** — https://www.figma.com/community/file/1166831539721848736 — licensed **CC BY 4.0**: https://creativecommons.org/licenses/by/4.0/.
- D2 Studio license page: https://icons.d2studio.dev/docs/license.
- Exact asset package verified from jsDelivr at `https://cdn.jsdelivr.net/npm/@icons-d2/svg@0.1.0/svg/<name>.svg`.
- Exact package license evidence: `https://cdn.jsdelivr.net/npm/@icons-d2/svg@0.1.0/LICENSE-ICONS.md` (and the package `LICENSE`, MIT, for code only).
- **Original Solar artwork is not identical to the D2 Studio Linear presentation.** The package’s `LICENSE-ICONS.md` states that its Solar artwork is modified: Linear/line styles are scaled to **92.5% around the center of the 24×24 canvas** (frames that were 20 units wide at stroke center become 18.5; outer edge spans 20 units with 2-unit padding); stroke width stays 1.5; line styles use round joins except specific exceptions; the package converts assets into SVG/platform formats. No Line Dual asset is selected for Kyro. Do not describe Kyro’s icons as unmodified original Solar artwork.
- Asset-specific check of the 24 selected pinned files: all resolve at `@icons-d2/svg@0.1.0`, have `viewBox="0 0 24 24"`, `stroke="currentColor"`, `stroke-width="1.5"`, and no scripts/external references. **23 of the 24 include `stroke-linejoin="round"`; `hourglass-linear.svg` has no `stroke-linejoin` attribute and therefore uses the SVG default join.** Attribution must not claim that every selected asset has round joins.
- Proposed attribution text (final text must be checked against the actual vendored files before approval):
  > Icons: based on Solar by 480 Design (https://www.figma.com/community/file/1166831539721848736), licensed under CC BY 4.0 (https://creativecommons.org/licenses/by/4.0/); modified by icons-d2 (Linear artwork rescaled to 92.5% around the 24×24 canvas center, round caps, round joins where present, and SVG format conversion). Sourced from D2 Studio Icons (https://icons.d2studio.dev/icons), `@icons-d2/svg@0.1.0`. Selected assets are used unmodified by Kyro; no Line Dual assets are used.

**Vendoring requirement:** copy only the exact named SVGs from the pinned package version; do not install an icon package; never mix Solar styles. If files are altered (dimensions removed, attributes normalized, joins added), update the modification statement and re-verify. Keep attribution in third-party notices and an in-app **Credits & licenses** view.

### Selected exact asset inventory

| Purpose | Exact asset name |
|---|---|
| Run | `play-linear.svg` |
| Stop | `stop-linear.svg` |
| Settings | `settings-minimalistic-linear.svg` |
| Overflow/more | `menu-dots-linear.svg` |
| Language dropdown | `alt-arrow-down-linear.svg` |
| Theme: system / light / dark | `monitor-linear.svg` / `sun-linear.svg` / `moon-linear.svg` |
| Code / Input / Output tabs | `code-linear.svg` / `keyboard-linear.svg` / `list-linear.svg` |
| Draft/privacy | `document-text-linear.svg` |
| Clear drafts | `trash-bin-minimalistic-linear.svg` |
| Refresh status | `refresh-linear.svg` |
| Close dialog | `close-linear.svg` |
| Info / warning | `info-circle-linear.svg` / `danger-triangle-linear.svg` |
| Status: idle / queued / processing / stop requested | `minus-circle-linear.svg` / `hourglass-linear.svg` / `refresh-circle-linear.svg` / `stop-circle-linear.svg` |
| Status: mock completed / cancelled | `check-circle-linear.svg` / `close-circle-linear.svg` |
| Privacy shield (settings) | `shield-keyhole-minimalistic-linear.svg` |

- Icon sizes: 16px inline/status, 20px controls/toolbar, 24px empty states. Align to the 24px canvas/grid; do not mix unrelated families or emoji.
- Decorative icons are `aria-hidden`; icon-only controls require an accessible name and tooltip.
- The refresh-circle icon in mock status is static—no spinning/looping that implies real processing.

## 9. Component styling and shadcn strategy

**Design decision — no shadcn/ui or other component library in M3.0.** The approved dependency footprint omits component kits; use small custom React primitives with semantic tokens and accessible platform behavior.

- Buttons: 32px desktop / 44px touch; `radius.sm`; 13/18 500; 1px border; variants primary, secondary, ghost, danger; distinct hover/pressed/focus-visible/disabled/loading states. No pill buttons.
- Inputs/textareas/selects: 32px desktop / 44px touch (mobile text input ≥16px font to avoid auto-zoom); surface bg; 1px strong border; 4px radius; primary text; muted placeholder; danger border + associated message for invalid; visible focus.
- Tabs: 40px header; 44px touch; active 2px underline; content changes immediately.
- Menus/popovers: `bg.overlay`, 1px strong border, 6px radius, 4px padding, 32px rows / 44px touch; arrow navigation; focus-visible.
- Dialogs: 8px radius, strong border, neutral scrim, overlay shadow only; title 20/28; focus trap/restore; Escape dismisses.
- Tooltips: inverse neutral surface with high-contrast text, 1px border, 6px radius; 500ms delay; no arrow ornamentation required.
- Notices/banners: 1px neutral border, 4px radius; status fill only for semantic meaning; icon + text.
- Toasts: nonessential confirmations only; max 360px; bottom-right above status rail; errors stay inline.
- Splitter: 1px visible line, 8px hit area; grip dots only on hover/focus; keyboard focus visible.
- Nested radius rule: inner radius = outer radius − adjacent inset (e.g. 8px dialog + 4px inset → 4px child; 6px menu + 4px padding → 2px item).
- Shadows: only dialogs/menus/popovers with `--kyro-shadow-overlay`; no shadows on workspace/editor/toolbar/notices.
- No gradients, glass, blur, glow, colored card borders, or decorative illustration.

If shadcn/ui is proposed later, it requires separate dependency approval and complete customization: only required generated primitives, no default appearance/theme, all tokens/states/radii mapped to Kyro, unused variants removed, full keyboard/contrast verification.

## 10. Motion and interaction specification

| Token | Value |
|---|---|
| `--motion-duration-0` | `0ms` |
| `--motion-duration-1` | `80ms` |
| `--motion-duration-2` | `120ms` |
| `--motion-duration-3` | `160ms` |
| `--motion-duration-4` | `200ms` |
| `--motion-ease-standard` | `cubic-bezier(0.2, 0, 0, 1)` |
| `--motion-ease-enter` | `cubic-bezier(0, 0, 0.2, 1)` |
| `--motion-ease-exit` | `cubic-bezier(0.4, 0, 1, 1)` |

No bounce, spring, elastic, or overshoot curves.

| Interaction | Duration / easing | Rule |
|---|---|---|
| Hover color/bg/border | 120ms standard | No layout movement |
| Pressed state | 80ms standard | Color/border only; no scale bounce |
| Focus ring | 0ms | Immediate 2px outline + 2px offset |
| Tooltip | 500ms delay; 120ms enter / 80ms exit | Opacity + 2px vertical settle |
| Menu/popover | 160ms enter / 100ms exit | Opacity + translateY(−4px→0) or from trigger edge; no scale |
| Dialog | scrim 160ms fade; panel 200ms enter / 120ms exit | Opacity + translateY(8px→0); no bounce |
| Tabs | 120ms standard | Underline; panel content immediate |
| Theme switch | 0ms | Apply tokens immediately |
| Run/Stop | 0ms label swap; 100ms color | Activation/cancellation never delayed |
| Job status | 0ms | Icon/text swap immediately; no looping/percentage animation |
| Splitter drag/resize | 0ms | Immediate tracking; active hint 120ms |
| Toast | 160ms enter / 100ms exit | Errors persist; success may auto-dismiss 4–6s |
| Explicit network spinner | 1000ms linear | Only for bootstrap/submission requests; never for mock job status |
| Monaco loading | 0ms static skeleton | No shimmer |

**Mock honesty:** `mock_processing` is static (no spinner, progress bar, or typing animation) and never implies compilation or execution. **Reduced motion:** remove nonessential transforms/opacity transitions; static “Working…” replaces spinners; disable Monaco cursor blink/smooth scrolling; preserve focus rings and live announcements.

## 11. Monaco editor experience and syntax-readability gate

### Editor behavior

- Lazy-loaded Monaco; editor min 560px wide × 360px high desktop, min height 240px mobile.
- Editor surface/gutter/line highlight/indent guides/bracket matching on; minimap off; glyph margin/code lens/inlay hints/language-server diagnostics off (not implemented).
- Default word wrap off; tab size 4 (2/4/8 setting); JetBrains Mono 14/21px default, 12–20px setting; font ligatures off; smooth scrolling off; reduced motion disables cursor blink.
- 40px editor header shows filename + language; aria-label names file/language; Monaco’s built-in screen-reader accessibility support stays enabled. Do not override editor keyboard handling with global shortcuts.
- One model and draft per language ID; switching preserves content, undo history, and view state in the open page.
- Language mapping:

| API ID | Model file | Display |
|---|---|---|
| `c` | `main.c` | C |
| `cpp` | `main.cpp` | C++ |
| `python` | `main.py` | Python |
| `java` | `Main.java` | Java |
| `rust` | `main.rs` | Rust |
| `javascript` | `main.js` | JavaScript |

Templates are original minimal starter programs; no toolchain versions, dependencies, package downloads, formatting, or LSP behavior.

### Mandatory monochrome syntax-readability gate

**Application chrome remains monochrome. Final Monaco theme tokens are not approved until this gate passes and the owner records the result.**

1. Render the six representative samples below in both light and dark themes at 100% and 200% zoom, in the actual Monaco build with the proposed font/token settings.
2. Evaluate—at minimum—keyword, string, comment, number, function, type, operator/punctuation, selection, line highlight, and invalid/error decoration. Include find/bracket matching and gutter/normal text.
3. Reviewers must locate each category quickly and distinguish adjacent categories in context without relying on hue alone. Errors must remain visible without color-only signaling (underline/squiggle + accessible diagnostics/status).
4. Record the result as a pass/fail matrix per language/theme, with notes on ambiguity and resolution; screenshots alone are not sufficient evidence of readability.
5. If monochrome differentiation fails, **only Monaco token foregrounds may use carefully controlled semantic syntax hues**; application chrome stays monochrome. At most four syntax hue families may be introduced (keyword, string, number/constant, type/function; error uses the existing danger role), must pass ≥4.5:1 on every editor background (including line highlight and selection), and require owner approval of the adjusted Monaco tokens. Do not weaken contrast for minimalism.
6. If monochrome passes, keep the neutral tokens above. Any change to final tokens requires re-running the gate and contrast tests.

**Representative samples**

```c
// C: types, function, number, string, operator
#include <stdio.h>

typedef struct Point { int x; int y; } Point;

int distance_squared(Point p) {
    int scale = 2;
    return (p.x * p.x) + (p.y * p.y) - scale * 10;
}

int main(void) {
    Point p = { 3, 4 };
    printf("distance=%d\n", distance_squared(p));
    return 0;
}
```

```cpp
// C++: class, type, function, string, number, operator
#include <iostream>
#include <string>

class Counter {
public:
    explicit Counter(int start) : value_(start) {}
    int next() { return ++value_; }
private:
    int value_;
};

int main() {
    Counter c{ 40 };
    std::string label = "count";
    std::cout << label << ": " << c.next() << '\n';
    return 0;
}
```

```python
# Python: annotations, function, string, number, operator
from dataclasses import dataclass

@dataclass
class Point:
    x: int
    y: int

def distance_squared(p: Point) -> int:
    scale = 2
    label = "distance"
    return (p.x ** 2) + (p.y ** 2) - scale * 10
```

```java
// Java: class, type, method, string, number, operator
public class Main {
    record Point(int x, int y) {}

    static int distanceSquared(Point p) {
        int scale = 2;
        return (p.x() * p.x()) + (p.y() * p.y()) - scale * 10;
    }

    public static void main(String[] args) {
        Point p = new Point(3, 4);
        String label = "distance";
        System.out.printf("%s=%d%n", label, distanceSquared(p));
    }
}
```

```rust
// Rust: struct, type, function, string, number, operator
struct Point { x: i32, y: i32 }

fn distance_squared(p: &Point) -> i32 {
    let scale: i32 = 2;
    let label = "distance";
    println!("{label}={}", (p.x * p.x) + (p.y * p.y) - scale * 10);
    (p.x * p.x) + (p.y * p.y) - scale * 10
}

fn main() {
    let p = Point { x: 3, y: 4 };
    println!("{}", distance_squared(&p));
}
```

```javascript
// JavaScript: function, class, template string, number, operator
class Point {
  constructor(x, y) {
    this.x = x;
    this.y = y;
  }
}

function distanceSquared(p) {
  const scale = 2;
  return (p.x * p.x) + (p.y * p.y) - scale * 10;
}

const label = `distance`;
const p = new Point(3, 4);
console.log(`${label}=${distanceSquared(p)}`);
```

Also test an error fixture per language with an intentional parse error and diagnostic underline/focus; selection spans each category and mixed tokens.

### Keyboard shortcuts

| Shortcut | Behavior |
|---|---|
| `Ctrl/Cmd+Enter` | Run the active draft when no run is active and session coordination is available. **Scoped to workspace chrome when focus is outside Monaco.** |
| `Ctrl/Cmd+Shift+Enter` | Dedicated Stop shortcut for an active job. **Scoped to workspace chrome when focus is outside Monaco.** |
| `Ctrl/Cmd+S` | Flush local draft save; prevent browser Save Page; announce result |
| `Escape` | Conventional dialog/menu dismissal and editor behavior only. **Never stops an execution.** |
| Splitter keys | Arrow keys move by 16px; Shift moves 64px; Home/End clamp |
| Dialog/menu keys | Standard activation, arrow navigation, focus trap/restore, Escape dismissal |

**Monaco conflict rule:** Monaco’s native editing bindings include `Ctrl/Cmd+Enter` (Insert Line Below) and `Ctrl/Cmd+Shift+Enter` (Insert Line Above) in VS Code-derived defaults. Kyro must not override those inside the text editor. Run/Stop shortcuts are therefore handled only when focus is outside Monaco; inside the editor, use the always-visible Run/Stop buttons (or move focus to workspace chrome). The shortcut dialog must document this scope. Any future in-editor Run/Stop accelerator requires a separate conflict review; Escape must remain available to Monaco/dialogs.

## 12. Status rail and mock-only presentation

- Desktop: execution status in columns 1–4; cursor/language in 5–8; draft status + mock profile in 9–12. 12/16px text, 16px icons, 28px rail, 1px separators.
- On polling failure, keep the last confirmed state and show separate “Unable to refresh status”; never guess or replace status.
- Mock-only disclosure: top-bar **“Mock only”** chip ≥768px; moves to status rail below 768px; Output empty state repeats full explanation. Persistently visible, never overflow-hidden.

| API/local state | Icon | Label | Tone | Announcement |
|---|---|---|---|---|
| Idle | `minus-circle-linear` | Ready | Neutral | — |
| Submitting request | `refresh-linear` | Submitting… | Neutral | “Submitting mock job.” |
| `queued` | `hourglass-linear` | Queued | Neutral/info | “Mock job queued.” |
| `mock_processing` | `refresh-circle-linear` (static) | Mock processing | Info | “Mock job processing. No code is being executed.” |
| `cancel_requested` | `stop-circle-linear` | Stop requested | Warning | “Stop requested for the mock job.” |
| `completed` | `check-circle-linear` | Mock job completed | Success | “Mock job completed. No code was executed.” |
| `cancelled` | `close-circle-linear` | Cancelled | Neutral | “Mock job cancelled.” |
| `infrastructure_failed` | `danger-triangle-linear` | Mock service error | Danger | “Mock service error. The mock job did not complete.” |
| Ambiguous submission | `danger-triangle-linear` | Submission not confirmed | Warning | “Could not confirm whether the mock job was accepted.” |

- Always icon + text; color is secondary. Never say “Compiling,” “Running,” “Passed,” or “Completed program.” Never show fabricated stdout/stderr/diagnostics/exit codes/timings/memory.
- One polite `role="status"` live region for status changes; assertive only for actionable errors. Do not announce every failed poll retry.
- Mobile: min height 32px, wrap to two lines; mock profile details may live in workbench metadata; never hide execution state or draft status.

## 13. Accessibility and responsive acceptance

Target **WCAG 2.2 AA**.

### Required viewports and real-browser validation

| Viewport | Acceptance criteria |
|---|---|
| **320 × 568** | Reflow without horizontal page scrolling; controls reachable; no clipped dialogs; editor/input accessible; status/mock disclosure visible. |
| **360 × 800** | Primary phone layout; header actions + language + Run/Stop/overflow fit; Code/Input/Output tabs usable; no horizontal overflow; status visibly shows mock-only and execution/draft state. |
| **768 × 1024** | Tablet stacked layout; horizontal splitter keyboard-operable; editor and workbench usable; controls do not overlap. |
| **1024 × 768** | Side-by-side layout at minimum desktop split; min pane widths hold; labels/controls do not overlap. |
| **1280 × 800** | Reference compact desktop; full status metadata when space permits; no crowding. |
| **1440 × 900** | Reference desktop composition; 8/4 asymmetric split; visual review against this package. |

Validate in **Chromium, Firefox, and WebKit** via real browser engines (Playwright) plus manual real-device/IME checks:

- **Monaco editing/selection:** click/drag selection, double-click word, shift-click, keyboard selection, copy/paste, undo/redo, find, line numbers, scrolling, and switching languages preserve content/undo/view state at desktop and touch viewports. On touch: tap to place caret, selection handles, copy/paste via OS controls, no lost selection on tab switch/orientation change.
- **IME and on-screen keyboard:** Japanese/Chinese composition (desktop + mobile) completes without interruption from shortcuts, composition is not submitted as a run, no dropped/reordered characters; on-screen keyboard must not obscure the active line, Run/Stop, or required controls; cursor remains visible/scrolled into view; input textarea font ≥16px on iOS to prevent focus zoom; no page horizontal overflow when keyboard opens. Verify on at least one iOS Safari and one Android Chrome real device or equivalent vendor emulator with keyboard.
- **Run/Stop accessibility:** tap/click/keyboard activation, accessible names/roles/states, disabled reasons, focus visibility, no obstruction by keyboard/status rail, status announcements on state changes. Shortcuts work in workspace chrome; native Monaco chords remain untouched inside editor.
- **Disclosure/status visibility:** “Mock only,” execution status, and draft saved/unsaved state remain visible and not overlapped at 320/360/768/1024/1440; no horizontal overflow.
- **Keyboard/screen reader:** full tab order, focus ring visible, dialog focus trap/restore, splitter arrows, menu/tab navigation, editor entry/exit, live-region announcements; manual screen-reader smoke (e.g., VoiceOver/Safari or NVDA/Chromium) plus automated axe checks. Automated accessibility checks do not replace manual review.

**Evidence requirement:** a responsive screenshot is not sufficient evidence of usable mobile editing. Record browser/device, test steps, pass/fail, defects, and fixes for editing, selection, IME, keyboard, Run/Stop, disclosure, overflow, keyboard-only, and screen-reader behavior.

### Accessibility checklist

- [ ] Text contrast ≥4.5:1; control boundaries/focus/status non-text indicators ≥3:1; no alpha text.
- [ ] 200% text resize and 320px reflow without page-level horizontal scroll.
- [ ] Full keyboard operation for header, language, tabs, editor entry/exit, Run/Stop, splitter, dialogs, menus, settings, clear-drafts.
- [ ] Visible focus with 2px ring + 2px offset; never obscured.
- [ ] Accessible names for icon-only controls and Monaco region; not tooltip-only.
- [ ] Status announcements are polite/atomic by default; actionable errors alert; no noisy poll spam.
- [ ] Touch targets 44px primary mobile/tablet; ≥24px minimum everywhere.
- [ ] Reduced motion disables transforms/spinners/Monaco blink/smooth scrolling.
- [ ] Forms/settings labels, validation associations, focus management, preserved content on error.
- [ ] Clear local drafts confirmation explains all-tab effect; no silent loss.
- [ ] Mock-only messaging visible and truthful; no fabricated execution data.
- [ ] Status conveyed by icon + text, never hue alone.
- [ ] Forced-colors/high-contrast behavior verified.

## 14. Privacy and user-facing copy

| Location | Copy |
|---|---|
| Header/status badge | **Mock only** |
| Output empty heading | **No code was executed** |
| Output empty body | “Running creates a mock job and shows its status. Kyro does not compile or run your code in this preview, so output, diagnostics, exit codes, timing, and memory are not available.” |
| Input help | “Standard input is sent with the next run. It stays in memory only and is not saved in drafts.” |
| Draft saved / unsaved | “Saved in this browser” / “Not saved in this browser” |
| Storage full | “Browser storage is full. Your draft is not being saved.” |
| Restore failure | “A saved draft couldn’t be restored. Kyro started from the language template.” |
| Newer schema | “This saved draft was created by a newer version of Kyro and can’t be opened here.” |
| Cleared elsewhere | “Local drafts were cleared in another tab. Your current text is not being saved. Copy it before reloading.” |
| Session unavailable | “Running is unavailable because this browser can’t safely coordinate a session across tabs. Editing and drafts still work.” |
| Ambiguous submission | “Kyro couldn’t confirm whether the mock job was accepted. Retry reuses the same submission and won’t create a second job for this attempt.” |
| Settings — Local drafts | “Source drafts are stored unencrypted in this browser profile. They are not synchronized across browsers or devices, and Kyro has no cloud copy. Clearing this site’s data in your browser also removes them.” |
| Settings — run note | “Running sends your source and standard input to the Kyro API for validation and request fingerprinting, then discards them.” |
| Settings action | **Clear local drafts** |
| Confirmation title/body | **Clear local drafts?** — “This deletes saved drafts for all languages in this browser. This tab resets to the starter templates. Other open Kyro tabs keep their current text but stop saving it.” |
| Confirmation buttons | **Cancel** / **Clear local drafts** |
| Credits link | **Credits & licenses** (fonts, Solar/icons-d2 attribution, license notices) |

Never say “compiled,” “ran,” “passed,” or “succeeded” for a mock job. “Completed” is only used as “Mock job completed.”

## 15. Owner approval, defined validation requirements, and validation status

### Owner-approved design decisions (approved at commit `a539971`)

M3.0 — Design and Licensing Baseline was approved by the owner at commit `a539971` (approval recorded in `docs/IMPLEMENTATION_PLAN.md`). The following are owner-approved design decisions:

- **Visual direction and tokens:** monochrome mineral palette, functional status hues, light/dark tables, 2px focus ring, surface/shadow policy.
- **Typography and font licensing requirements:** IBM Plex Sans + JetBrains Mono, OFL 1.1 notices, IBM Reserved Font Name “Plex” restriction, and unmodified official release files/checksums before vendoring.
- **Icon assets and attribution requirements:** Solar Linear via `@icons-d2/svg@0.1.0`; exact 24-asset inventory; distinction between original Solar and icons-d2 modification; attribution including the `hourglass-linear.svg` exception; no icon package dependency.
- **Syntax-readability protocol:** monochrome syntax default, six-language representative samples, and final Monaco token review after the readability gate (controlled semantic syntax hues inside Monaco only if needed, still ≥4.5:1).
- **Layout deviations:** 8/4 desktop split, 28px status rail, flat workspace planes, settings dialog, mobile single-panel tabs, 320px reflow support.
- **Mock/status language:** “Mock only,” “Mock job completed,” “No code was executed,” and status announcements.
- **Draft privacy UX:** disclosures, status labels, clear-drafts confirmation, and all-tab behavior.
- **No component library:** custom primitives; no shadcn/ui in M3.
- **Responsive/real-browser acceptance requirements:** mandatory 320/360/768/1024/1440 validation and real-device IME/on-screen-keyboard evidence.
- **Contrast regression requirement:** automated token-contrast test from actual token values as a required check.

### Defined mandatory validation requirements (not evidence of completion)

The approved baseline defines these mandatory validation requirements. Approval of a requirement is not evidence that its validation gate has been passed:

- **Font verification and vendoring:** exact font release files, WOFF2 files, checksums, and OFL/Reserved Font Name notices must be verified and recorded before vendoring.
- **Icon verification and vendoring:** exact 24 Solar SVG files, checksums, and final in-app/repository attribution wording must be verified and vendored, including the `hourglass-linear.svg` join exception.
- **Automated contrast regression:** a token-contrast test must read actual token values and pass for both themes, including text, non-text, focus, status, disabled, selection, and provisional Monaco syntax pairs.
- **Monaco readability:** the six-language Monaco monochrome syntax-readability gate must be completed and reviewed; final Monaco syntax tokens may be locked only after that review.
- **Responsive and accessibility validation:** real-browser responsive, mobile-editing, IME, on-screen-keyboard, keyboard, and screen-reader accessibility evidence must be completed at the required viewports.

### Validation gates actually completed

- **None recorded.** No completion evidence for the mandatory validation gates above is recorded in the repository as of this documentation status. Font/icon verification and vendoring, automated contrast regression, the Monaco readability gate, and real-browser/accessibility validation remain incomplete and must not be described as passed until evidence is recorded.

Open items to resolve before final asset/token lock (outstanding requirements, not M3.0 approval blockers): exact font release files and checksums; final per-asset attribution wording after vendoring; whether monochrome syntax passes or controlled Monaco hues are required; real-device mobile Monaco/IME usability (M3.3 risk); font fallback metrics for non-Latin source text.

**Authorization boundary:** This package is the approved design/licensing baseline only. It does not by itself authorize M3.2 or later implementation, additional dependency installation, backend/database changes, or asset vendoring beyond the approved baseline. M3.1 was separately authorized at `f0419df` and completed at `66d1312`; M3.2 remains unauthorized.