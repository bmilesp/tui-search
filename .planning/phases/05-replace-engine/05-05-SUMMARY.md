---
phase: 05-replace-engine
plan: 05
subsystem: replace-ux
tags: [go, bubbletea, mouse, focus-routing, single-line-results, lipgloss, tdd, verification-feedback]

# Dependency graph
requires:
  - phase: 05-replace-engine
    plan: 02
    provides: "replace field (SubReplace FSM, ToggleReplace/ReplaceOpen), inline [old][new] diff (SetDiff/HasDiff/MatchPaths/renderInlineDiff), scheduleDerive debounce, r-toggle (replaced here)"
  - phase: 05-replace-engine
    plan: 03
    provides: "modalKind confirm overlay + ApplyBatch wiring (the flow this plan finally makes manually usable), x/X exclude bindings"
  - phase: 02-search-core
    provides: "handleKey routing core, inTextField predicate, Focus FSM (FocusSearchBar/Results/Preview), [/] split-resize (WidenLeft/NarrowLeft), renderRow + HighlightLine cell machinery"
  - phase: 01-foundation
    provides: "computeLayout pure geometry, Gutter/GutterMatchLine themed styles, MouseModeCellMotion in View"
provides:
  - "D-15 focus-based key routing: a focused text input captures EVERY printable key (r/x/u/[/]/X are literal); bare-letter action hotkeys fire ONLY off-input (results/preview focus) — the fix for the stolen-r bug"
  - "D-01 (final): the replace row is ALWAYS visible, part of the sub-focus cycle, with NO toggle (replaceOpen removed); an empty replacement shows plain search results (D-18)"
  - "D-16 native mouse (internal/app/mouse.go): paneAt pure geometry hit-test, MouseClickMsg click-to-focus, MouseWheelMsg results scroll — Bubble Tea v2 native, no bubblezone"
  - "D-17 single-line line-numbered results: one row per match, Gutter line-number prefix, no-wrap ellipsis, match-centered context window fixed at 75% of pane width; inline diff composes with the window"
  - "Verification fixes: file-header lighter themed background (D-19), empty-replacement-shows-plain-results (D-18), scroll clamp, [/] restored to split-resize, layout/height + border-alignment + sub-focus-order corrections"
affects: [05-06-folders-scope]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "D-15 governing rule: when inTextField(m.focus), handleKey forwards ALL printable keys to the sub-focused field; only non-printable chords (ctrl+c, tab/shift+tab, esc, modal chords) are recognized before the field — every bare letter and bracket is data, never a command"
    - "Pure mouse hit-test: paneAt(x,y,w,h,leftPct,replaceOpen) reuses computeLayout to map a cell to a mouseZone enum; table-tested with NO tea model (mirrors computeLayout purity)"
    - "Native Bubble Tea v2 mouse: Update routes tea.MouseClickMsg / tea.MouseWheelMsg to handleMouse; left-click sets focus, wheel scrolls results — no bubblezone (native hit-testing sufficient)"
    - "Match-centered window: windowAroundMatch(line, firstSpanStart, width) returns the visible substring + leading-ellipsis flag, shared by both renderInlineDiff and the HighlightLine branch, applied to the COMPOSED ansi-styled string so SGR escapes survive"
    - "Iterative verification-feedback loop: a feat/refactor lands the decision, then a series of fix() commits fold in human verification notes (height pinning, border alignment, scroll clamp, prompt removal) without reopening the plan"

key-files:
  created:
    - internal/app/mouse.go
    - internal/app/mouse_test.go
    - internal/app/routing_test.go
    - internal/panes/results_context_test.go
  modified:
    - internal/app/app.go
    - internal/app/keys.go
    - internal/panes/results.go

