---
phase: 03-preview-pane
plan: 01
subsystem: preview
tags: [preview, viewport, gutter, center-on-match, tea-cmd, load, bubbletea, tdd-green]

# Dependency graph
requires:
  - phase: 03-preview-pane
    plan: 00
    provides: "internal/preview contract stubs (PreviewLoadedMsg/PreviewErrMsg/ReadAndHighlight/MiamiChromaStyle), 10 RED tests, chroma/v2"
provides:
  - "loadPreviewCmd + exported preview.LoadCmd: bounded file read + binary/large classify in a tea.Cmd off Update (SC-4)"
  - "ReadAndHighlight plain path with C0/ANSI control stripping (T-03-01-01)"
  - "Preview pane: Load/Recenter/SetError/YOffset, LeftGutterFunc line-number gutter, SetYOffset center-on-match with edge clamping (D-10), state-machine View"
  - "theme.Styles roles: Gutter, GutterMatchLine, MatchVisible, MatchActive (derived, no raw hex); theme.Styles.Theme() accessor"
  - "app selectAndLoad reusable open seam (D-02) + previewEpoch stale-drop guard + PreviewLoadedMsg/PreviewErrMsg Update cases"
affects: [03-02, preview-pane, phase-06-mouse]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "load tea.Cmd mirrors search/stream.go I/O discipline: all os.ReadFile + classify inside func() tea.Msg closure, never in Update (SC-4)"
    - "center-on-match via viewport.SetYOffset(matchLine0 - vp.Height()/2) self-clamps to [0,maxYOffset] => D-10 edge clamping for free (no EnsureVisible)"
    - "viewport.LeftGutterFunc constant-width gutter (numWidth+1, min4/max6), marker column reserved on every line"
    - "previewEpoch stale-drop guard mirroring searchEpoch (latest-open-wins, Pitfall 6)"
    - "selectAndLoad single reusable selection->load seam so Phase 6 left-click reuses the open path (D-02)"

key-files:
  created: []
  modified:
    - internal/preview/load.go
    - internal/panes/preview.go
    - internal/theme/styles.go
    - internal/app/app.go

key-decisions:
  - "Added MatchVisible/MatchActive theme roles in THIS plan (not 03-02) to unblock compilation: TestPreviewMatchBlock (03-02's test) references s.MatchActive in the same package, so the panes test package would not compile without the field. Roles are derived from existing accents (no raw hex); the SGR painter that consumes them remains 03-02 (Rule 3 blocking-fix)."
  - "Exported preview.LoadCmd as a thin wrapper over unexported loadPreviewCmd so internal/app emits the load without reaching into package internals; selectAndLoad calls it (D-02 seam)."
  - "Added theme.Styles.Theme() accessor so app.New derives the Chroma style from the already-injected Styles instead of re-plumbing Theme through New's signature (minimal blast radius)."
  - "Degrade thresholds: maxBytes=512KB, maxLineCells=4000 (documented in load.go) — generous enough to keep real source in the highlight path while bailing on data blobs/minified bundles before any lex work (D-09/SC-4)."

patterns-established:
  - "Preview pane state machine: errored > degrade-notice(+content) > content > empty, mirroring results.go View precedence"
  - "Plain render path strips C0/ANSI controls (ansi.Strip + C0 filter, tab preserved) so untrusted file bytes cannot emit raw escapes (T-03-01-01)"

requirements-completed: []  # PRV-02 center-on-match is satisfied by this plan's GREEN tests; PRV-01 (Chroma highlight) completes in 03-02

# Metrics
duration: 14min
completed: 2026-06-22
---

# Phase 3 Plan 01: Preview Load + Center + Gutter Summary

**The first runnable preview slice: Enter on a result reads the file off the Update loop in a tea.Cmd, the pane renders it with a constant-width line-number gutter, and the viewport centers on the matched line with context — clamping at file edges; binary/oversized files degrade to plain text with a notice, all via a single reusable selectAndLoad open seam.**

## Performance

- **Duration:** ~14 min
- **Started:** 2026-06-22
- **Completed:** 2026-06-22
- **Tasks:** 3
- **Files modified:** 4 (0 created, 4 modified)

