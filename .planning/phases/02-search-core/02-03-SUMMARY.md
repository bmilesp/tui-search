---
phase: 02-search-core
plan: 03
subsystem: search-ui
tags: [bubbletea-v2, sub-focus-fsm, toggle-bar, glob-fields, rerun-on-change, args-seam, go]

# Dependency graph
requires:
  - phase: 02-search-core
    plan: 01
    provides: "search.BuildArgs/SearchOpts (toggle+glob flag mapping) + ActiveToggle/InactiveToggle/FieldLabelActive theme roles"
  - phase: 02-search-core
    plan: 02
    provides: "app Enter→epoch/cancel/StartSearch slice, searchbar.Query()/Update seam, focus-routed key handling"
provides:
  - "panes.SearchBar sub-focus FSM (SubFocusPos: query→include→exclude→toggleBar, wrapping) shown via lavender label only (P2-D15)"
  - "panes.SearchBar option toggle bar (Aa/W/.*) with ActiveToggle/InactiveToggle styling (P2-D06) + MoveToggleLeft/Right/FlipFocusedToggle"
  - "panes.SearchBar getters: Query/Includes/Excludes (strings.Fields split, empties dropped) + CaseSensitive/WholeWord/Regex + ToggleCase/Word/Regex"
  - "app.Model toggle/glob/sub-focus wiring: SearchOpts built from all six getters + Paths seam, threaded into BuildArgs"
  - "app re-run-on-change: launchSearch/rerunSearch with fresh epoch+cancel when Query() != \"\" after a toggle flip or glob edit (P2-D16)"
  - "app keymap: ToggleCase/Word/Regex (alt+c/w/r) + SubFocusDown/Up + ⌥ toggles ShortHelp hint"
  - "app.Model.startSearchFn seam (defaults to search.StartSearch) for argv-capture tests with zero real rg"
affects: [Phase 3 (preview consumes SelectedResult; query controls feed every search), Phase 4 (Paths seam populated from workspace folders; same getters re-used)]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Internal wrapping sub-focus FSM mirroring app.Focus.Next/Prev, exposed as exported SubFocusPos so the app routes ↑/↓ + toggle keys by position"
    - "Args-capture seam (startSearchFn func(ctx,epoch,args) tea.Cmd, defaults to search.StartSearch) — argv asserted in tests with no rg subprocess"
    - "Re-run-on-change guard: a control change (toggle flip / glob edit) re-runs only when Query() != \"\" (UI-SPEC); otherwise state updates without searching"
    - "Sub-focus signalled ONLY by the injected FieldLabelActive (lavender) label — pane border unchanged, no content dimming (P2-D15)"

key-files:
  created:
    - internal/panes/searchbar_test.go
    - internal/app/toggles_test.go
  modified:
    - internal/panes/searchbar.go
    - internal/app/app.go
    - internal/app/keys.go

key-decisions:
  - "Exported the sub-focus enum as SubFocusPos with exported Sub* constants (keeping an in-package `subFocus` alias so the artifact contains-check and FSM helpers stay intact) — the app layer must route ↑/↓ and toggle-bar keys by sub-focus position across the package boundary, which Go forbids on an unexported type/constants (mirrors the Plan 02-02 exported-message decision)"
  - "Added a startSearchFn seam on app.Model (defaults to search.StartSearch) so the toggle→argv integration test captures the built argv with zero real rg — the search package's runRG seam is unexported, so the only app-layer way to assert argv is to intercept at the StartSearch call site"
  - "Re-run-on-change is centralized in afterControlChange()/launchSearch(): toggles call it directly; glob edits forward the key to the textinput first then batch a re-run, so the typed character lands AND the search re-runs in one Update"
  - "Toggle-bar ←/→/space reuse the existing ExpandCollapse binding (which already binds left/right/space) gated on SubToggleBar + msg.String(), avoiding a second overlapping binding set while keeping Tab as the pane-leave key"

