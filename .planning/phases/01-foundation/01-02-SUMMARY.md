---
phase: 01-foundation
plan: 02
subsystem: ui
tags: [theme, lipgloss-v2, miami-1984, styles-factory, gradient, tdd-green]

# Dependency graph
requires:
  - phase: 01-01
    provides: "Theme/Styles struct stubs, Miami1984()/NewStyles() signatures, Wave 0 RED test (TestNewStylesDistinctBorders, TestNoRawHexInPanes)"
provides:
  - "Miami-1984 Theme palette (charcoal/lavender/cyan + pink→purple→cyan sunset stops) — the single color source of truth (THM-01)"
  - "NewStyles(Theme) factory: Base, FocusedPane, BlurredPane, HelpBar — focused/blurred differ ONLY in border color (D-08/D-09)"
  - "Styles.GradientHelpBar(text, width) — per-rune Blend1D sunset gradient renderer for the help bar (D-07/D-10)"
  - "SC-5 no-raw-hex guard active (panes consume injected Styles, never hex)"
affects: [01-03 app/layout/focus, 01-04 preflight, panes, all later UI phases]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Theme→Styles factory: palette colors converted to lipgloss.Style once; panes consume injected Styles, never raw hex (SC-5)"
    - "Border-only focus: focused/blurred panes derived from ONE bordered base, diverging solely on BorderForeground (D-08/D-09, no content dimming)"
    - "Signature gradient via lipgloss.Blend1D ramp applied per-rune, confined to the help bar (D-07/D-10), decoupled from focus state"

key-files:
  created: []
  modified:
    - internal/theme/theme.go
    - internal/theme/styles.go

key-decisions:
  - "Kept the RESEARCH/UI-SPEC anchor hex verbatim (#0d0a14 / #e6e0f0 / #b794f6 / #7dd3fc / #4a3f63 / #ff7eb6) — they already meet the legibility intent for FgText on BgCharcoal (D-04/D-06, Assumption A4); no retuning needed"
  - "SunsetPurple reuses AccentLavender hex (#b794f6) per the RESEARCH palette — one purple identity across accent + gradient mid-stop"
  - "GradientHelpBar guards non-positive width / empty text (returns text unchanged) so the minimum-size layout guard never crashes"

patterns-established:
  - "Single bordered base style → focused/blurred only diverge on BorderForeground (guarantees D-09 by construction)"
  - "Gradient is a render-time helper method on Styles, not a stored pane style — structurally prevents it leaking onto panes/focus (D-10)"

requirements-completed: [THM-01]

# Metrics
duration: ~6min
completed: 2026-06-20
---

# Phase 1 Plan 02: Miami-1984 Theme + Styles Factory Summary

**Miami-1984 palette (charcoal/lavender/cyan) and the NewStyles factory implemented — focused/blurred panes differ only in border color (D-08/D-09) and a per-rune Blend1D sunset gradient renders the help bar (D-07/D-10); the theme suite is GREEN.**

## Performance

- **Duration:** ~6 min
- **Started:** 2026-06-20T04:45:00Z (approx)
- **Completed:** 2026-06-20T04:51:21Z
- **Tasks:** 2
- **Files modified:** 2

## Accomplishments
- `Miami1984()` returns the full 8-color Miami-1984 palette (near-black charcoal base, lavender+cyan accents, pink→purple→cyan sunset stops) — the single color source of truth for the app (THM-01).
- `NewStyles(Theme)` derives `FocusedPane`/`BlurredPane` from one rounded-bordered base so they diverge ONLY in `BorderForeground` (lavender vs muted gray-purple), with identical fg/bg and no dimming (D-08/D-09).
- `Styles.GradientHelpBar(text, width)` paints help text with a per-rune `lipgloss.Blend1D` sunset ramp — ambient branding confined to the help bar, decoupled from focus (D-07/D-10).
- The Wave 0 RED test `TestNewStylesDistinctBorders` is now GREEN; the SC-5 no-raw-hex guard is active (skips vacuously until `internal/panes` lands in plan 03).

## Task Commits

Each task was committed atomically (GREEN gates against the plan 01-01 RED contract):

