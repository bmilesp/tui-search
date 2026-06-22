---
phase: 03-preview-pane
reviewed: 2026-06-22T00:00:00Z
depth: standard
files_reviewed: 11
files_reviewed_list:
  - internal/app/app.go
  - internal/app/preview_load_test.go
  - internal/panes/preview.go
  - internal/panes/preview_test.go
  - internal/preview/chromastyle.go
  - internal/preview/chromastyle_test.go
  - internal/preview/load.go
  - internal/preview/load_test.go
  - internal/preview/message.go
  - internal/theme/styles.go
  - internal/theme/theme.go
findings:
  critical: 1
  warning: 5
  info: 3
  total: 9
status: resolved
resolution: "All 9 findings fixed in commits 3535e2b..d6f95af (CR-01 + WR-01..05 + IN-01..03); full suite green, continuity/regression tests added."
---

# Phase 3: Code Review Report

**Reviewed:** 2026-06-22
**Depth:** standard
**Files Reviewed:** 11
**Status:** issues_found

## Summary

Phase 3 implements the preview pane: file load/classify off the Update loop, a
theme-derived Chroma style, the line-number gutter, center-on-match scrolling,
and the SGR match-block painter (D-03 Option B). The code is clean (no debug
artifacts, no raw hex outside `theme.go`, the byte→rune→cell conversion clamps
rune boundaries, and the stale-epoch drop guard is correctly wired). I verified
several concerns empirically rather than by inspection.

Two of the four flagged-risk areas hold up: `ansi.Cut` *does* preserve token
foreground across cut boundaries (the foreground half of D-03 Option B is sound),
and the large/minified degrade checks run before any lex work inside the tea.Cmd.

However the **background half of D-03 Option B is broken**: Chroma emits a reset
(`ESC[m`) between every token, and those embedded resets wipe the accent
background partway through any multi-token match span — so the highlight block
visually breaks on the common case. This is the headline feature of the phase and
it is the one BLOCKER below. The escape-injection mitigation also has a real gap
(8-bit C1 controls survive), and the painter mishandles tab-indented lines.

All findings were reproduced with throwaway probe tests against the real code; the
existing test suite passes because no test asserts background continuity across a
token boundary, C1 stripping, or tab alignment.

## Narrative Findings (AI reviewer)

## Critical Issues

### CR-01: Match-block background is wiped mid-span by Chroma's per-token resets (D-03 Option B broken)

