---
phase: 05-replace-engine
plan: 02
subsystem: replace-ui
tags: [go, bubbletea, lipgloss, textinput, diff, debounce, epoch, tdd]

# Dependency graph
requires:
  - phase: 05-replace-engine
    plan: 01
    provides: "replace engine — CompilePattern (D-05 gate), DeriveEdits (per-line []udiff.Edit), Hash (TOCTOU), FileEdits/ReplaceBatchMsg contract, DiffOldSpan/DiffNewSpan styles"
  - phase: 02-search-core
    provides: "searchbar sub-focus FSM, epoch stale-drop idiom, results renderRow + HighlightLine byte→rune→cell machinery"
  - phase: 03-preview-pane
    provides: "selectAndLoad single open seam + center-on-match (D-10 reuse)"
  - phase: 04-workspace-persistence
    provides: "scheduleSave debounce pattern (tea.Tick + token), statusMsg surface"
provides:
  - "SearchBar replace field: SubReplace sub-focus + Replacement()/ReplaceOpen()/ToggleReplace()/SetReplacement() (D-01)"
  - "Results inline [old][new] diff render: SetDiff(perFile) ingest + HasDiff()/MatchPaths() accessors (D-07/D-08)"
  - "App replace wiring: replaceEpoch + scheduleDerive debounce + deriveNow off-loop Cmd + ReplaceBatchMsg handling + preview reuse (D-02/D-05/D-10)"
  - "r keybinding (toggle replace, help 'r replace')"
affects: [05-03-apply-confirm-undo]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Replace-mode debounce mirrors scheduleSave exactly: bump replaceEpoch, tea.Tick(250ms) → deriveDebounceMsg, stale-drop on arrival (Pitfall 6)"
    - "Off-loop derive: all file reads + CompilePattern + DeriveEdits run inside the returned tea.Cmd closure, never in Update (T-05-06)"
    - "Positional edit↔submatch reconciliation: whole-file udiff.Edit offsets mapped to line-relative match submatches in document order (Row.repl), avoiding cross-coordinate arithmetic at render time"
    - "FSM-skip for an optional sub-focus: SubReplace placed before subFocusCount, stepped over via skipClosed() while replaceOpen is false"

key-files:
  created:
    - internal/panes/searchbar_test.go (extended — replace-field tests)
    - internal/panes/results_diff_test.go
    - internal/app/replace_test.go
  modified:
    - internal/panes/searchbar.go
    - internal/panes/results.go
    - internal/app/app.go
    - internal/app/keys.go

key-decisions:
  - "SubReplace joins the sub-focus enum BEFORE subFocusCount so next()/prev() wrap math grows automatically; NextSubFocus/PrevSubFocus call skipClosed() to step over it while the field is closed — keeps the existing TestSubFocusWrap (4-position cycle) passing unchanged"
  - "Replacement() returns the raw textinput value (NO TrimSpace) — leading/trailing whitespace is significant in a replacement (D-01)"
  - "SetDiff reconciles the two coordinate systems POSITIONALLY at ingest time (one Row.repl[] per submatch in document order) rather than recomputing whole-file↔line offsets per render — robust and cheap"
  - "deriveNow captures pure values (query/regex/case/replacement/paths/read-seam) in the Update body, then does ALL I/O + compile + derive inside the closure (T-05-06 off-loop discipline)"
  - "Closing replace clears the inline diff (SetDiff(nil)) so results return to the Phase 2 match render with no stale diff; searchBarHeight grows by replaceRowHeight (2) when open and relayout fires on toggle"
  - "readFileFn seam (default os.ReadFile) lets the derive tests run against an in-memory fixture map with no disk read and no rg subprocess (mirrors startSearchFn/saveFn)"

patterns-established:
  - "Pattern: optional sub-focus position skipped by a direction-aware step helper (skipClosed) keeping wrap math in one place"
  - "Pattern: ingest-time positional reconciliation of two byte-offset coordinate systems into a per-row replacement slice"

requirements-completed: [RPL-01, RPL-02, RPL-03]

# Metrics
duration: ~14min
completed: 2026-06-25
---

# Phase 5 Plan 02: Replace Preview Slice Summary

**The first runnable replace slice: `r` opens a VS Code-style replace field under the search bar (D-01), typing fires a debounced epoch-guarded derive (D-02) that runs entirely off the Update loop, and the results list becomes the inline `[old][new]` zero-gap diff surface (D-07) while the right preview pane re-centers on the selected match (D-10) — all with NOTHING written to disk.**

## Performance

- **Duration:** ~14 min
- **Tasks:** 3 (each TDD RED → GREEN)
- **Files modified:** 7 (3 test files created/extended, 4 source files modified)