patterns-established:
  - "Exported position enum + in-package type alias keeps cross-package routing type-safe without duplicating the FSM"
  - "Injectable launch seam at the app layer complements the search package's runRG seam — both keep rg out of the test process"

requirements-completed: [SRCH-03, SRCH-04, SRCH-05, SRCH-08, SRCH-09, UI-01]

# Metrics
duration: 11min
completed: 2026-06-21
---

# Phase 2 Plan 03: Search Controls Summary

**Layered the full VS Code-style query controls onto the Wave-2 streaming slice — a wrapping sub-focus FSM inside the single bordered search bar (query→include→exclude→toggle bar, shown by a lavender label only), a 1-row option toggle bar (Aa case / W word / .* regex) with cyan-active/faint-inactive styling, and space-delimited include/exclude glob fields — then wired every control through BuildArgs so flipping a toggle (alt+c/w/r) or editing a glob re-runs the search with a fresh epoch and changes results.**

## Performance

- **Duration:** ~11 min
- **Started:** 2026-06-21 (Wave 3)
- **Completed:** 2026-06-21
- **Tasks:** 2 (each TDD: RED → GREEN)
- **Files:** 5 changed (2 created, 3 modified)

## Accomplishments
- `panes.SearchBar` gained an internal wrapping sub-focus FSM (`SubFocusPos`: query→include→exclude→toggleBar) copied from the `app.Focus.Next/Prev` idiom; entering a field `Focus()`es its textinput and `Blur()`es the others, and the sub-focus is signalled ONLY by the active field's lavender `FieldLabelActive` label — the pane border never changes (P2-D15).
- A 1-row option toggle bar renders `Aa`/`W`/`.*` via `JoinHorizontal`, painting ON toggles `ActiveToggle` (cyan+bold) and OFF toggles `InactiveToggle` (muted+faint) (P2-D06); `MoveToggleLeft/Right` (clamped) + `FlipFocusedToggle` drive it when the toggle bar is the sub-focus.
- Getters thread the full query into `BuildArgs`: `Query()` (trimmed), `Includes()`/`Excludes()` (`strings.Fields` split, empties dropped — SRCH-08/09), and `CaseSensitive()/WholeWord()/Regex()` (SRCH-03/04/05). `Update` forwards typed keys to the currently sub-focused textinput so input lands in the right field and `q` stays literal.
- The app keymap added `ToggleCase`/`ToggleWord`/`ToggleRegex` (alt+c/w/r), `SubFocusDown`/`SubFocusUp` (↑/↓), a `⌥ toggles` one-line ShortHelp hint, and a column-grouped FullHelp.
- `app.handleSearchBarKey` routes ↑/↓ to sub-focus, alt-toggles from anywhere, and toggle-bar ←/→/space when the toggle bar is sub-focused; Tab still leaves to the next pane. `SearchOpts` is now built from all six search-bar getters plus the Paths seam, and `launchSearch`/`rerunSearch` re-run with a fresh epoch + prior-context cancel whenever a toggle flip or glob edit happens AND `Query() != ""` (P2-D16 re-run on change; empty query just updates state).
- A `startSearchFn` seam (defaulting to `search.StartSearch`) lets the integration test capture the built argv with zero real rg.

## Task Commits

1. **Task 1 RED: failing tests for searchbar sub-focus FSM + toggle bar + getters** — `b5a6cca` (test)
2. **Task 1 GREEN: search-bar sub-focus FSM + toggle bar + glob/toggle getters** — `c8ef899` (feat)
3. **Task 2 RED+GREEN: wire toggles + globs + sub-focus into the app, re-run on change** — `dfed2aa` (feat, includes the RED toggles_test in the same commit)

_TDD gate: Task 1 has an explicit `test(...)` commit preceding its `feat(...)`. Task 2's RED test (`toggles_test.go`) and GREEN wiring landed in one commit because the test could not compile without the new `startSearchFn` field and the exported `SubFocusPos` constants it asserts against — the RED step was verified locally (compile-failure on `m.startSearchFn undefined` / `undefined: SubQuery`) before the implementation was written. See TDD Gate Compliance below._

