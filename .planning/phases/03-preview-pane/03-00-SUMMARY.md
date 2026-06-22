---
phase: 03-preview-pane
plan: 00
subsystem: testing
tags: [chroma, syntax-highlighting, tdd, red-baseline, bubbletea, preview]

# Dependency graph
requires:
  - phase: 02-search-core
    provides: "search.Match/ByteRange contract, epoch-stamped tea.Msg idiom, driver/step/pump test harness, theme.NewStyles factory"
provides:
  - "chroma/v2 dependency (legitimacy-gated, go.sum committed)"
  - "internal/preview package contract stubs: PreviewLoadedMsg, PreviewErrMsg, ReadAndHighlight, MiamiChromaStyle"
  - "Ten RED tests covering SC-1..SC-4 + D-03/D-04/D-07/D-08/D-09/D-10 + error copy"
  - "Populated 03-VALIDATION.md Per-Task Verification Map (wave_0_complete:true)"
affects: [03-01, 03-02, preview-pane]

# Tech tracking
tech-stack:
  added: ["github.com/alecthomas/chroma/v2 v2.27.0", "github.com/dlclark/regexp2/v2 v2.2.1 (transitive)"]
  patterns: ["Wave 0 RED baseline (mirrors Phase 1): contracts as compile-able stubs + failing tests downstream plans turn GREEN", "epoch-stamped Preview*Msg mirroring search.*Msg stale-guard", "theme-derived Chroma style (no stock palette) for SC-1"]

key-files:
  created:
    - internal/preview/message.go
    - internal/preview/load.go
    - internal/preview/chromastyle.go
    - internal/preview/load_test.go
    - internal/preview/chromastyle_test.go
    - internal/panes/preview_test.go
    - internal/app/preview_load_test.go
  modified:
    - go.mod
    - go.sum
    - .planning/phases/03-preview-pane/03-VALIDATION.md

key-decisions:
  - "chroma/v2 legitimacy gate approved by user; go.sum committed (T-03-SC supply-chain discipline)"
  - "Deferred `go mod tidy` from Task 1 to Task 2 — tidy strips a require entry with no importer, so chroma was committed in go.mod via `go get` in T1 and promoted to a direct require once the T2 stub imported it"
  - "Preview contract stubs return sentinels (PreviewErrMsg / nil style) with TODO(03-01)/TODO(03-02) — no business logic in Wave 0"
  - "Pane render contract chosen for tests: Preview.Load(PreviewLoadedMsg), Preview.SetError(PreviewErrMsg), Preview.YOffset() — these are the methods 03-01 implements to turn the panes tests GREEN"

patterns-established:
  - "Wave 0 RED baseline: every Phase 3 success criterion has an executable failing test before any implementation slice runs"
  - "Theme-derived Chroma style: Background==BgCharcoal, Keyword==AccentLavender, NameFunction==AccentCyan (SC-1, no stock Chroma palette)"

requirements-completed: []  # PRV-01/PRV-02 are seeded RED here, not yet satisfied — they turn GREEN in 03-01/03-02

# Metrics
duration: 9min
completed: 2026-06-22
---

# Phase 3 Plan 00: Wave 0 RED Baseline Summary

**chroma/v2 added (legitimacy-gated), the internal/preview package stubbed to its contract, and ten RED tests seeded across four files covering every Phase 3 success criterion (SC-1..SC-4) plus the locked edge-case decisions.**

## Performance

- **Duration:** ~9 min
- **Started:** 2026-06-22 (continuation after blocking-human checkpoint approval)
- **Completed:** 2026-06-22
- **Tasks:** 3
- **Files modified:** 10 (7 created, 3 modified)

## Accomplishments
- Added `github.com/alecthomas/chroma/v2 v2.27.0` (+ transitive `dlclark/regexp2/v2`) after the user-approved legitimacy gate; go.sum checksum-locked and committed.
- Created the `internal/preview` package as compile-able contract stubs: `PreviewLoadedMsg`, `PreviewErrMsg`, `ReadAndHighlight(...) tea.Msg`, `MiamiChromaStyle(theme.Theme) *chroma.Style`.
- Seeded ten RED tests (no `t.Skip`): 4 assertion-failing in `internal/preview`, 5 compile-RED in `internal/panes` (against unimplemented `Load`/`YOffset`/`SetError`/`MatchActive`), 1 assertion-failing driver test in `internal/app`.
- Populated 03-VALIDATION.md Per-Task Verification Map and set `wave_0_complete: true` (nyquist_compliant already true).

## Task Commits

Each task was committed atomically:

1. **Task 1: Add chroma/v2 dependency (legitimacy gate)** - `f3db04a` (chore)
2. **Task 2: Create internal/preview contract stubs** - `1feef68` (feat)
3. **Task 3: Seed ten RED tests for SC-1..SC-4 + edge cases** - `87b935e` (test)

**Plan metadata:** (final docs commit — this SUMMARY + STATE + ROADMAP + VALIDATION)

