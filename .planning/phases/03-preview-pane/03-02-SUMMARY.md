---
phase: 03-preview-pane
plan: 02
subsystem: preview
tags: [preview, chroma, syntax-highlight, match-painter, sgr, theme, tdd-green]

# Dependency graph
requires:
  - phase: 03-preview-pane
    plan: 01
    provides: "load/center/gutter slice: loadPreviewCmd+LoadCmd, preview pane state machine, MatchVisible/MatchActive style fields (bg-only stubs), theme.Styles.Theme() accessor, chromaStyle threaded through app"
provides:
  - "MiamiChromaStyle(theme.Theme) *chroma.Style — theme-derived Chroma style (SC-1), no stock palette + colorToHex/blend helpers"
  - "preview.highlightFile: whole-file Chroma lex once -> per-line TTY16m colored strings; .md lexed as source (D-06); lex/format error -> plain fallback"
  - "Theme.MatchBgDim/#3a3a5c + MatchBgActive/#2d6a8a anchors (raw hex only in theme.go)"
  - "Styles.MatchVisible/MatchActive now background-only (D-03 compositing-safe)"
  - "panes preview: custom SGR-injecting match-block painter (Option B) — accent bg under Chroma token fg, dim+bright intensities, all visible occurrences via client-side scan (D-04), viewport-only repaint (SC-4)"
affects: [preview-pane, phase-06-mouse, phase-07-theming]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "whole-file Chroma lex once in the load tea.Cmd -> strings.Split on TTY16m output (per-line ANSI reset makes slices self-contained); .md is source-lexed, never Glamour (D-06)"
    - "match-block painter splices the block bg via ansi.Cut (ANSI-aware cell slicing) around the UNCHANGED colored run + ResetStyle, so token fg survives under the accent bg (D-03 Option B) — stock SetHighlights/StyleRanges/StyleRunes deliberately avoided"
    - "block open SGR extracted by rendering the Styles role on a sentinel and slicing to the first 'm' (same key the pane test uses) — no raw hex in the pane (SC-5)"
    - "byteRangeToCells: byte->rune-boundary-clamp->cell mapping mirroring search/highlight.go for multibyte/tab correctness (Pitfall 3); reuses the MATH, not the StyleRunes paint"
    - "all-visible-occurrences (D-04) via client-side literal scan of the visible slice for the opened term — no rg re-run (Open Q3)"

key-files:
  created: []
  modified:
    - internal/preview/chromastyle.go
    - internal/preview/load.go
    - internal/theme/theme.go
    - internal/theme/styles.go
    - internal/panes/preview.go

key-decisions:
  - "colorToHex uses the high byte of each 16-bit RGBA channel (fmt %02x of c>>8) — the EXACT conversion the SC-1 test's themeHex uses — so the derived Background/Keyword/NameFunction entries compare byte-exact to the theme anchors instead of risking a go-colorful gamma/rounding mismatch."
  - "Match painter uses ansi.Cut for cell-accurate, ANSI-safe slicing of the (possibly Chroma-colored) line rather than re-deriving rune indices and calling StyleRunes. ansi.Cut preserves embedded SGR inside the cut region, which is what keeps the token foreground under the block (D-03) and avoids the Pitfall-1 foreground-stripping that StyleRanges/SetHighlights cause."
  - "MatchVisible/MatchActive populated from new Theme.MatchBgDim/MatchBgActive fields (background-only). The dim/bright anchors (#3a3a5c / #2d6a8a) live ONLY in theme.go Miami1984(); styles.go references the Theme fields, panes read the SGR off the rendered role — SC-5 holds (TestNoRawHexInPanes green)."
  - "Pane tracks a `lexed` flag: lexed lines are installed verbatim (they already carry Chroma SGR incl. a charcoal surface); plain lines are wrapped in Base. The painter then repaints only the visible window over either."
  - "highlightFile reports lexed=false (caller takes the control-stripped plain path) when lexers.Match/Analyse find no real lexer, when style is nil, or on any tokenise/format error — so binary/oversized/unlexable inputs never emit unsanitized bytes and never claim Lexed=true."

patterns-established:
  - "Theme-derived Chroma style factory (MiamiChromaStyle) lives in internal/preview, imports internal/theme, derives every token color via colorToHex — keeps panes free of hex while following the active theme (SC-1/SC-5)."
  - "Viewport-only match repaint: compute [YOffset, YOffset+Height), splice blocks into just those lines, SetContentLines. Re-invoked on Load and Recenter; the same hook serves any future scroll repaint."