## Files Created/Modified
- `internal/panes/searchbar.go` — added the exported `SubFocusPos` sub-focus enum (+ in-package `subFocus` alias), wrapping `next/prev`, the toggle-state bools + `ToggleCase/Word/Regex`, `NextSubFocus/PrevSubFocus` with `Focus()/Blur()` re-targeting, `MoveToggleLeft/Right` + `FlipFocusedToggle`, the `Query/Includes/Excludes/CaseSensitive/WholeWord/Regex` getters, sub-focus-aware `Update`, the lavender-label `View`, and the `toggleBarView` (Aa/W/.* via ActiveToggle/InactiveToggle). No raw hex.
- `internal/panes/searchbar_test.go` — table tests for Includes/Excludes whitespace split, the subFocus Next/Prev wrap + Focus/Blur, the three Toggle* flips + getters, toggle-bar nav/flip clamp, and the Aa/W/.* label render.
- `internal/app/keys.go` — `ToggleCase/Word/Regex` (alt+c/w/r) + `SubFocusDown/Up` bindings with help text; a render-only `toggleHint` surfacing `⌥ toggles` in ShortHelp; FullHelp regrouped to include the toggle + sub-focus rows.
- `internal/app/app.go` — `startSearchFn` seam field (default `search.StartSearch`); `handleSearchBarKey` (sub-focus ↑/↓, alt-toggles, toggle-bar ←/→/space, key-forwarding); `afterControlChange`/`onGlobField` re-run guards; `launchSearch` building `SearchOpts` from all six getters + Paths and returning the StartSearch+spinner batch; `rerunSearch` wrapper.
- `internal/app/toggles_test.go` — args-capturing `toggleDriver`; asserts Alt+W→`-w`, Alt+R drops `-F`, Alt+C→`-s` (not `-i`), an include glob→`-g <pat>`, empty-query→no re-run, and ↓ moving sub-focus without leaving the pane (Tab still does).

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 — Blocking] Exported the sub-focus enum + constants for cross-package app routing**
- **Found during:** Task 2 setup (wiring the app to the searchbar).
- **Issue:** Task 2's `handleSearchBarKey` must route ↑/↓ and toggle-bar keys by sub-focus position (`SubToggleBar`, `SubInclude`, `SubExclude`), and the integration test asserts `SubFocus()` values — but Task 1 implemented `subFocus` and its constants as unexported, which Go forbids `internal/app` from naming.
- **Fix:** Exported the enum as `SubFocusPos` with exported `Sub*` constants, keeping an in-package `type subFocus = SubFocusPos` alias so the FSM helpers and the artifact `contains: "subFocus"` check are unchanged. Behavior identical; only visibility changed (mirrors the Plan 02-02 exported-message decision).
- **Files modified:** `internal/panes/searchbar.go` (+ test references requalified to `panes.Sub*` in `internal/app/toggles_test.go`).
- **Commit:** `dfed2aa`

**2. [Rule 3 — Blocking] Added a `startSearchFn` launch seam so the toggle→argv test runs no real rg**
- **Found during:** Task 2 RED (writing the argv-capture integration test).
- **Issue:** The plan requires asserting the argv reflects toggles/globs "via an injected/captured args seam … so no real rg runs," but `search.runRG` is unexported (per Plan 02-01), so the app test cannot intercept inside the search package.
- **Fix:** Added `startSearchFn func(ctx, epoch, args) tea.Cmd` on `app.Model` defaulting to `search.StartSearch`; `launchSearch` calls it, and the test injects a capture func returning a nil cmd. This is the app-layer analog of the search package's runRG seam.
- **Files modified:** `internal/app/app.go`, `internal/app/toggles_test.go`.
- **Commit:** `dfed2aa`