key-decisions:
  - "D-15 is the governing routing rule: inTextField → all printable keys forward to the field; the InputCaptures test asserts r/x/X/[/]/u are literal with NO side effect (no modal, no diff clear, no split change) — the regression guard for the original bare-r collision"
  - "D-01 evolved TWICE during this plan: (1) bare-r reveal removed in favor of Tab/Ctrl+H reveal (commit ea82388), then (2) per verification feedback the replace row was made ALWAYS visible with NO toggle at all — replaceOpen state and the skip-when-closed FSM removed, the row is permanently in the sub-focus cycle (commit 9f4f55c). Ctrl+H reveal is therefore vestigial after the final amendment"
  - "D-17 amended during this plan: [/] do NOT control context width — they REVERT to Phase 2 pane-split resize (the temporary shift+left/shift+right rebind from Task 1 was undone in 2d482bd); context width is FIXED, not user-adjustable, at 75% of the results pane (25% narrower than the pane, a5af1e2) — safe per D-15 since [/] only fire off-input"
  - "D-16 mouse is native Bubble Tea v2 only — paneAt is a pure table-tested geometry helper; mouse only moves focus / reveals / scrolls and NEVER opens a modal or fires apply (no destructive path added). Wheel step chosen at 3 lines"
  - "D-18: an empty replace field shows the existing search matches as plain rows (no diff, no delete-edits) — an empty replacement is NOT 'replace with empty string' (372f71c); opening replace over a query renders current matches immediately"
  - "D-19: file path/name header rows get a lighter themed background derived from the active theme (no raw hex, SC-5) to separate file groups from their per-line rows (9d91b4b)"
  - "Layout/render corrections from verification: pin the search-bar height + clamp the body so the menu bar always fits (19b5e46), render the bordered box at content+border so panes align (35d1133), order sub-focus top-to-bottom as rendered (9471b93), clamp results scroll so the list never falls off-screen (7c3e7bd), remove the redundant 'replace:' left-prompt (d3964b9)"

patterns-established:
  - "Pattern: a single inTextField gate at the top of handleKey makes every printable key data inside a field — the one place input-vs-command is decided"
  - "Pattern: pure geometry hit-testing (paneAt) separated from the stateful mouse handler so coordinate→zone mapping is table-tested without a model"
  - "Pattern: shared windowAroundMatch helper keeps the match visible identically across the plain-highlight and inline-diff render branches"

requirements-completed: [RPL-01, RPL-02, RPL-03]

# Metrics
duration: ~iterative (initial slice + verification-feedback fixes)
completed: 2026-06-25
---

# Phase 5 Plan 05: Focus Routing + Mouse + Single-Line Results Summary

**The slice that made the replace flow actually usable: a single `inTextField` gate makes a focused text input capture EVERY printable key (typing `r`/`x`/`[`/`]` is literal — the fix for the stolen-`r` bug, D-15); the replace row became always-visible with no toggle (D-01 final) and shows plain results until a non-empty replacement is typed (D-18); native Bubble Tea v2 mouse adds click-to-focus and wheel-scroll (D-16); and every result/diff row renders on one line with a line-number gutter, no-wrap ellipsis, and a match-centered context window fixed at 75% of the pane (D-17) — followed by an iterative round of verification-feedback fixes (header background, scroll clamp, border alignment, layout/height, `[`/`]` restored to split-resize).**

## Performance

- **Tasks:** 4 planned (3 TDD RED→GREEN + 1 blocking human-verify); the checkpoint surfaced a batch of verification fixes folded in as follow-up `fix`/`feat`/`refactor` commits.
- **Files modified:** 7 (4 created, 3 modified).

## Accomplishments

- **D-15 focus-based routing (the unblocking fix):** `handleKey` gained the governing rule — when `inTextField(m.focus)` is true, every printable key (bare letters `r`/`x`/`X`/`u`, brackets `[`/`]`) forwards to the sub-focused textinput; only non-printable structural chords (`ctrl+c`, `tab`/`shift+tab`, `esc`, modal/reveal chords) are recognized first. This permanently fixes the bare-`r` collision that made the 05-02/05-03 replace flow unusable. Hotkeys (`x`/`X` exclude, `[`/`]`) fire only when a non-input pane holds focus (commit `ea82388`, RED `9628e5e`).
- **D-01 final form (always-visible, no toggle):** the plan first removed the bare-`r` reveal in favor of Tab/Ctrl+H (`ea82388`), then — per verification feedback — made the replace row **permanently visible** as a fixed member of the sub-focus cycle (search → replace → include → exclude → toggles), removing `replaceOpen` and the skip-when-closed FSM entirely (commit `9f4f55c`). The redundant `replace:` left-prompt was dropped (`d3964b9`).
- **D-16 native mouse (`internal/app/mouse.go`):** a pure `paneAt(x,y,w,h,leftPct,replaceOpen) mouseZone` geometry helper (reuses `computeLayout`, table-tested with no model) plus `handleMouse` — left `MouseClickMsg` sets focus by zone, `MouseWheelMsg` over results scrolls (3-line step). Wired into the Update switch; no `bubblezone` (native hit-testing sufficient). Mouse only moves focus / scrolls — never opens a modal or fires apply (commit `550a89b`, RED `70a4302`).
- **D-17 single-line results (`internal/panes/results.go`):** every match row renders on ONE line — a `Gutter`-styled line-number prefix, one cell, then windowed content truncated with `ansi.TruncateWc(…, "…")` (no wrap). A `windowAroundMatch` helper centers the window on the first matched span so the `[old][new]`/highlighted span stays visible on long lines, shared by both the inline-diff and HighlightLine branches; the existing zero-gap diff tests stay GREEN (commit `4d34767`, RED `9b60c23`). **Amended (`2d482bd`/`a5af1e2`):** context width is FIXED at 75% of the pane (25% narrower), NOT user-adjustable, and `[`/`]` were reverted from the temporary `shift+left`/`shift+right` rebind back to Phase 2 pane-split resize.
- **Verification-feedback fixes:** file-header lighter themed background (D-19, `9d91b4b`); empty replacement shows plain search results with no delete-edits (D-18, `372f71c`); results scroll clamp so the list never falls off-screen (`7c3e7bd`); pinned search-bar height + body clamp so the menu bar always fits (`19b5e46`); sub-focus follows the rendered top-to-bottom order (`9471b93`); bordered box rendered at content+border so panes align (`35d1133`).

