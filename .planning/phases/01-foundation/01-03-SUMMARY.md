---
phase: 01-foundation
plan: 03
subsystem: ui
tags: [bubbletea-v2, app-model, focus-fsm, layout, panes, help-bar, tdd-green]

# Dependency graph
requires:
  - phase: 01-01
    provides: "internal/app Model/computeLayout seam, Wave 0 RED app tests (SC-1/2/3) via teatest/v2, pinned charm.land v2 stack"
  - phase: 01-02
    provides: "theme.Styles (FocusedPane/BlurredPane/Base/HelpBar) + GradientHelpBar(text,width) — injected color source (THM-01/SC-5)"
provides:
  - "Root app.Model: Focus FSM (searchbar→results→preview), WindowSizeMsg fan-out, [ / ] split nudge, q/ctrl+c quit"
  - "Pure computeLayout(w,h,leftPct) → layout struct (pane rects + TooSmall guard), border-accounted, leftPct clamped 20–60%"
  - "keyMap (key.Binding set + ShortHelp/FullHelp) feeding the Bubbles help component"
  - "internal/panes shells: SearchBar (3 textinputs), Results, Preview (viewport) — all styled by injected Styles, no raw hex (SC-5)"
  - "Wired main.go: builds theme.NewStyles(theme.Miami1984()) once, injects into app.New, runs tea.NewProgram"
affects: [01-04 preflight gate (slots in front of tea.NewProgram in main), Phase 2 search (results pane), Phase 3 preview, all later panes plugging into the focus FSM + resize fan-out]

# Tech tracking
tech-stack:
  added:
    - "charm.land/bubbles/v2 v2.1.0 (help, key, textinput, viewport)"
    - "github.com/atotto/clipboard v0.1.4 (transitive of bubbles textinput; go.sum only)"
  patterns:
    - "v2 idiom: View() returns tea.View; AltScreen + MouseModeCellMotion set as View struct fields (never tea.WithAltScreen)"
    - "Pure layout function computeLayout(w,h,leftPct) → struct — fully table-testable, border thickness subtracted once (Pitfall 5)"
    - "Window-size fan-out: root owns dimensions, computes split, pushes inner sizes to child panes via SetWidth/SetHeight"
    - "Focus = border color only: panes select FocusedPane/BlurredPane by a focused bool; no content dimming (D-08/D-09)"
    - "Gradient confined to help bar: plain Bubbles help text painted per-rune by GradientHelpBar (D-07/D-10)"

key-files:
  created:
    - internal/app/layout.go
    - internal/app/keys.go
    - internal/panes/searchbar.go
    - internal/panes/results.go
    - internal/panes/preview.go
  modified:
    - internal/app/app.go
    - internal/app/app_test.go
    - main.go
    - go.mod
    - go.sum

key-decisions:
  - "computeLayout returns a layout struct (LeftWidth/RightWidth/BodyHeight/HelpHeight + *Inner content dims + TooSmall) rather than the 01-01 stub's (leftW,rightW) pair — richer, single source for the fan-out, still pure/table-testable; the Wave 0 TestLayoutSplit was updated to the new contract during the same RED step"
  - "Help bar uses help.Model with cleared Styles{} (plain text) + ' · ' separator, then GradientHelpBar paints it — keeps the gradient as the sole help-bar color and satisfies the GradientHelpBar|help.View key-link"
  - "searchBarHeight fixed at 8 rows (border included) for the 3 labeled fields; results fills the remaining left-column height"

requirements-completed: [THM-01]

# Metrics
duration: ~4min
completed: 2026-06-20
---

# Phase 1 Plan 03: Root AppModel Walking-Skeleton Summary

**A runnable 3-pane Miami-1984 TUI shell — search bar + results (30% left) beside the preview (70% right) with a gradient help bar — wired with a Focus FSM (Tab/Shift+Tab), WindowSizeMsg reflow to the 30/70 split with a min-size guard, and three styled pane shells consuming only injected Styles; the Wave 0 app tests (SC-1/2/3) are GREEN.**

## Performance
- **Duration:** ~4 min
- **Started:** 2026-06-20T04:55:02Z
- **Completed:** 2026-06-20T04:59:02Z
- **Tasks:** 3
- **Files:** 5 created, 5 modified