## Accomplishments

- **D-01 replace field:** `SearchBar` gained a fourth `textinput` (prompt `replace: `) and a `replaceOpen` flag. `SubReplace` joins the sub-focus FSM only when open (skipped via `skipClosed()` when closed, so the Phase 2 query→include→exclude→toggleBar cycle is unchanged). Getters `Replacement()` (verbatim, no trim), `ReplaceOpen()`, `ToggleReplace()`, `SetReplacement()`. The `r` binding is registered with help copy `r replace`.
- **D-07/D-08 inline diff:** `Results.SetDiff(perFile)` assigns each match row a `repl[]` (one replacement per submatch, reconciled positionally in document order). `renderInlineDiff` paints muted context + `DiffOldSpan(matched)` + `DiffNewSpan(replacement)` with **zero cells between old and new** (UI-SPEC tight=0), walking spans left-to-right on UTF-8 rune boundaries with ansi-aware cell truncation. Non-diff rows fall back to the Phase 2 `HighlightLine`; collapse (D-08) is reused verbatim and `Row.repl` survives collapse/expand.
- **D-02/D-05/D-10 wiring:** `scheduleDerive` mirrors `scheduleSave` (bump `replaceEpoch`, `tea.Tick(250ms)` → `deriveDebounceMsg`). `deriveNow` returns an **off-loop** Cmd that reads each distinct match-file via the `readFileFn` seam, compiles the pattern once, and derives per-file `[]udiff.Edit` (capturing `Hash` for the Plan 03 TOCTOU re-check). The `ReplaceBatchMsg` handler drops stale derives (Pitfall 6 / T-05-04), blocks replace with the D-05 status on an uncompilable pattern while leaving search intact, and on success calls `SetDiff` + re-centers the preview via the existing `selectAndLoad` seam (D-10).
- **No disk writes** occur anywhere in this plan — the diff the user sees is the byte-for-byte diff Plan 03 will apply (preview==apply, proven in Plan 01).

## Task Commits

Each task was committed atomically (TDD RED → GREEN):

1. **Task 1: Replace field + r keybinding** — RED `6b5ffd8` (test) → GREEN `3729500` (feat)
2. **Task 2: Inline [old][new] diff render** — RED `b3407a2` (test) → GREEN `57b97b6` (feat)
3. **Task 3: Debounced derive + preview reuse** — RED `b38b2f3` (test) → GREEN `489fa32` (feat)

**Plan metadata:** committed separately (docs: complete plan)

## Files Created/Modified

- `internal/panes/searchbar.go` — replace `textinput` (prompt `replace: `) + `replaceOpen`; `SubReplace` enum member; `skipClosed()` step helper; `setSubFocus`/`Update` routing; `Replacement()`/`ReplaceOpen()`/`ToggleReplace()`/`SetReplacement()`; conditional replace row in `View` directly under the query (no blank gap).
- `internal/panes/searchbar_test.go` — replace-field tests (closed-by-default, FSM join/skip, no-trim, close-resets-sub-focus).
- `internal/panes/results.go` — `Row.repl []string`; `SetDiff(perFile)` positional ingest; `renderInlineDiff` (zero-gap old/new, rune-boundary slicing, ansi truncation); `HasDiff()`/`MatchPaths()` accessors; `udiff`/`ansi`/`replace`/`utf8` imports.
- `internal/panes/results_diff_test.go` — inline-diff render tests (zero-gap adjacency, multi-span, non-diff fallback, survives collapse).
- `internal/app/app.go` — `replaceEpoch`/`latestEdits`/`readFileFn` state; `deriveDebounceMsg` type; `scheduleDerive`/`deriveNow` Cmds; `deriveDebounceMsg`+`ReplaceBatchMsg` Update cases; `r` key route (focus-independent, inTextField-guarded, relayout + initial derive); replace-field typing arms `scheduleDerive`; `searchBarHeight`+`replaceRowHeight` replace-open-aware relayout.
- `internal/app/keys.go` — `Replace` binding (`r`, help `r replace`) + ShortHelp/FullHelp entries.
- `internal/app/replace_test.go` — replace-wiring tests (r-toggle, derive→batch→diff, stale-batch-drop, D-05 block keeps search).

## Decisions Made