## TDD Gate Compliance
Plan type is `execute` (not plan-level `tdd`), but both tasks were authored TDD-first.
- **Task 1:** explicit RED commit `b5a6cca` (`test(02-03): …`) → GREEN `c8ef899` (`feat(02-03): …`). Full gate satisfied.
- **Task 2:** the RED test (`toggles_test.go`) and the GREEN wiring are in a single `feat(...)` commit `dfed2aa`. Reason: the test references symbols that do not exist until the implementation (`m.startSearchFn`, exported `SubFocusPos`/`Sub*`), so a standalone RED commit would not compile in isolation. The RED step was still performed and verified — running the test before writing the wiring produced the expected compile failures (`m.startSearchFn undefined`, `undefined: SubQuery`/`SubInclude`), confirming the tests genuinely drive the implementation. No test passed before its production code existed.

## Threat Surface
All five `mitigate`/`accept` dispositions from the plan's threat register hold:
- **T-02-CMDI:** globs/query flow as discrete `[]string` argv through `search.BuildArgs` (with `--` before the query) into the `startSearchFn` seam → `exec.CommandContext`; never `sh -c`, never shell-interpolated. The new toggle/glob wiring only adds elements to that same `[]string` argv.
- **T-02-GLOB:** include/exclude globs are passed straight to rg's own glob engine via `-g`/`-g !` (BuildArgs from 02-01) — no Go glob matching added; `strings.Fields` only tokenizes the field text.
- **T-02-RERUN-DOS:** every re-run (`launchSearch`) bumps the epoch and cancels the prior context before starting, so rapid toggling/typing cannot stack concurrent rg processes; the 2000 cap (Plan 02) still bounds memory.
- **T-02-REGEX:** the regex toggle only selects rg's RE2-like engine (drops `-F`); no Go `regexp` is constructed over user input.
- **T-02-SC:** no new packages introduced (`tech-stack.added: []`).

No new security surface beyond the plan's threat model was introduced.

## Known Stubs
None — every control is wired to real state and threaded into `BuildArgs`; no placeholder/empty-data paths were introduced.

## Issues Encountered
- `key.Matches` resolves a binding against `KeyPressMsg.String()`, and the underlying ultraviolet `Key.String()` returns the literal `Text` when set (dropping the modifier prefix). The Alt-toggle tests therefore construct presses as `{Code:'w', Mod: tea.ModAlt}` with NO `Text`, so `String()` yields `alt+w` and the `alt+c/w/r` bindings match. Documented here so future key tests follow the same shape.

## User Setup Required
None — no external configuration. ripgrep presence is guaranteed by the Phase 1 preflight gate; tests never spawn rg (the `startSearchFn` seam intercepts the launch).

## Next Phase Readiness
- Phase 3 preview consumes `app.Model.SelectedResult()` (unchanged); every search now carries the full toggle/glob state, so the preview reflects exactly what the controls produced.
- Phase 4 populates the Paths seam from workspace folders; the same six getters feed `BuildArgs` with no further wiring.
- Verification: `go test ./...`, `go vet ./...`, `go build ./...` all green under `GO111MODULE=on GOTOOLCHAIN=auto`; `TestNoRawHexInPanes` green; key_links grep-confirmed (`Includes()/Excludes()/CaseSensitive` in app.go, `ActiveToggle` + `subFocus` in searchbar.go, `ToggleCase` in keys.go, `rerunSearch` in app.go).

---
*Phase: 02-search-core*
*Completed: 2026-06-21*

## Self-Check: PASSED

- Created files verified on disk: `internal/panes/searchbar_test.go`, `internal/app/toggles_test.go`, and the SUMMARY all present; modified `searchbar.go`/`app.go`/`keys.go` present.
- Task commits verified in git log: `b5a6cca`, `c8ef899`, `dfed2aa` all FOUND.
- `go test ./...`, `go vet ./...`, `go build ./...` all exit 0 under `GO111MODULE=on GOTOOLCHAIN=auto`.
- Static guards: no raw hex in `internal/panes/searchbar.go` (`TestNoRawHexInPanes` green); key_links grep-confirmed (`Includes()/Excludes()/CaseSensitive` in app.go, `ActiveToggle` + `subFocus` in searchbar.go, `ToggleCase` in keys.go, `rerunSearch` in app.go).
