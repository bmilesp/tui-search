---
phase: 02-search-core
plan: 02
subsystem: search-ui
tags: [bubbletea-v2, streaming, virtualized-list, epoch-cancel, spinner, results-pane, go]

# Dependency graph
requires:
  - phase: 02-search-core
    plan: 01
    provides: "search.BuildArgs/StartSearch/WaitForMsg/HighlightLine/ResultCap + epoch-stamped stream msgs + Phase-2 theme roles"
provides:
  - "panes.Results — virtualized flattened-row results model (cursor/scroll/cap/5-state) with pure computeResultsLayout height budget"
  - "panes.Results nav API: Reset/AddBegin/AddMatches(cancel-trigger)/EndFile/Finish/SetError + Move/Page/Home/End/ToggleCollapse/SelectedMatch"
  - "app.Model Phase-2 slice: Enter→epoch++/cancel/StartSearch wiring, epoch-drop guard, spinner, cap-cancel, focus-routed nav"
  - "app.New(styles, paths) Paths seam (default CWD) + app.Model.SelectedResult()"
  - "searchbar.Query() getter + searchbar.Update forwarding (q-literal-while-typing)"
  - "exported search.{StreamReady,Begin,MatchBatch,End,Summary,Err}Msg for cross-package app consumption"
affects: [02-03 (toggles/globs/sub-focus extend the same searchbar + Update), Phase 3 (preview consumes SelectedResult), Phase 4 (Paths seam populated from workspace folders)]

# Tech tracking
tech-stack:
  added: [charm.land/bubbles/v2/spinner (promoted to direct use)]
  patterns:
    - "Pure height-budget helper (computeResultsLayout) mirroring app/layout.computeLayout"
    - "Virtualized render: paint only rows[scrollOffset:scrollOffset+bodyHeight] — O(viewport)"
    - "Epoch-drop stale guard as the FIRST statement in every search-msg Update case (RESEARCH Pattern 3)"
    - "WaitForMsg read-one-re-issue stream pump (RESEARCH Pattern 2)"
    - "Cap-cancel: AddMatches returns true on the 2000th match → app calls cancel() (SC-4)"
    - "Direct-drive model test driver (discard StartSearch cmd, inject canned StreamReadyMsg) → zero real rg in tests"

key-files:
  created:
    - internal/panes/results_layout_test.go
    - internal/app/results_stream_test.go
    - internal/app/results_nav_test.go
    - testdata/.gitkeep
  modified:
    - internal/panes/results.go
    - internal/app/app.go
    - internal/app/keys.go
    - internal/app/app_test.go
    - internal/panes/searchbar.go
    - main.go
    - internal/search/message.go
    - internal/search/stream.go
    - internal/search/message_test.go
    - internal/search/stream_test.go

key-decisions:
  - "Exported the search stream message types/fields (Begin/MatchBatch/End/Summary/Err/StreamReadyMsg) so the app can type-switch on them across the package boundary — the plan's interface contract assumed accessibility but 02-01 left them unexported (Rule 3 blocking fix)"
  - "Results state machine is a 5-way enum (empty/in-flight/results/no-results/error) chosen at message boundaries; Finish picks no-results vs results from the authoritative summary count"
  - "Selected row paints the whole row in SelectedRow lavender (plain cell-truncated) rather than per-span highlight, so the cursor reads as one uniform selection (P2-D07)"
  - "App tests drive the Model directly and discard the StartSearch tea.Cmd, injecting a canned StreamReadyMsg — runRG is unexported so this is the only way to keep tests rg-free while still exercising the real epoch/cancel/render path"

patterns-established:
  - "Two distinct height-budget purity helpers (layout.computeLayout + results.computeResultsLayout) keep all pane sizing table-testable"
  - "Every search-message Update case opens with the epoch-drop guard — uniform stale-result defense (T-02-STALE)"

requirements-completed: [SRCH-01, SRCH-02, SRCH-06, SRCH-07, UI-01]

# Metrics
duration: 12min
completed: 2026-06-21
---

# Phase 2 Plan 02: Search Core Vertical Slice Summary