- **Optional sub-focus skip:** `SubReplace` sits before the `subFocusCount` sentinel so wrap math grows automatically; `NextSubFocus`/`PrevSubFocus` route through `skipClosed(dir)` which steps over `SubReplace` while `replaceOpen` is false. This kept the existing 4-position `TestSubFocusWrap` green with no edits.
- **Positional edit↔submatch reconciliation:** `udiff.Edit` carries whole-file byte offsets while `search.Match.Submatches` are line-relative. Rather than reconstruct line start offsets at render time (two coordinate systems), `SetDiff` walks the file's match rows and edits in document order (the order `DeriveEdits` produces them) and assigns one replacement per submatch into `Row.repl`. Render then just paints each submatch span with its paired replacement.
- **Off-loop derive (T-05-06):** `deriveNow` reads `query/regex/case/replacement/paths` and the `readFileFn` seam in the Update body (pure value capture), then performs every `os.ReadFile`, `CompilePattern`, and `DeriveEdits` call inside the returned `tea.Cmd` closure — never blocking the UI.
- **Close clears the diff:** closing the replace field calls `SetDiff(nil)` and nils `latestEdits` so the results revert to the Phase 2 match render; the search bar region height grows by `replaceRowHeight` (2) when open, with `relayout()` fired on toggle.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Fixed `int`/`SubFocusPos` type mismatch in a new test loop bound**
- **Found during:** Task 1 (turning the searchbar tests GREEN)
- **Issue:** A loop I added in `searchbar_test.go` wrote `i < subFocusCount+1` where `i` is `int` and `subFocusCount` is the typed `SubFocusPos` constant — Go rejects the mixed-type comparison.
- **Fix:** Converted the bound to `int(subFocusCount)+1`. This was a defect in the new test fixture, not in production code.
- **Files modified:** `internal/panes/searchbar_test.go`
- **Verification:** `go test ./internal/panes/` compiles and passes.
- **Committed in:** `3729500` (Task 1 GREEN commit)

---

**Total deviations:** 1 auto-fixed (1 bug — new-test-fixture type fix)
**Impact on plan:** Test-only correction; no production behavior changed. No scope creep.

## Issues Encountered

None beyond the fixture fix above. Each task was correctly RED (undefined symbols) after its test commit and turned fully GREEN with the implementation.

## TDD Gate Compliance

All three tasks followed RED → GREEN with paired commits:
- Task 1: RED `6b5ffd8` (`test`) → GREEN `3729500` (`feat`)
- Task 2: RED `b3407a2` (`test`) → GREEN `57b97b6` (`feat`)
- Task 3: RED `b38b2f3` (`test`) → GREEN `489fa32` (`feat`)

No REFACTOR commits were needed (implementations were minimal). Each RED was a genuine compile-failure on undefined symbols, confirmed before implementing.

## Threat Model Coverage

- **T-05-04 (stale debounced derive):** mitigated — `ReplaceBatchMsg` is epoch-dropped (`if msg.Epoch != m.replaceEpoch`), asserted by `TestStaleBatchDropped`.
- **T-05-05 (terminal-escape injection from file bytes):** the inline diff paints original line bytes through the same lipgloss style + `ansi`-aware truncation discipline the Phase 2/3 render paths use; no raw control bytes are emitted unstyled.
- **T-05-06 (blocking file reads on Update loop):** mitigated — all reads + derive run inside the `deriveNow` tea.Cmd closure, never in `Update`.

## User Setup Required

None — no new dependencies, no external service configuration. `ripgrep` remains the only runtime dependency (unchanged).

## Next Phase Readiness

- Plan 05-03 (apply + confirm + undo) consumes `m.latestEdits` (`[]replace.FileEdits` with per-file `Hash`) — the exact batch the inline diff shows — to drive the confirm modal and the atomic write (`udiff.ApplyBytes` + `renameio`), with the `Hash` enabling the D-11 TOCTOU re-check.
- The `SetDiff`/`HasDiff`/`MatchPaths` results seams and the `selectAndLoad` preview reuse are in place; Plan 03 adds the write path and `u` undo on top with no rework here.
- No blockers. Full suite (`go test ./...`) and `go build ./...` green; `go vet ./...` clean.

## Self-Check: PASSED

- FOUND: internal/panes/searchbar.go (replace field)
- FOUND: internal/panes/results.go (SetDiff/renderInlineDiff)
- FOUND: internal/app/app.go (scheduleDerive/deriveNow/ReplaceBatchMsg)
- FOUND: internal/app/keys.go (Replace binding)
- FOUND: internal/panes/results_diff_test.go
- FOUND: internal/app/replace_test.go
- FOUND: commit 6b5ffd8, 3729500 (Task 1)
- FOUND: commit b3407a2, 57b97b6 (Task 2)
- FOUND: commit b38b2f3, 489fa32 (Task 3)

---
*Phase: 05-replace-engine*
*Completed: 2026-06-25*