## Accomplishments
- **Pure layout split (SC-3):** `computeLayout(w,h,leftPct)` returns a `layout` struct with outer + inner (border-subtracted) pane dimensions, a 20–60% leftPct clamp, and a ~60×15 `TooSmall` guard. Border thickness is subtracted exactly once (Pitfall 5) so no overflow occurs on resize.
- **Keymap + help (D-03):** `keyMap` of `key.Binding` values (Tab/Shift+Tab/`[`/`]`/`q`/ctrl+c) with help metadata and `ShortHelp`/`FullHelp` feeding the Bubbles `help` component.
- **Styled pane shells (SC-5):** `SearchBar` (query/include/exclude textinputs with the exact UI-SPEC placeholders + bold labels), `Results` (empty-state copy), `Preview` (Bubbles viewport with empty-state copy). Each takes injected `theme.Styles` and selects the focused/blurred border by a `focused` bool — no hex literal, no `lipgloss.Color(` call.
- **Root AppModel (SC-1/2):** Focus FSM cycles searchbar→results→preview (Tab) and reverses (Shift+Tab); `WindowSizeMsg` recomputes the split and fans inner dimensions to the panes; `[`/`]` nudge `leftPct` ±5% within the clamp; `q`/ctrl+c quits. `View()` returns a `tea.View` with `AltScreen`/`MouseModeCellMotion` set as struct fields, composing `JoinHorizontal(leftCol, preview)` + the gradient help bar; below the floor it renders the "Terminal too small" guard.
- **Help-bar gradient (D-07/D-10):** plain help text is painted per-rune by `Styles.GradientHelpBar`, keeping the sunset gradient confined to the help bar and decoupled from focus.
- **main wiring:** builds `theme.NewStyles(theme.Miami1984())` once, injects into `app.New`, and runs `tea.NewProgram`. The plan-04 ripgrep gate seam is referenced in front of the program.
- **Wave 0 GREEN:** `TestThreePaneRenders` (SC-1), `TestFocusCycle` (SC-2), `TestLayoutSplit` (SC-3) all pass via teatest/v2; `TestNoRawHexInPanes` (SC-5) stays GREEN now that `internal/panes/*.go` exists.

## Task Commits
1. **Task 1: Layout split + keymap + min-size guard** — `9626328` (feat)
2. **Task 2: Styled pane shells (search bar / results / preview)** — `310eb66` (feat)
3. **Task 3: Root AppModel (focus FSM + resize fan-out + gradient help bar) + main wiring** — `08efef3` (feat)

## Files Created/Modified
- `internal/app/layout.go` (created) — pure `computeLayout` + `clampLeftPct` + layout constants.
- `internal/app/keys.go` (created) — `keyMap` + `ShortHelp`/`FullHelp`.
- `internal/panes/searchbar.go` (created) — search-bar shell + shared `paneStyle` focused/blurred selector.
- `internal/panes/results.go` (created) — results placeholder shell.
- `internal/panes/preview.go` (created) — preview viewport shell.
- `internal/app/app.go` (modified) — replaced the Wave 0 stub with the real Model (Focus FSM, Update, relayout fan-out, View, helpBar); removed the old `(leftW,rightW)` `computeLayout` stub.
- `internal/app/app_test.go` (modified) — expanded `TestLayoutSplit` to the new struct contract (split / clamp / guard table cases).
- `main.go` (modified) — real wiring (Styles once → `app.New` → `tea.NewProgram`).
- `go.mod` / `go.sum` (modified) — added `charm.land/bubbles/v2 v2.1.0` and its `atotto/clipboard` transitive (via `go mod tidy`).