requirements-completed: [PRV-01]

# Metrics
duration: 8min
completed: 2026-06-22
---

# Phase 3 Plan 02: Theme-Following Syntax Highlight + Match-Block Painter Summary

**The preview now shows color: files are lexed once with a Miami-1984 Chroma style derived entirely from the active theme, and the opened match span sits under a bright accent background block while keeping its syntax foreground — painted by a custom SGR-injecting per-line painter (Option B) that never strips the token color, with every other visible occurrence dimmed.**

## Performance

- **Duration:** ~8 min
- **Started:** 2026-06-22
- **Completed:** 2026-06-22
- **Tasks:** 3
- **Files modified:** 5 (0 created, 5 modified)

## Accomplishments
- **Task 1 — theme-derived Chroma style + whole-file lex (`internal/preview/chromastyle.go`, `load.go`):** `MiamiChromaStyle` builds a `chroma.Style` via `NewStyleBuilder` mapping each token type to a theme accent through `colorToHex` (Keyword/Operator→AccentLavender, NameFunction/NameClass→AccentCyan, LiteralString→SunsetPink-derived pastel, Number/Literal→cyan↔lavender blend, Comment→BorderMuted italic, Background→BgCharcoal) — no stock palette imported (SC-1). `highlightFile` lexes the WHOLE file once (`lexers.Match` → `Analyse` → `Fallback`), formats with `formatters.TTY16m`, trims the trailing newline, and splits on `\n` into per-line colored strings with the source line count preserved; `.md` is source-lexed (D-06, no Glamour). The 03-01 size/long-line and binary guards still run BEFORE any lex, and any lex/format error (or nil style/lexer) falls back to the control-stripped plain path (Lexed=false).
- **Task 2 — match theme roles + anchors (`internal/theme/theme.go`, `styles.go`):** Added `MatchBgDim` (#3a3a5c) and `MatchBgActive` (#2d6a8a) to the Theme struct + `Miami1984()` (the only place raw hex lives). `Styles.MatchVisible`/`MatchActive` are now background-only (`base.Background(t.MatchBgDim/Active)`), no fg/weight/underline override, so the painter can keep the token foreground (D-03); MatchActive is the brighter anchor and both differ from BgCharcoal (D-04). `TestNoRawHexInPanes` stays green.
- **Task 3 — custom match-block painter (`internal/panes/preview.go`):** Added `repaintVisible` which, after Load/Recenter, paints ONLY the `[YOffset, YOffset+Height)` slice (SC-4). The opened submatch on `matchLine1` gets the bright `MatchActive` block; a client-side literal scan of each visible line for the opened term supplies the dim `MatchVisible` blocks for other occurrences (D-04 / Open Q3, no rg re-run). `paintLineBlocks` slices the (possibly Chroma-colored) line by CELL with `ansi.Cut` and wraps each highlighted span as `blockOpenSGR + unchanged colored run + ansi.ResetStyle` — preserving the token foreground under the accent background (D-03 / Option B). `byteRangeToCells` performs the byte→rune→cell mapping (Pitfall 3) reusing the highlight.go discipline. The block's opening SGR is read off the injected Styles role, so no raw hex in the pane (SC-5).

## Task Commits

Each task was committed atomically:

1. **Task 1: Theme-derived Chroma style + whole-file lex path** - `11b7458` (feat)
2. **Task 2: Match-highlight theme roles + bg anchors** - `5921440` (feat)
3. **Task 3: Custom SGR-injecting match-block painter (Option B)** - `1fefda1` (feat)

## Test Status (TDD GREEN gate — final wave)

The three RED tests this plan owned are now GREEN:
- `internal/preview/TestMiamiChromaStyle` (SC-1 theme-derived style) — **GREEN**
- `internal/preview/TestHighlightFile_Go` (PRV-01 whole-file Chroma lex) — **GREEN**
- `internal/panes/TestPreviewMatchBlock` (D-03/D-04/SC-3 match painter) — **GREEN**

Regression-safe:
- `internal/preview` (Load_Binary, Load_LargeDegrade) — **GREEN** (Chroma skipped before lexing)
- `internal/panes` (CenterOnMatch, CenterClamp, Gutter, Error) — **GREEN**
- `internal/theme/TestNoRawHexInPanes` (SC-5) — **GREEN**
- `GO111MODULE=on GOTOOLCHAIN=auto go test ./... -count=1` — **FULLY GREEN**
- `go build ./...` + `go vet ./internal/panes ./internal/preview` — clean

**D-03 faithfulness verified** (throwaway probe, removed): a line carrying an embedded cyan token-fg SGR (`38;2;125;211;252`) under the opened match retains that foreground AND gains the active background (`48;2;45;106;138`) — the foreground is NOT stripped, confirming Option B rather than the StyleRanges/SetHighlights stripping behavior (RESEARCH Pitfall 1).

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Lexed line count off-by-one from the trailing newline**
- **Found during:** Task 1
- **Issue:** `formatters.TTY16m` echoes the source verbatim between SGR codes, so a file ending in `\n` produced a trailing empty segment after `strings.Split`, making `len(Lines)` one more than the source line count (TestHighlightFile_Go expects exactly the source line count so the gutter/centering align).
- **Fix:** `strings.TrimSuffix(out, "\n")` before splitting (mirrors the 03-01 plainLines shape) so the colored line count matches the source.
- **Files modified:** internal/preview/load.go
- **Verification:** TestHighlightFile_Go GREEN (5 lines for the 5-line snippet).
- **Committed in:** `11b7458`

### Design note (not a deviation)
- Used `ansi.Cut` for cell-accurate ANSI-safe slicing of the colored line instead of hand-rolling the `StyleRunes` paint from search/highlight.go. The plan said "reuse ONLY the byte→rune→cell math, not the final StyleRunes paint" — `ansi.Cut` is the correct primitive for splicing a background SGR around an already-colored run without stripping it, and the byte→rune→cell math is still reused in `byteRangeToCells`. This is faithful to D-03/Option B and the resolved decision (stock SetHighlights/StyleRanges/StyleRunes are NOT used for the match span).

---

**Total deviations:** 1 auto-fixed (Rule 1, trailing-newline line count). No scope or architectural change.

## Threat Surface

All `mitigate` dispositions from the plan's threat register are honored:
- **T-03-02-01** (Chroma output / embedded escapes): the Chroma path generates every emitted SGR; raw file bytes never reach the terminal via the lexed path. Any lex/format failure routes to the 03-01 control-stripped plain path (`plainLines`/`stripControls`).
- **T-03-02-02** (lexing minified/large files): the 03-01 size + longest-line threshold runs BEFORE `highlightFile`, so Chroma never sees a multi-MB single line; the whole-file lex stays inside the load tea.Cmd (SC-4).
- **T-03-02-03** (painter SGR injection — accepted): the painter injects `blockOpenSGR` + an UNCHANGED `ansi.Cut` span + `ResetStyle`; it never passes raw file bytes through, so malformed output degrades to wrong color only (cosmetic), never a control-sequence escape.

No new security surface beyond the plan's threat model.

## Known Stubs
None. `MiamiChromaStyle` and the Chroma lex path are now fully implemented (the 03-01 `MiamiChromaStyle returns nil` / `Lexed never true` stub is resolved). The `chromaStyle`/`style` threading added in 03-01 is now consumed.

## Issues Encountered
None beyond the one trailing-newline bug documented above.

## User Setup Required
None — no external service configuration required.

## Next Phase Readiness
- Phase 3 is functionally complete: select → load (off Update, SC-4) → whole-file theme-following Chroma highlight → centered viewport with line-number gutter → match-block painter keeping token fg under dim/bright accent blocks. All phase SCs (SC-1..SC-5) and decisions D-01..D-10 (+ D-03 Option B) are satisfied by GREEN tests.
- Phase 6 (mouse) reuses the existing `selectAndLoad` open seam (D-02) and `repaintVisible` hook for any future scroll-driven repaint.
- Manual verification (UI-SPEC manual-only SC-3) recommended at phase verify: open go/ts/py/md/json files and confirm colors follow Miami-1984, the matched span is legible over each token color, the opened match reads brighter than other on-screen occurrences, and a large/minified file still shows the plain degrade notice without freezing.

## Self-Check: PASSED

All 5 modified files exist on disk; all 3 task commits (`11b7458`, `5921440`, `1fefda1`) are present in git history; the 3 target tests + the SC-5 no-raw-hex guard are GREEN; `go test ./...` and `go build ./...` are GREEN.

---
*Phase: 03-preview-pane*
*Completed: 2026-06-22*