## Task Commits

1. **Task 1: Focus-based routing + Tab/Ctrl+H reveal (D-15 / D-01 amended)** — RED `9628e5e` → GREEN `ea82388`
2. **Task 2: Native mouse — click-focus, click-reveal, wheel scroll (D-16)** — RED `70a4302` → GREEN `550a89b`
3. **Task 3: Single-line results — line number + context window (D-17)** — RED `9b60c23` → GREEN `4d34767`
4. **Task 4: human-verify checkpoint** (now approved) — surfaced the verification-feedback batch:
   - `2d482bd` refactor: fix context width at 25%, restore `[`/`]` split-resize (D-17 amended)
   - `9d91b4b` feat: file-header lighter themed background (D-19)
   - `7c3e7bd` fix: clamp results scroll
   - `372f71c` fix: empty replacement shows plain results (D-18)
   - `19b5e46` fix: pin search-bar height + clamp body (menu bar always fits)
   - `9471b93` fix: sub-focus follows rendered order
   - `35d1133` fix: align pane borders
   - `a5af1e2` fix: context window is 75% of pane width
   - `d3964b9` fix: remove redundant `replace:` left-prompt
   - `9f4f55c` feat: replace field permanently visible (D-01 final amendment)

**Plan metadata:** committed separately (docs: complete plan)

## Files Created/Modified

- `internal/app/app.go` — `inTextField` governing gate in `handleKey`; bare-r reveal removed; replace row made always-visible (replaceOpen removed); `[`/`]` restored to split-resize; `tea.MouseClickMsg`/`tea.MouseWheelMsg` cases delegating to `handleMouse`; layout/height pin + body clamp; empty-replacement-plain-results path.
- `internal/app/keys.go` — bare-`r` `Replace` binding removed; mouse/routing help entries; `[`/`]` split-resize help restored.
- `internal/app/mouse.go` — pure `paneAt` geometry hit-test + `handleMouse` (click-to-focus, wheel scroll, 3-line step).
- `internal/app/mouse_test.go` — ClickFocus / WheelScroll / PaneAtPure table tests.
- `internal/app/routing_test.go` — InputCaptures / HotkeysOnlyOffInput / NoBareR routing tests (the bare-r regression guard).
- `internal/panes/results.go` — line-number `Gutter` prefix on every match row; no-wrap ellipsis; `windowAroundMatch` match-centering shared by diff + highlight branches; context width fixed at 75% of pane; file-header lighter themed background (D-19); scroll clamp.
- `internal/panes/results_context_test.go` — LineNumberPrefix / NoWrapEllipsis / MatchStaysVisible / DiffComposes single-line tests.

## Decisions Made

- **One gate decides input-vs-command:** the single `inTextField` check at the top of `handleKey` is the only place a printable key is classified — every bare letter inside a field is data. This is the structural cure for the stolen-`r` bug and the pattern D-20 (05-06) reapplies inside the folders modal.
- **D-01 settled at "always visible, no toggle":** after two amendments (bare-r → Tab/Ctrl+H reveal → permanently visible), the replace row is a fixed sub-focus stop with no open/close state; an empty field simply shows plain results (D-18). The Ctrl+H reveal chord is vestigial after the final amendment.
- **D-17 context width is fixed, not adjustable:** the user's intended "25%" meant 25% *narrower than* the pane (75% width); `[`/`]` were therefore freed back to their Phase 2 split-resize role rather than driving a context window — safe under D-15 because they only fire off-input.
- **Mouse is non-destructive by construction:** `handleMouse` only moves focus / scrolls; it can never open a modal or fire apply, so a stray click is harmless.

## Deviations from Plan