**Wired the Wave-1 search engine into a working MVP slice — Enter runs `rg --json` across the Paths seam, results stream incrementally into a virtualized grouped-by-file model with a live count header + cyan spinner, cap at 2000 with a truncation banner and rg-cancel, and full keyboard navigation (move/page/jump/expand/select); exit 1 renders "No matches." and exit 2 surfaces the stderr line inline.**

## Performance

- **Duration:** ~12 min
- **Started:** 2026-06-21T22:57:30Z
- **Completed:** 2026-06-21 (approx 23:09Z)
- **Tasks:** 2 (each TDD: RED → GREEN) + 1 enabling refactor
- **Files:** 14 changed (4 created, 10 modified), +1246 / −144

## Accomplishments
- `panes.Results` is a virtualized flattened-row model: a flat `[]Row` (file-header | match-row), a cursor over VISIBLE rows, a scroll offset, and a render that paints only `rows[scrollOffset:scrollOffset+bodyHeight]` (render cost O(viewport), not O(matches)).
- `computeResultsLayout(innerH, truncated)` is a PURE height budget (header always 1, banner 1 only when truncated, body floors at 1) mirroring `app/layout.computeLayout` — table-tested.
- `AddMatches` enforces `ResultCap=2000`, sets `truncated`, stops appending, and returns `true` EXACTLY on the call that appends the 2000th match — the app reads this to cancel rg (SC-4 cancel-on-cap), unit-tested independently of the integration path.
- The app slice: pressing Enter bumps `searchEpoch`, cancels any prior context, resets results to in-flight, builds argv via `search.BuildArgs(Paths)`, starts the stream, and ticks the cyan spinner; every search-message Update case drops stale-epoch messages FIRST, then applies and re-issues `WaitForMsg` (Patterns 2/3).
- Focus-routed keys: while the search bar is focused, typed keys forward to the query `textinput` so `q` is literal (P2-D19) and Enter submits; while results is focused, ↑↓/kj/PgUp/PgDn/Home/End move, space/←/→ collapse, Enter selects the match under the cursor.
- Five render states map to verbatim UI-SPEC copy: empty placeholder, in-flight (count + spinner), results (+ optional banner), `No matches.` + faint hint, and `Search failed: …` inline on exit 2.

## Task Commits

1. **Task 1 RED: failing tests for virtualized results model** — `12f8e52` (test)
2. **Task 1 GREEN: virtualized flattened-row results model** — `5455852` (feat)
3. **Enabling refactor: export search stream message types** — `2624662` (refactor, Rule 3)
4. **Task 2 RED: failing tests for Enter→stream→render + nav** — `4471c8c` (test)
5. **Task 2 GREEN: app slice (epoch/cancel/spinner/nav) + keymap + seam** — `b139c7c` (feat)

_TDD gate satisfied: a `test(...)` commit precedes each `feat(...)` commit._

## Files Created/Modified
- `internal/panes/results.go` — replaced the shell with the virtualized model (Row, 5-state enum, cap+banner, pure `computeResultsLayout`, nav methods, virtualized `View`).
- `internal/panes/results_layout_test.go` — table tests for the height budget, the cap+cancel-trigger contract, the verbatim state copy, count singularization, and nav+collapse.
- `internal/app/app.go` — Model extended with `searchEpoch/cancel/streamCh/spinner/inFlight/paths/selected`; `New(styles, paths)`; search-msg Update cases with epoch-drop guard; `startSearch`/`stopSearch`; focus-routed `handleKey`; `SelectedResult()`.
- `internal/app/keys.go` — added Submit/MoveDown/MoveUp/PageDown/PageUp/GoTop/GoBottom/ExpandCollapse bindings + search-context ShortHelp/FullHelp.
- `internal/app/results_stream_test.go` / `results_nav_test.go` — direct-drive Model driver + canned-channel stream; assert streaming render, stale-epoch drop, inline error, q-literal, and down+Enter selection (no real rg).
- `internal/panes/searchbar.go` — `Query()` getter, `Update` key-forwarding, query field focused by default.
- `main.go` — `app.New(styles, []string{"."})` Paths seam.
- `internal/search/message.go` / `stream.go` (+ their tests) — exported the stream message types/fields for cross-package app consumption.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 — Blocking] Exported the search stream message types for cross-package app consumption**
- **Found during:** Task 2 setup (before writing the app wiring).
- **Issue:** The plan's `<interfaces>` block lists `streamReadyMsg/beginMsg/matchBatchMsg/endMsg/summaryMsg/errMsg` as messages the app type-switches on ("Use these directly"), but Plan 02-01 implemented them as UNexported types with unexported fields in `internal/search`. Go forbids a different package (`internal/app`) from referencing or reading the fields of unexported types, so the app could not consume the stream at all — a hard blocker for the entire Task 2 slice.
- **Fix:** Renamed the six message types to exported names (`StreamReadyMsg`, `BeginMsg`, `MatchBatchMsg`, `EndMsg`, `SummaryMsg`, `ErrMsg`) with exported fields (`Epoch`, `Ch`, `Path`, `Matches`, `Line`), updated `decodeLine`/`stamp`/`StartSearch` accordingly, and updated the two in-package search tests to the exported names. Behavior is unchanged; only identifier visibility changed.
- **Files modified:** `internal/search/message.go`, `internal/search/stream.go`, `internal/search/message_test.go`, `internal/search/stream_test.go`
- **Commit:** `2624662`