## Decisions Made
- **`computeLayout` contract upgraded to a struct.** The 01-01 stub was `computeLayout(w,h) (leftW,rightW int)`; the real fan-out needs body height, help reserve, and per-pane inner dimensions, so it now returns a `layout` struct with a `TooSmall` guard flag. The Wave 0 `TestLayoutSplit` was rewritten to the new contract within the same RED step (the test was unimplemented-RED for this plan, so updating it is the GREEN target, not a regression).
- **Help component rendered plain, then gradient-painted.** `help.Model.Styles` is cleared to `Styles{}` and the separator set to `" · "` so `help.View(keys)` yields plain text; `GradientHelpBar` then applies the sole color. This satisfies the `GradientHelpBar|help.View` key-link while keeping D-10 (gradient only on the help bar).
- **Fixed `searchBarHeight = 8`** for the three labeled fields + border; results takes the remaining left-column height.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 - Blocking] Missing go.sum entry for the textinput clipboard transitive**
- **Found during:** Task 2
- **Issue:** Building `internal/panes` failed with `missing go.sum entry for module providing package github.com/atotto/clipboard` (a transitive dependency of `charm.land/bubbles/v2/textinput`).
- **Fix:** Ran `go mod tidy`, which recorded `charm.land/bubbles/v2 v2.1.0` as a direct dep and added the `atotto/clipboard v0.1.4` checksum. No new *direct* package was chosen — this is a transitive of the already-approved bubbles v2 (the plan's own stack), so it is not a package-legitimacy gate.
- **Files modified:** go.mod, go.sum
- **Commit:** 310eb66

**2. [Rule 3 - Blocking] No-raw-hex guard tripped on a doc comment**
- **Found during:** Task 2
- **Issue:** `TestNoRawHexInPanes` does a naive `strings.Contains(src, "lipgloss.Color(")`; a package doc comment in `searchbar.go` literally contained the token `lipgloss.Color(`, failing the guard.
- **Fix:** Reworded the comment to "direct lipgloss color constructor" (no functional change; no actual `lipgloss.Color(` call exists in the package).
- **Files modified:** internal/panes/searchbar.go
- **Commit:** 310eb66

## Out-of-Scope Note (not a deviation)
`go test ./...` reports `internal/preflight` FAIL — this is the **pre-existing Wave 0 RED stub** for plan 04 (`EnsureRipgrep` panics "unimplemented"; see 01-01-SUMMARY Known Stubs). It is outside this plan's scope (`internal/app`, `internal/panes`, `internal/theme`) and is resolved by plan 01-04. All in-scope packages (`go test ./internal/app ./internal/panes ./internal/theme`) are GREEN; `go build ./...` and `go vet ./...` are clean.

## Known Stubs
The three panes are intentional styled **shells** for the Foundation phase (search/preview/results logic is Phases 2/3, per CONTEXT.md phase boundary):
| Stub | File | Reason / Resolved by |
|------|------|----------------------|
| SearchBar fields non-functional (placeholders only) | internal/panes/searchbar.go | Phase 2 (search wiring) |
| Results renders fixed empty-state copy (no data source) | internal/panes/results.go | Phase 2 (search results) |
| Preview renders fixed empty-state copy (no file content) | internal/panes/preview.go | Phase 3 (preview rendering) |

These are the deliberate Foundation deliverable (a runnable styled shell), explicitly scoped by CONTEXT.md ("The panes are styled shells, not yet wired to ripgrep") — not goal-blocking stubs.

## TDD Gate Compliance
RED for the app feature was established in plan 01-01 (`test(01-01) 37abe58` — `TestThreePaneRenders`/`TestFocusCycle`/`TestLayoutSplit` failing against no-op stubs). This plan delivers the GREEN gates: Task 1 (`9626328`) turns `TestLayoutSplit` GREEN; Task 3 (`08efef3`) turns `TestThreePaneRenders` + `TestFocusCycle` GREEN. `TestLayoutSplit` was expanded to the richer struct contract within Task 1's RED→GREEN step (confirmed RED — compile failure — before implementing). No REFACTOR commit was needed.

## User Setup Required
None.

## Next Phase Readiness
- **Plan 01-04** slots `preflight.EnsureRipgrep()` in front of `tea.NewProgram` in `main.go` (the seam + comment are already there) and implements the ripgrep gate; after that the full suite (`go test ./...`) goes fully GREEN.
- **Phase 2+** plug into the established seams: the Focus FSM, the `WindowSizeMsg` fan-out (`relayout`), and the `panes` `SetWidth/SetHeight` + `View(focused bool)` contract. Results/Preview shells are ready to receive real data sources.

## Self-Check: PASSED

All 5 created files (`internal/app/layout.go`, `internal/app/keys.go`, `internal/panes/searchbar.go`, `internal/panes/results.go`, `internal/panes/preview.go`) and the modified files exist on disk; all three task commits (`9626328`, `310eb66`, `08efef3`) are present in git history. `go test ./internal/app ./internal/panes ./internal/theme`, `go build ./...`, and `go vet ./...` are green.

---
*Phase: 01-foundation*
*Completed: 2026-06-20*