## Accomplishments
- **Task 1 — load tea.Cmd + classify (`internal/preview/load.go`):** `loadPreviewCmd`/`LoadCmd` return a `func() tea.Msg` closure that does ALL I/O (os.ReadFile + classify) off the Update loop (SC-4). `ReadAndHighlight` applies the D-09 size/long-line check (512KB / 4000-cell caps) BEFORE any work, the D-08 `utf8.Valid` + NUL scan, and the plain split-on-`\n` path with verbatim UI-SPEC degrade notices. Every plain line is run through `stripControls` (ansi.Strip + C0 filter, tab preserved) so a crafted UTF-8 file with embedded escapes cannot emit raw control sequences (T-03-01-01). `PreviewErrMsg` on read failure.
- **Task 2 — preview pane (`internal/panes/preview.go`, `internal/theme/styles.go`):** Added `Gutter`/`GutterMatchLine`/`MatchVisible`/`MatchActive` theme roles (all derived from existing accents, no raw hex) + a `Theme()` accessor. Extended `Preview` with loaded state and `Load`/`Recenter`/`SetError`/`YOffset`. The viewport now installs a `LeftGutterFunc` constant-width gutter (right-aligned numbers, `▸` marker on the matched line in `GutterMatchLine`) and centers via `SetYOffset(matchLine0 - vp.Height()/2)` which self-clamps (D-10). `View` is a state machine: errored > degrade-notice(+content) > content > empty.
- **Task 3 — app wiring (`internal/app/app.go`):** Added `selectAndLoad(sel)` — the single reusable open seam (D-02) that bumps `previewEpoch` and returns the load Cmd; Submit now returns it while nav keys still return nil (D-01 explicit-open-only). Added `PreviewLoadedMsg`/`PreviewErrMsg` Update cases each leading with the `previewEpoch` drop-guard (Pitfall 6). Threaded `chromaStyle` (built once via `MiamiChromaStyle`) and stashed the preview inner dims in relayout.

## Task Commits

Each task was committed atomically:

1. **Task 1: Preview load tea.Cmd + binary/large classify** - `47f7d62` (feat)
2. **Task 2: Preview pane gutter + center-on-match + state View** - `7421df6` (feat)
3. **Task 3: Wire app selection seam to preview load Cmd** - `411fc85` (feat)

## Test Status (TDD GREEN gate for this wave)

This plan's target RED tests are now GREEN:
- `internal/preview`: `TestLoad_Binary` (D-08), `TestLoad_LargeDegrade` (D-09) — **GREEN**
- `internal/panes`: `TestPreviewCenterOnMatch` (SC-2), `TestPreviewCenterClamp` (D-10), `TestPreviewGutter` (D-07), `TestPreviewError` (error copy) — **GREEN**
- `internal/app`: `TestPreviewLoadIsCommand` (SC-4, incl. stale-epoch drop) — **GREEN**
- `internal/theme`: `TestNoRawHexInPanes` (SC-5) — **GREEN** with the new preview code
- `go build ./...` — **GREEN**

Three tests remain RED **by design** — they are 03-02's scope (Chroma syntax color + the match-background painter), explicitly deferred per the wave context and locked decision D-03:
- `internal/preview/TestHighlightFile_Go` (SC-1 Chroma lex) — 03-02
- `internal/preview/TestMiamiChromaStyle` (SC-1 theme-derived style) — 03-02
- `internal/panes/TestPreviewMatchBlock` (D-03/D-04/SC-3 match painter) — 03-02