### Test-width adjustments (not behavior deviations)
- Several View assertions render single-line copy (banner / empty-state / error) inside narrow panes where lipgloss soft-wraps the text across cells. The pane unit tests use an 80-col width so the copy is contiguous; the app integration error test asserts on the contiguous prefix `Search failed` (the full wrapped sentence is present, just split across rows by the ~32-col left pane). The rendering itself is correct — these are assertion-shape choices, not implementation changes.

## Threat Surface
All four `mitigate` dispositions from the plan's threat register are satisfied:
- **T-02-CMDI:** query/paths flow through `search.BuildArgs` `[]string` argv with the `--` separator (no `sh -c`); the app passes only `BuildArgs` output to `StartSearch`.
- **T-02-DOS:** `ResultCap=2000` enforced in `AddMatches`; the app calls `m.cancel()` the instant the cap is hit; the body render is O(viewport).
- **T-02-STALE:** every search-message Update case opens with `if msg.Epoch != m.searchEpoch { return m, nil }` (6 guards, grep-verified).
- **T-02-RENDER:** match rows go through `search.HighlightLine`, which cell-truncates long/minified lines.
- **T-02-QQUIT:** `q` is forwarded literally to the focused query field; Ctrl+C is the unconditional in-field quit.

No new security surface beyond the plan's threat model was introduced.

## Issues Encountered
- App tests initially spawned real rg (Enter → `StartSearch` → `runRG`). Because `runRG` is unexported in `internal/search`, the app test cannot override the seam; resolved by driving the Model directly and discarding the `StartSearch` tea.Cmd while injecting a canned `StreamReadyMsg` — exercising the real epoch/cancel/render path with zero rg subprocesses.

## User Setup Required
None — no external configuration. ripgrep presence is guaranteed by the Phase 1 preflight gate; tests never spawn rg.

## Next Phase Readiness
- Plan 02-03 can extend the same `searchbar` (toggles, include/exclude globs, sub-focus) and feed `SearchOpts.CaseSensitive/WholeWord/Regex/Includes/Excludes` into the existing `startSearch`/`BuildArgs` path; the Update key-forwarding and Query() getter are the seam.
- Phase 3 preview consumes `app.Model.SelectedResult()` (the Enter-selected match) to scroll the preview.
- Phase 4 populates the Paths seam from workspace folders (currently `["."]`).
- Verification: `go test ./...`, `go vet ./...`, `go build ./...` all green under `GO111MODULE=on GOTOOLCHAIN=auto`; `TestNoRawHexInPanes` green; epoch-drop guard + Paths seam grep-confirmed.

---
*Phase: 02-search-core*
*Completed: 2026-06-21*

## Self-Check: PASSED

- Created files verified on disk: all 4 created files + the SUMMARY present.
- Task commits verified in git log: `12f8e52`, `5455852`, `2624662`, `4471c8c`, `b139c7c` all FOUND.
- `go test ./...`, `go vet ./...`, `go build ./...` all exit 0 under `GO111MODULE=on GOTOOLCHAIN=auto`.
- Static guards: epoch-drop guard present in 6 search-msg cases; Paths seam wired in main.go; no raw hex in `internal/panes`; `TestNoRawHexInPanes` green.
