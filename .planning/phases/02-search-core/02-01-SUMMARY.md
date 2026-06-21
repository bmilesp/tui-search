---
phase: 02-search-core
plan: 01
subsystem: search
tags: [ripgrep, ndjson, streaming, bubbletea-v2, lipgloss, highlight, go]

# Dependency graph
requires:
  - phase: 01-foundation
    provides: theme.Styles factory (SC-5 injected styles), preflight rg gate, layout purity discipline, injectable exec-seam idiom
provides:
  - "internal/search.BuildArgs — pure SearchOpts → rg argv mapper with -- separator (SRCH-01/03/04/05/08/09)"
  - "internal/search.decodeLine — tagged-union NDJSON decode of begin/match/end/summary incl. base64 lines.bytes (SRCH-06)"
  - "internal/search.classifyExit — rg exit-code mapping (0/1 non-error, 2 surfaces stderr first line, P2-D13)"
  - "internal/search.StartSearch/WaitForMsg — epoch-stamped streaming rg service over a bounded channel via injectable runRG seam (SRCH-02)"
  - "internal/search.HighlightLine — byte→rune→cell match painting via lipgloss.StyleRunes (P2-D05)"
  - "theme.Styles Phase-2 roles: MatchHighlight, SelectedRow, ActiveToggle, InactiveToggle, Banner, Spinner, CountHeader, FieldLabelActive"
affects: [02-02 (searchbar consumes toggle/field styles + SearchOpts), 02-03 (results pane consumes HighlightLine + stream msgs + SelectedRow/Banner/Spinner/CountHeader), app wiring (Enter → StartSearch)]

# Tech tracking
tech-stack:
  added: [github.com/charmbracelet/x/ansi (promoted indirect→direct via go mod tidy)]
  patterns:
    - "Pure argv builder (table-tested, fresh slice) mirroring app/layout.computeLayout"
    - "Injectable runRG seam (exec.CommandContext []string argv, never sh -c) mirroring preflight injectable vars"
    - "Epoch-stamped tea.Msg wrappers for stale-result drop (RESEARCH Pattern 2/3)"
    - "byte→rune→cell offset conversion before lipgloss.StyleRunes"

key-files:
  created:
    - internal/search/args.go
    - internal/search/message.go
    - internal/search/stream.go
    - internal/search/highlight.go
    - internal/search/args_test.go
    - internal/search/message_test.go
    - internal/search/exit_test.go
    - internal/search/stream_test.go
    - internal/search/highlight_test.go
    - internal/theme/styles_phase2_test.go
  modified:
    - internal/theme/styles.go
    - go.mod
    - go.sum

key-decisions:
  - "runRG seam models a launched process as an rgRun struct (Stdout/Stderr()/Wait()) so stream tests inject canned NDJSON + canned exit with zero real rg spawns"
  - "classifyExit treats a non-ExitError error (e.g. broken pipe) as code 2 so failures are never silently dropped"
  - "Tabs expanded to 4 spaces before cell math (RESEARCH A6) with submatch byte offsets shifted to keep the highlight span aligned"
  - "StartSearch relies on rg's own summary line for exit 0/1 counts (no synthetic summaryMsg) to avoid double-counting; only exit 2 emits a synthetic errMsg"

patterns-established:
  - "Search engine is pure/seam-tested with no real rg in unit tests (RESEARCH Validation)"
  - "All new visual roles derive from existing Theme accents — no new colors, TestNoRawHexInPanes stays green (SC-5)"

requirements-completed: [SRCH-01, SRCH-02, SRCH-03, SRCH-04, SRCH-05, SRCH-06, SRCH-08, SRCH-09]

# Metrics
duration: 6min
completed: 2026-06-21
---

# Phase 2 Plan 01: Search Engine Core Summary

**Tested internal/search engine — pure rg argv builder, NDJSON tagged-union decoder, epoch-stamped streaming service over a seam-injected rg subprocess, and byte→rune→cell match highlighting — plus eight Phase-2 theme roles derived from existing accents.**

## Performance

- **Duration:** ~6 min
- **Started:** 2026-06-21T22:46:51Z
- **Completed:** 2026-06-21T22:53:00Z (approx)
- **Tasks:** 2 (each TDD: RED → GREEN)
- **Files modified:** 13 (10 created, 3 modified)