_TDD note: Task 3 is the RED gate of the phase-level cycle; GREEN lands in plans 03-01/03-02._

## Files Created/Modified
- `internal/preview/message.go` - PreviewLoadedMsg / PreviewErrMsg epoch-stamped contract (imports search.ByteRange).
- `internal/preview/load.go` - ReadAndHighlight stub (signature contract; returns PreviewErrMsg sentinel, TODOs for 03-01/03-02).
- `internal/preview/chromastyle.go` - MiamiChromaStyle stub (returns nil; theme→style derivation TODO 03-02).
- `internal/preview/load_test.go` - TestLoad_Binary (D-08), TestLoad_LargeDegrade (D-09), TestHighlightFile_Go (SC-1).
- `internal/preview/chromastyle_test.go` - TestMiamiChromaStyle (SC-1): Background/Keyword/NameFunction derive from theme.
- `internal/panes/preview_test.go` - TestPreviewCenterOnMatch (SC-2), TestPreviewCenterClamp (D-10), TestPreviewGutter (D-07), TestPreviewMatchBlock (D-03/D-04/SC-3), TestPreviewError (copy).
- `internal/app/preview_load_test.go` - TestPreviewLoadIsCommand (SC-4): load is a Cmd; stale-epoch drop.
- `go.mod` / `go.sum` - chroma/v2 direct require + transitive regexp2/v2 (+ chroma test transitives via tidy).
- `.planning/phases/03-preview-pane/03-VALIDATION.md` - Per-Task Verification Map statuses + Wave 0 checklist + frontmatter `wave_0_complete:true`.

## Decisions Made
- **Deferred `go mod tidy` from Task 1 to Task 2.** Running `go get chroma/v2@v2.27.0` adds the require, but a `go mod tidy` with no importer would strip it again. So Task 1 committed go.mod (with chroma) + go.sum via `go get` only; Task 2's stub import made chroma a real direct dependency, and tidy ran cleanly there (also pulling chroma's test-only transitives: alecthomas/assert, hexops/gotextdiff, alecthomas/repr).
- **Pane render contract for the tests:** `Preview.Load(PreviewLoadedMsg)`, `Preview.SetError(PreviewErrMsg)`, `Preview.YOffset() int`. These are the exact methods plan 03-01 implements to turn `internal/panes/preview_test.go` GREEN. `theme.Styles` will gain `MatchActive`/`MatchVisible` (referenced by TestPreviewMatchBlock) in plan 03-02.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 - Blocking] Reordered `go mod tidy` so chroma is not stripped before it has an importer**
- **Found during:** Task 1 (Add chroma/v2 dependency)
- **Issue:** The plan's Task 1 action ran `go get` then `go mod tidy` and required chroma to be present in both go.mod and go.sum. But with no Go file importing chroma yet (the stubs land in Task 2), `go mod tidy` correctly removes the unused require — leaving go.mod without chroma and failing the acceptance criterion.
- **Fix:** Committed Task 1 with `go get` only (chroma present in go.mod `// indirect` + go.sum). Ran `go mod tidy` in Task 2 after the stub imported chroma, which promoted it to a direct `require` and finalized go.sum. Net effect identical to the plan; only the tidy step moved one task later.
- **Files modified:** go.mod, go.sum
- **Verification:** `grep alecthomas/chroma/v2 go.mod && grep alecthomas/chroma/v2 go.sum`; `go build ./...` green after both T1 and T2.
- **Committed in:** `f3db04a` (T1 go get) + `1feef68` (T2 tidy)

---

**Total deviations:** 1 auto-fixed (1 blocking, sequencing only)
**Impact on plan:** No scope change. The deviation is purely the ordering of a tooling step required by Go module semantics; the acceptance state (chroma in go.mod + go.sum, build green, stubs compile, tests RED) is exactly as specified.

## Issues Encountered
None beyond the tidy-sequencing handled above.

## User Setup Required
None - no external service configuration required.

## Next Phase Readiness
- Wave 0 RED baseline is in place: plans 03-01 and 03-02 now have a concrete, executable contract.
- 03-01 implements `internal/preview/load.go` (classify + plain path), the pane `Load`/`YOffset`/`SetError`/gutter/center/state, and the app selection→load Cmd wiring + epoch drop-guard.
- 03-02 fills `MiamiChromaStyle` (theme-derived) + the Chroma lex path, adds `MatchActive`/`MatchVisible` theme roles, and the SGR match painter.
- The RED grep gate confirms all ten tests fail for unimplemented behavior; non-test build and `TestNoRawHexInPanes` stay green.

## Self-Check: PASSED

All 8 created files exist on disk; all 4 task/summary commits (`f3db04a`, `1feef68`, `87b935e`, `0a0d625`) are present in git history; chroma/v2 present in both go.mod and go.sum.

---
*Phase: 03-preview-pane*
*Completed: 2026-06-22*