This matches the Wave-0 SUMMARY's stated split: "03-02 fills MiamiChromaStyle + the Chroma lex path, adds MatchActive/MatchVisible theme roles, and the SGR match painter." (The two style fields were added here only to unblock package compilation; the painter that consumes them is still 03-02.)

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 - Blocking] Added MatchVisible/MatchActive theme roles to unblock package compilation**
- **Found during:** Task 2
- **Issue:** `internal/panes/preview_test.go` (TestPreviewMatchBlock, a 03-02-scoped test seeded in Wave 0) references `theme.NewStyles(...).MatchActive`. That field does not exist until 03-02, so the entire `panes` test package failed to compile — blocking this plan's own Task 2 tests (Center/Clamp/Gutter/Error) from running at all.
- **Fix:** Added `MatchVisible` and `MatchActive` (plus `Gutter`/`GutterMatchLine`, which were in-scope) to the Styles struct + NewStyles, all derived from existing Theme accents (BorderMuted / AccentCyan) — no raw hex, so TestNoRawHexInPanes stays green. Only the style *fields* were added; the SGR painter that applies them under match spans remains 03-02. The patterns doc (03-PATTERNS.md:206-214) lists all four roles together, so adding them as a set matches the intended shape.
- **Files modified:** internal/theme/styles.go
- **Verification:** `go test ./internal/panes/ -run 'PreviewCenterOnMatch|PreviewCenterClamp|PreviewGutter|PreviewError'` GREEN; `go test ./internal/theme/ -run TestNoRawHexInPanes` GREEN.
- **Committed in:** `7421df6`

**2. [Rule 3 - Blocking] Exported preview.LoadCmd + added theme.Styles.Theme() accessor**
- **Found during:** Task 3
- **Issue:** The plan's Task 3 action calls `loadPreviewCmd(...)` from `internal/app`, but that function lives unexported in package `preview`. Separately, `MiamiChromaStyle` needs a `theme.Theme`, but `app.New` is handed a `theme.Styles` whose `theme` field is unexported.
- **Fix:** Added a thin exported wrapper `preview.LoadCmd` over `loadPreviewCmd` (the app's selectAndLoad calls it; Phase 6 click reuses the same path — D-02), and a `theme.Styles.Theme()` accessor so `app.New` derives the Chroma style from the already-injected Styles without changing New's signature.
- **Files modified:** internal/preview/load.go, internal/theme/styles.go, internal/app/app.go
- **Verification:** `go build ./...` GREEN; `TestPreviewLoadIsCommand` GREEN.
- **Committed in:** `411fc85`

---

**Total deviations:** 2 auto-fixed (both Rule 3 blocking — package-boundary plumbing required to satisfy Go's compile/export semantics; no scope change).

## Threat Surface

All `mitigate` dispositions from the plan's threat register are implemented:
- **T-03-01-01** (control-sequence injection): `stripControls` on the plain render path (load.go).
- **T-03-01-02** (large-file DoS): D-09 size + longest-line check BEFORE work, inside the tea.Cmd off Update (load.go).
- **T-03-01-04** (stale-load overwrite): `previewEpoch` drop-guard in the app's PreviewLoadedMsg/PreviewErrMsg cases (app.go).

No new security surface introduced beyond the plan's threat model.

## Known Stubs
- `preview.MiamiChromaStyle` still returns `nil` and `ReadAndHighlight` never sets `Lexed:true` — the Chroma path is **intentionally** deferred to 03-02 (locked decision D-03; documented in the Wave-0 contract). The `chromaStyle` field and `style` param are threaded now but unused until then. This is the planned wave split, not an accidental stub.

## Issues Encountered
None beyond the two package-boundary blocking-fixes documented above.

## User Setup Required
None — no external service configuration required.

## Next Phase Readiness
- 03-02 turns the remaining three RED tests GREEN: fill `MiamiChromaStyle` (theme→chroma.Style derivation), add the Chroma lex path inside `ReadAndHighlight` (set `Lexed:true`, use the threaded `style`), and add the SGR match-background painter consuming the now-existing `MatchVisible`/`MatchActive` roles.
- The load/center/gutter/state machinery is proven end-to-end against canned messages; 03-02 only swaps plain content for colored content + paints match blocks.

## Self-Check: PASSED

All 4 modified files exist on disk; all 3 task commits (`47f7d62`, `7421df6`, `411fc85`) are present in git history; this plan's target tests + the SC-5 no-raw-hex guard are GREEN; `go build ./...` is GREEN.

---
*Phase: 03-preview-pane*
*Completed: 2026-06-22*