1. **Task 1: Miami-1984 Theme palette + NewStyles factory** - `3b502f5` (feat)
2. **Task 2: Gradient help-bar renderer + no-raw-hex guard green** - `54d12e3` (feat)

**Plan metadata:** see final docs commit.

_Note: This plan delivers the GREEN gates for the THM-01 feature whose RED test was established in plan 01-01._

## Files Created/Modified
- `internal/theme/theme.go` - Filled `Miami1984()` with the real 8-color palette via `lipgloss.Color` (was a zero-value stub).
- `internal/theme/styles.go` - Filled `NewStyles()` (Base + rounded-bordered focused/blurred panes + HelpBar) and added the `GradientHelpBar(text, width)` Blend1D renderer.

## Decisions Made
- **Hex anchors kept verbatim.** The RESEARCH/UI-SPEC starting hex values (`#0d0a14`, `#e6e0f0`, `#b794f6`, `#7dd3fc`, `#4a3f63`, sunset `#ff7eb6`/`#b794f6`/`#7dd3fc`) already satisfy the FgText-on-charcoal legibility intent (D-04/D-06, Assumption A4 marks them as non-contractual but tunable) — no retuning was required.
- **SunsetPurple == AccentLavender (`#b794f6`).** Matches the RESEARCH palette; one purple identity ties the accent and the gradient's mid-stop together for visual coherence.
- **GradientHelpBar input guards.** Non-positive `width` or empty `text` returns `text` unchanged so the minimum-size layout guard (a zero/near-zero help-bar width) cannot panic on `Blend1D`.

## Deviations from Plan

None - plan executed exactly as written. (Task 2's `<files>` listed `styles_test.go`, but the `TestNoRawHexInPanes` guard was already present and correct from plan 01-01; it needed no changes, so only `styles.go` was touched in Task 2.)

## Issues Encountered
None. RED baseline confirmed before implementation (`TestNewStylesDistinctBorders` failed with identical zero-value borders); both tasks went GREEN on first run. `go build ./...`, `go test ./internal/theme`, and `go vet ./internal/theme` all clean.

## Known Stubs
None introduced. The two prior theme stubs (`Miami1984()`/`NewStyles()` returning zero values) are now fully implemented. `TestNoRawHexInPanes` SKIPs (vacuous pass) only because `internal/panes` does not exist yet — it is created in plan 03, at which point the guard becomes active over real pane files. This is the intended SC-5 contract, not a stub.

## TDD Gate Compliance
RED for the THM-01 feature was established in plan 01-01 (`test(01-01): ... Wave 0 RED tests`, commit `37abe58`). This plan delivers the GREEN gates: `feat(01-02)` commits `3b502f5` and `54d12e3` turn `TestNewStylesDistinctBorders` GREEN and keep the SC-5 guard green. No REFACTOR commit was needed — the factory was clean on first implementation.

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- The `theme.Styles` seam is now real and injectable: plan 03 (`app`/layout/focus) can call `theme.NewStyles(theme.Miami1984())` once in `main`/`app.New` and pass sub-styles (`FocusedPane`/`BlurredPane`/`Base`) into each pane; the help bar uses `Styles.GradientHelpBar`.
- Contracts preserved exactly (no renames): `FocusedPane`, `BlurredPane`, `Base`, `HelpBar`, unexported `theme`, plus the new `GradientHelpBar(text string, width int) string` method.
- Reminder for downstream: all Go commands must run with `GO111MODULE=on GOTOOLCHAIN=go1.25.11` (env has `GO111MODULE=off`/`GOTOOLCHAIN=auto`).
- When plan 03 creates `internal/panes/*.go`, `TestNoRawHexInPanes` flips from SKIP to an active guard — panes MUST consume injected Styles, never hex (SC-5).

## Self-Check: PASSED

Both modified source files (`internal/theme/theme.go`, `internal/theme/styles.go`) and the SUMMARY exist on disk; both task commits (`3b502f5`, `54d12e3`) are present in git history. `go test ./internal/theme` and `go vet ./internal/theme` are green.

---
*Phase: 01-foundation*
*Completed: 2026-06-20*