**File:** `internal/panes/preview.go:367-397` (`paintLineBlocks`)
**Issue:** The painter wraps a cell span as
`blockOpenSGR(bg only) + ansi.Cut(line, start, end) + ansi.ResetStyle`. The
sliced span is the *already-rendered Chroma* substring, which contains the
per-token `ESC[m` resets that `formatters.TTY16m` emits between tokens. Each of
those embedded resets clears the accent background that `blockOpenSGR` just
opened, so only the first token inside a match span keeps the block background;
every token after the first internal reset renders on the plain charcoal
background. Any match that crosses a token boundary (e.g. `func main`,
`foo.Bar`, a string with an interpolation) shows a broken, discontinuous
highlight. This directly violates locked decision D-03 Option B ("token
foreground must survive under the accent background") — the foreground survives
but the background does not persist.

Reproduced with a probe: for a line `red("foo") green("bar")` painted as one
active block `[0,6)`, the output is
`ESC[fg;bg] ESC[red]foo ESC[m ESC[green]bar ESC[m ESC[m`
— the `ESC[m` after `foo` drops the background for `bar`.

`TestPreviewMatchBlock` (preview_test.go:108) only asserts the background SGR
appears *somewhere* in the output (via `ansiBgOf`), so it passes despite the
break.

**Fix:** Re-assert the block's opening SGR after every reset *inside* the span,
or strip/neutralize the embedded resets within the span and re-open the block.
One approach — re-inject the block-open SGR immediately after each embedded
`ansi.ResetStyle` inside the span before writing it:
```go
span := ansi.Cut(line, r.Start, r.End)
open := blockOpenSGR(s, r.Active)
// Re-assert the block bg after every embedded Chroma reset so the
// background persists across token boundaries (D-03 Option B).
span = strings.ReplaceAll(span, ansi.ResetStyle, ansi.ResetStyle+open)
out.WriteString(open)
out.WriteString(span)
out.WriteString(ansi.ResetStyle)
```
Add a regression test that paints a multi-token (multi-reset) span and asserts
the block-open SGR re-appears after each internal reset (i.e. the background is
re-established for every token, not just the first).

## Warnings

### WR-01: 8-bit C1 control characters survive the plain-path escape mitigation

**File:** `internal/preview/load.go:203-219` (`stripControls`)
**Issue:** `stripControls` runs `ansi.Strip` then drops only C0 controls
(`r < 0x20`) and DEL (`0x7f`). It does **not** drop C1 controls (U+0080–U+009F),
which include the 8-bit single-byte forms of CSI (U+009B), DCS, OSC, etc. A
crafted but *valid UTF-8* file can encode U+009B (as bytes `0xC2 0x9B`); it
passes `utf8.Valid`, survives `ansi.Strip` (which targets the 7-bit `ESC[…` form),
and survives this loop. Terminals running in an 8-bit/UTF-8 mode that honor C1
controls will then interpret `U+009B 3 1 m` as an SGR escape — i.e. untrusted
file content can still move the cursor / change colors on the plain render path,
which is exactly what T-03-01-01 is meant to prevent. Confirmed with a probe:
`stripControls("a31mRED0m")` returns the U+009B bytes intact.

**Fix:** Drop C1 controls as well:
```go
if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
    continue
}
```
Add a test asserting U+009B (and the C1 range) is stripped from the plain path.

### WR-02: Match-block columns misalign on tab-indented lines (no tab expansion)

**File:** `internal/panes/preview.go:326-349` (`byteRangeToCells`) and the whole
paint path; contrast `internal/search/highlight.go:38-44`
**Issue:** `byteRangeToCells` computes cell columns with
`ansi.StringWidth(src[:start])`, and `ansi.StringWidth("\t") == 0` (verified by
probe). The preview pipeline never expands tabs (despite `stripControls`'s
comment claiming "the pane expands for alignment" — grep shows no expansion
anywhere in `internal/panes` or `internal/preview`). So for a line indented with
tabs (the dominant case in Go source — including this project's own files), every
tab counts as zero cells when computing the match start/end, while the terminal
renders each tab as several cells. The result: the painted match block lands to
the left of the actual matched text. `search/highlight.go` already solved this by
expanding tabs to `tabWidth` spaces *before* the byte→cell math; the preview path
diverges from that established discipline.
**Fix:** Mirror `search/highlight.go`: expand tabs to `tabWidth` spaces (shifting
submatch byte offsets via the same `shiftForTabs` approach) before computing cell
ranges, OR expand tabs in the rendered content lines so `ansi.Cut`/terminal/cell
math all agree. Add a test with a tab-indented matched line asserting the block
covers the matched cells.

### WR-03: `installContent` uses `len(p.lines)` for gutter width, ignoring the gutter cap silently truncating real line numbers

**File:** `internal/panes/preview.go:124-141` and `156-177` (`renderGutter`)
**Issue:** `gutterW` is clamped to `gutterMaxWidth = 6` (5 number digits + marker
column). For a file with ≥100,000 lines, or when the clamp leaves `numField`
smaller than the digit count, `renderGutter` does
`numStr = numStr[len(numStr)-numField:]` — it keeps only the *low* digits, so line
12345 renders as `2345`/`345`. This is a deliberate "keep low digits if cramped"
behavior, but it silently shows incorrect line numbers with no indication, which
undermines the gutter's purpose (locating a match by line number) on large files —
the exact files this phase otherwise treats with care (D-09). At minimum the
clamp should be documented as a known-incorrect display, but preferably the
gutter should grow (or scroll-relative numbering used) so the number is never a
lie.
**Fix:** Either raise `gutterMaxWidth` to fit `len(strconv.Itoa(len(p.lines)))`,
or render an unambiguous overflow indicator instead of silently dropping
high-order digits. Add a test for a >99,999-line file asserting the gutter does
not display a wrong-but-plausible number.

### WR-04: Partially-overlapping dim occurrence can suppress the active block

**File:** `internal/panes/preview.go:367-396` (`paintLineBlocks`) +
`272-303` (`cellRangesFor`)
**Issue:** `cellRangesFor` only de-duplicates a dim occurrence whose cell span is
*exactly* equal to the active span (`s == activeStart && e == activeEnd`). A
literal `scanOccurrences` hit that *partially* overlaps the active span (possible
when the search term differs from the opened submatch text, or with repeated
substrings) produces a dim block that overlaps the active one. After the stable
sort in `paintLineBlocks`, if the dim block sorts first it advances `cursor` past
the overlap, and the subsequent active block hits `r.Start < cursor` and is
skipped entirely — so the opened match loses its bright highlight. The
"active wins where it overlaps a dim one" comment (line 366) is not actually
enforced.
**Fix:** Resolve overlaps explicitly: when an active and dim block overlap, clip
the dim block to the non-active region (or drop it), and ensure the active block
is emitted. A simple guard is to give active blocks priority in the sort and clip
dim ranges against `[activeStart, activeEnd)` in `cellRangesFor`. Add a test with
a partially-overlapping dim occurrence asserting the active span still renders
with `MatchActive`.

### WR-05: `centerOnMatch` doc says `p.height` but reads `p.vp.Height()`

**File:** `internal/panes/preview.go:143-150`
**Issue:** The doc comment states centering uses "the inner height (p.height)",
but the code uses `p.vp.Height()/2`. These are kept in sync only by `SetHeight`
fanning the value into the viewport, and `SetHeight` ignores non-positive heights
(`if h > 0`). If `SetHeight(0)` is ever called (or height is set before the
viewport, leaving `vp.Height()==0`), `p.height` and `p.vp.Height()` diverge and
the centering math silently uses the wrong basis. This is a latent correctness/
maintenance hazard, not a live crash.
**Fix:** Use one source of truth — read `p.height` directly (it is the documented
basis) or update the comment to reference `p.vp.Height()`, and decide explicitly
how a zero height should behave rather than depending on the `h > 0` guard's side
effect.

## Info

### IN-01: Dead innerW/innerH threading through the load path

**File:** `internal/preview/load.go:84-86` (`ReadAndHighlight`), threaded from
`internal/app/app.go:133`
**Issue:** `innerW`/`innerH` are passed all the way from `selectAndLoad` →
`LoadCmd` → `loadPreviewCmd` → `ReadAndHighlight`, where they are immediately
discarded (`_ = innerW; _ = innerH`). At first open (before any resize) the app
passes `0, 0`. This is an accepted seam for future truncation/centering, but as
written it is dead plumbing that can mislead readers into thinking truncation
already happens here.
**Fix:** Either implement the intended truncation/centering use or add a short
"reserved for 03-xx, intentionally unused" note at the call site so the dead
parameters are clearly deliberate.

### IN-02: `repaintVisible` recomputes `baseContentLines()` already built in `installContent`

**File:** `internal/panes/preview.go:124-141`, `203-233`
**Issue:** `Load`/`Recenter` call `installContent()` (which builds and installs
`baseContentLines()`) and then `repaintVisible()` (which rebuilds
`baseContentLines()` from scratch, paints, and re-installs). The first install is
fully overwritten. Harmless, but it does redundant per-line `Base.Render` work and
two `SetContentLines` calls per load.
**Fix:** Have `installContent` only install the gutter func + dimensions and let
`repaintVisible` be the single place that builds and sets content lines, or have
`repaintVisible` reuse the lines `installContent` produced.

### IN-03: Unused `style any` parameter in test helper

**File:** `internal/preview/load_test.go:38` (`loadedOrFail`)
**Issue:** `loadedOrFail(t, m, style any)` never uses its `style` argument — it
builds its own `MiamiChromaStyle` internally and ignores the passed value. Every
caller passes `nil`. Minor test-clarity smell.
**Fix:** Drop the unused parameter from the helper and its call sites.

---

_Reviewed: 2026-06-22_
_Reviewer: Claude (gsd-code-reviewer)_
_Depth: standard_