The plan anticipated a clean 3-task slice plus a checkpoint; the human-verify checkpoint instead produced a **substantial verification-feedback batch** that amended two locked decisions in flight:

- **[D-01 amended again]** the planned Tab/Ctrl+H reveal was superseded by an always-visible replace row (no toggle) — `replaceOpen`/skip-when-closed FSM removed (`9f4f55c`).
- **[D-17 amended]** `[`/`]` were planned to drive a context window; verification reverted them to split-resize and FIXED the context width at 75% of the pane (`2d482bd`/`a5af1e2`).
- **[D-18/D-19 added]** empty-replacement-plain-results and the lighter file-header background were folded in from verification notes.
- **[Layout fixes]** height pinning, border alignment, sub-focus order, and scroll clamping were corrected from the visual review.

All folded in as follow-up commits without reopening the plan; each is a verification-driven correction, not scope creep beyond the D-15/D-16/D-17 mandate (with the documented D-01/D-17 amendments and D-18/D-19 additions ratified in 05-CONTEXT.md).

## Issues Encountered

The original UX (bare-r reveal, user-adjustable `[`/`]` context width) did not survive human verification and was amended to the always-visible / fixed-width model recorded in 05-CONTEXT.md. No blockers — each fix was applied and committed.

## TDD Gate Compliance

- Task 1: RED `9628e5e` → GREEN `ea82388`
- Task 2: RED `70a4302` → GREEN `550a89b`
- Task 3: RED `9b60c23` → GREEN `4d34767`

The verification-feedback batch (Task 4 follow-ups) mixed `fix`/`feat`/`refactor` commits against the already-GREEN suite; the full `go test ./...` remained GREEN after each.

## Threat Model Coverage

- **T-05-10 (hotkey re-enabled during text entry):** mitigated — the D-15 `inTextField` capture rule; `InputCaptures` asserts `r`/`x`/`[`/`]`/`u` are literal with no side effect (the bare-r regression guard).
- **T-05-11 (mouse hit-test mis-maps a click):** mitigated — `paneAt` is a pure table-tested helper; out-of-bounds/help-bar rows return `zoneNone`; mouse never opens a modal or fires apply.
- **T-05-12 (terminal-escape in line content):** mitigated — the windowed/line-numbered render reuses the existing ansi-aware `TruncateWc`/`StyleRunes` discipline on the COMPOSED styled string; no raw control bytes emitted unstyled.
- **T-05-SC (package-manager installs):** n/a — no new third-party package; native Bubble Tea v2 mouse, no bubblezone.

## User Setup Required

None — no new dependencies. Mouse support depends on terminal capabilities (per PROJECT.md constraint), using Bubble Tea v2 native events.

## Next Phase Readiness

- Plan 05-06 reapplies the D-15 focus rule inside the folders modal (D-20 list-vs-input) and adds the per-folder scope selector (D-21) as a new sub-focus stop — the always-visible sub-focus cycle and the focus-routing gate established here are the direct precedent.
- No blockers. Full `go test ./...` and `go build ./...` green; `go vet ./...` clean.

## Self-Check: PASSED

- FOUND: internal/app/mouse.go (paneAt / handleMouse, MouseClickMsg / MouseWheelMsg)
- FOUND: internal/app/mouse_test.go (ClickFocus / WheelScroll / PaneAtPure)
- FOUND: internal/app/routing_test.go (InputCaptures / HotkeysOnlyOffInput / NoBareR)
- FOUND: internal/panes/results_context_test.go (LineNumberPrefix / NoWrapEllipsis / MatchStaysVisible / DiffComposes)
- FOUND: internal/app/app.go (inTextField gate, mouse routing, always-visible replace row)
- FOUND: internal/app/keys.go (bare-r removed, [/] split-resize restored)
- FOUND: internal/panes/results.go (line-number gutter, windowAroundMatch, 75% context, D-19 header bg)
- FOUND: commit 9628e5e, ea82388 (Task 1 D-15/D-01)
- FOUND: commit 70a4302, 550a89b (Task 2 D-16 mouse)
- FOUND: commit 9b60c23, 4d34767 (Task 3 D-17 single-line)
- FOUND: commit 2d482bd, a5af1e2 (D-17 amended — fixed 75% width, [/] split-resize)
- FOUND: commit 9d91b4b (D-19 header bg), 372f71c (D-18 empty-replacement)
- FOUND: commit 7c3e7bd, 19b5e46, 9471b93, 35d1133, d3964b9 (layout/border/scroll fixes)
- FOUND: commit 9f4f55c (D-01 final — replace row always visible)

---
*Phase: 05-replace-engine*
*Completed: 2026-06-25*