## Accomplishments
- `BuildArgs` maps toggles/globs to exact rg flags with a `--` separator before the query (SRCH-01/03/04/05/08/09); leading-dash query is provably guarded.
- `decodeLine` decodes all five NDJSON message types into typed values, including the base64 `lines.bytes` non-UTF8 variant, with byte-offset submatches preserved (SRCH-06).
- `classifyExit` maps rg exit 0/1 to non-error and exit 2 to an error surfacing the stderr first line (P2-D13).
- `StartSearch`/`WaitForMsg` stream rg via `exec.CommandContext(ctx,"rg",args...)` with a `[]string` argv (NEVER `sh -c`), batch matches, use a 16MB scanner ceiling, and emit epoch-stamped messages on a bounded channel — fully testable through the injectable `runRG` seam (SRCH-02, T-02-CMDI mitigation).
- `HighlightLine` converts rg byte offsets to rune indices (héllo byte 3 → rune 2, no off-by-N) and paints the exact span with caller-supplied theme styles (P2-D05).
- Eight new `theme.Styles` roles added, all derived from existing `Theme` accents (SC-5; `TestNoRawHexInPanes` stays green).

## Task Commits

Each task was committed atomically (TDD test → feat):

1. **Task 1 RED: failing tests for argv/decode/exit** - `7e4534d` (test)
2. **Task 1 GREEN: BuildArgs, decodeLine, classifyExit** - `4a41317` (feat)
3. **Task 2 RED: failing tests for highlight/stream-seam/theme roles** - `d8ead34` (test)
4. **Task 2 GREEN: streaming service, HighlightLine, theme roles** - `e0ac743` (feat)

_TDD gate satisfied: a `test(...)` commit precedes each `feat(...)` commit._

## Files Created/Modified
- `internal/search/args.go` - `SearchOpts` + pure `BuildArgs`; `ResultCap = 2000` named const (P2-D03).
- `internal/search/message.go` - typed NDJSON structs + epoch-stamped tea.Msg wrappers; `decodeLine`; `classifyExit` (via `exitCoder` interface).
- `internal/search/stream.go` - `runRG` injectable seam (`exec.CommandContext` `[]string` argv, no `sh -c`); `StartSearch`; `WaitForMsg`; 16MB scanner; batched matches; bounded channel.
- `internal/search/highlight.go` - `HighlightLine` byte→rune→cell with tab expansion, `ansi.TruncateWc`, `lipgloss.StyleRunes`.
- `internal/theme/styles.go` - added MatchHighlight/SelectedRow/ActiveToggle/InactiveToggle/Banner/Spinner/CountHeader/FieldLabelActive.
- `internal/search/*_test.go` (5 files) - table + seam tests; no real rg spawned.
- `internal/theme/styles_phase2_test.go` - asserts the 8 new roles derive from Theme accents.
- `go.mod` / `go.sum` - promoted `github.com/charmbracelet/x/ansi` to a direct dependency (go mod tidy).

## Decisions Made
- Modeled a launched rg process as an `rgRun` struct (Stdout/Stderr()/Wait()) so the streamer is seam-testable with canned data — no real rg in unit tests.
- `classifyExit` treats a non-ExitError error as code 2 (never silently dropped).
- Tabs expanded to 4 spaces before cell math with submatch offsets shifted to keep highlight alignment (RESEARCH A6).
- Relied on rg's own summary line for exit 0/1 counts (no synthetic summaryMsg) to avoid double-counting; only exit 2 emits a synthetic errMsg.

## Deviations from Plan

None - plan executed exactly as written. The `runRG` seam shape (`rgRun` struct) is an implementation detail the plan left open ("inject a fake process / canned NDJSON reader"); it satisfies the plan's "fully testable through an injectable runRG seam" contract.

## Issues Encountered
None. Local Go toolchain is 1.22.2; all build/test/vet ran under `GOTOOLCHAIN=go1.25.11` (fetched cleanly, matching the Phase 1 convention).

## User Setup Required
None - no external service configuration required. (ripgrep presence is guaranteed by the Phase 1 preflight gate; tests never spawn rg.)

## Next Phase Readiness
- Wave 2 vertical slice (plans 02-02 searchbar, 02-03 results) can now wire Enter → `BuildArgs` → `StartSearch` → `WaitForMsg` → results, painting matches with `HighlightLine` and the new theme roles.
- Verification: `go test ./internal/search/... ./internal/theme/...`, `go vet ./...`, `go build ./...` all green; no `sh -c` and no raw hex in `internal/search`; `TestNoRawHexInPanes` green.
- Note for 02-03: `StartSearch` does not emit a synthetic terminal message on exit 0/1 — the app must treat rg's NDJSON `summary` line (decoded to `summaryMsg`) as the search-done signal and handle channel close from `WaitForMsg` (a nil msg) gracefully.

---
*Phase: 02-search-core*
*Completed: 2026-06-21*

## Self-Check: PASSED

- Created files verified on disk: all 10 created files + 1 modified (`internal/theme/styles.go`) present.
- Task commits verified in git log: `7e4534d`, `4a41317`, `d8ead34`, `e0ac743` all FOUND.
- `go test ./internal/search/... ./internal/theme/...` exit 0; `go vet ./...` exit 0; `go build ./...` exit 0.
- Static guards: no `sh -c` and no raw hex in `internal/search`; `TestNoRawHexInPanes` green.
