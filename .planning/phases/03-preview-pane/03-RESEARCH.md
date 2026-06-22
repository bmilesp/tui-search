# Phase 3: Preview Pane - Research

**Researched:** 2026-06-22
**Domain:** Terminal syntax highlighting (Chroma v2), Bubbles v2 `viewport`, theme-aware match compositing over ANSI, center-on-match scroll math
**Confidence:** HIGH (all framework claims verified against the live module cache: bubbles v2.1.0, lipgloss v2.0.4, chroma v2.27.0; all repo claims verified against `internal/` source)

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions
- **D-01:** Preview loads a file **only on explicit open** (Enter), NOT live-follow. Arrowing the results cursor does NOT load files. Today `Enter` sets `m.selected`/`m.hasSelected` in `internal/app/app.go:244-248` — Phase 3 reacts to that transition.
- **D-02:** Open-trigger is **Enter** this phase. Left-click-to-open is wanted but is **Phase 6 (UI-02)**; build the open path so Phase 6 binds left-click into the *same* selection/load code path, not a parallel one.
- **D-03:** Matched span marked with a **solid background block** (theme accent background) while **keeping the syntax foreground color of the token**. NOT reverse-video, NOT the results-list `MatchHighlight` (lavender fg + bold + underline).
- **D-04:** **Every match occurrence visible in the viewport is highlighted**; the **specific opened match gets a brighter/stronger background block** to distinguish it. Requires highlighting all submatches on visible lines, not just the opened one.
- **D-05:** The two highlight intensities come from the Miami-1984 theme `Styles` — Claude's discretion to derive theme roles (a cyan/lavender background pair) legible on charcoal. Must follow the active theme (SC-1), never hardcoded (SC-5).
- **D-06:** **No special markdown rendering.** `.md`/`.markdown` render as plain Chroma-highlighted source like every other file type. No Glamour this phase. (Keeps line numbers aligned to ripgrep's match line.)
- **D-07:** Show a **line-number gutter** down the left; the **matched line's number is specially marked** (accent color and/or marker glyph). Exact marker styling is Claude's discretion, themed.
- **D-08:** **Binary / non-UTF8 / unlexable files** fall back to **plain text** (no syntax highlighting) rather than erroring; match highlighting + gutter still apply.
- **D-09:** **Very large / minified files** must **not freeze the UI.** Highlight only the viewport slice in a `tea.Cmd`; beyond a sane threshold, degrade gracefully (plain text and/or a notice). Exact threshold + degrade style is Claude's discretion within "never freeze."
- **D-10:** When the match is **near top/bottom of the file**, centering **clamps to file edges** (cannot scroll past line 1 or EOF) — match stays as centered as edges allow.

### Claude's Discretion
- Chroma integration mechanics: per-file lexer cache, viewport-only highlighting, byte→rune offset mapping for the match block, the `tea.Cmd` load/highlight pipeline.
- Exact theme roles/hex for the two match-highlight intensities (D-05) and the gutter/match-marker styling (D-07), tuned for legibility on charcoal.
- Large-file threshold and degrade strategy (D-09).
- How the preview reacts to selecting a *different* match in the *same* file (re-center) vs a new file (reload).

### Deferred Ideas (OUT OF SCOPE)
- **Glamour-rendered markdown view** — explicitly skipped (D-06). Breaks line-to-match alignment; would need a separate non-centered reading mode.
- **Live-follow / auto-preview as the results cursor moves** — rejected for this phase (D-01).
- **Left-click-to-open the preview** — Phase 6 (UI-02). Phase 3 builds the open path so Phase 6 binds click into it.
- **Next/prev-match navigation within the previewed file** — future enhancement, not required.
</user_constraints>

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| PRV-01 | User can view a syntax-highlighted preview of the selected file/match | Chroma v2 truecolour formatter (`terminal16m`) + custom Miami-1984 `chroma.Style` built via `chroma.NewStyleBuilder`; lexer chosen by `lexers.Match(filename)` with `lexers.Fallback` for unlexable/binary (D-08). Bubbles v2 `viewport` renders the highlighted lines. |
| PRV-02 | Preview centers on the matched line with surrounding context | `viewport.SetYOffset(matchLine0 - vp.Height()/2)` clamped to `[0, maxYOffset]` (viewport clamps internally too). `viewport.EnsureVisible` only *reveals*, it does NOT center — must compute the centered offset explicitly (Pitfall 4). Match line/col flows from `search.Match.LineNumber` (1-based) + `Submatches []ByteRange` (byte offsets) already on the selected result. |
</phase_requirements>

## Summary

Phase 3 turns the existing `internal/panes/preview.go` viewport shell into a syntax-highlighted, match-centered file viewer. Three findings dominate the plan:

1. **Bubbles v2 `viewport` already ships almost every feature this phase needs** — natively. It has `LeftGutterFunc` (gutter with line numbers + per-line marker), `SetHighlights([][]int)` + `HighlightStyle` + `SelectedHighlightStyle` (the exact dim-all/bright-active dual-intensity match contract from D-04), `EnsureVisible`, `StyleLineFunc`, and `SetYOffset`. **The planner should strongly prefer the viewport's built-ins over hand-rolling**, with one critical caveat below. *(VERIFIED: charm.land/bubbles/v2@v2.1.0/viewport/viewport.go, highlight.go)*

2. **The match-over-syntax compositing has a load-bearing landmine.** Both the viewport's `SetHighlights` path and a manual `lipgloss.StyleRanges` call render the highlighted span via `style.Render(ansi.Strip(substr))` — i.e. they **strip the Chroma foreground color inside the match span and re-render with only the highlight style.** If the highlight style is background-only (as D-03 requires "keep the token foreground"), the token's syntax color is **lost inside the match** and the matched text renders in the terminal default foreground over the accent background. The contract D-03 ("solid background block while keeping the token foreground") is therefore **not achievable with stock `StyleRanges`/`SetHighlights` as-is** — it requires either (a) accepting that the matched span loses its token fg (still legible: it becomes default-fg on accent-bg, the VS Code look is close), or (b) a custom per-line range painter that splices the background SGR into the existing ANSI run instead of stripping it. **This is the single biggest design decision for the planner to resolve** (see Pitfall 1 + Open Question 1). *(VERIFIED: charm.land/lipgloss/v2@v2.0.4/ranges.go, bubbles viewport highlight.go)*

3. **"Viewport-only highlighting" conflicts with correct lexing.** Chroma lexes a *string*; lexing only the visible slice in isolation produces wrong tokens for any multi-line construct (block comments `/* … */`, multi-line strings, heredocs) whose opening delimiter is above the slice. The honest tradeoff: **highlight per-line or per-visible-slice for speed (accepting occasional wrong colors at slice boundaries), OR lex the whole file once on load in a `tea.Cmd` and cache the colored lines (correct, and fine for normal files), and only fall back to viewport-only/plain for files past the large-file threshold (D-09).** The Chroma `terminal16m` formatter conveniently **resets ANSI at every line end and resumes on the next line**, so a fully-lexed file can be split on `\n` into self-contained colored lines and the viewport can slice them freely with no escape-state leakage. *(VERIFIED: chroma v2.27.0 formatters/tty_truecolour.go)*

**Primary recommendation:** Lex the **whole file once** on open inside a `tea.Cmd` using a custom Miami-1984 `chroma.Style` + the `terminal16m` truecolour formatter, split the result into per-line colored strings, and feed them to the Bubbles v2 `viewport` via `SetContentLines`. Use the viewport's native `LeftGutterFunc` for the gutter (D-07) and compute a centered `SetYOffset` for PRV-02. For the match block (D-03/D-04), do **not** use `viewport.SetHighlights` blindly — write a small per-line range painter (reusing the byte→rune discipline already proven in `internal/search/highlight.go`) so the planner controls whether the token foreground survives inside the match. For files past a size/min-line threshold, skip Chroma entirely (plain `FgText` lines + a `Banner` notice) to honor D-09's "never freeze."

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| Detect selection → trigger load | `internal/app` (Update/handleKey) | — | The selection seam (`m.selected`) lives in app.go:244-248; the load `tea.Cmd` must be emitted from that transition (D-01). |
| Read file bytes off disk | `tea.Cmd` (worker goroutine) | `internal/panes/preview` or new `internal/preview` pkg | I/O must never run in `Update` (SC-4). A pure read function returns a typed msg. |
| Lex + colorize (Chroma) | `tea.Cmd` (same worker) | new `internal/preview` (or `internal/highlight`) pkg | CPU-heavy lexing must run in the command, not Update (SC-4/D-09). |
| Custom Miami-1984 Chroma style | `internal/theme` | new preview pkg | SC-1 (follow active theme) + SC-5 (no raw hex in panes) ⇒ the chroma.Style is derived from `Theme`, belongs with the color source of truth. |
| Gutter + line numbers + match marker | `internal/panes/preview` (via viewport `LeftGutterFunc`) | `internal/theme` (Gutter/GutterMatchLine styles) | Pure render concern; consumes injected `Styles`. |
| Match background block (compositing) | `internal/panes/preview` + a per-line painter | reuse `internal/search/highlight.go` byte→rune logic | Painting over ANSI is render-tier; the byte→rune→cell mapping is already solved in search/highlight.go. |
| Center-on-match scroll | `internal/panes/preview` (viewport.SetYOffset) | — | Pure viewport math; clamps internally (D-10). |
| Theme roles (MatchVisible/MatchActive/Gutter/GutterMatchLine) | `internal/theme/styles.go` | — | SC-5: all color lives in the Styles factory. |

## Standard Stack

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| `charm.land/bubbles/v2` `viewport` | v2.1.0 (already a dep) | Scrollable preview pane: gutter, content slicing, scroll/clamp, optional native highlights | Already in `go.mod`; already the shell in `preview.go`. v2.1.0 viewport ships `LeftGutterFunc`, `SetHighlights`, `StyleLineFunc`, `EnsureVisible`, `SetContentLines`. *(VERIFIED: module cache)* |
| `charm.land/lipgloss/v2` | v2.0.4 (already a dep) | `StyleRanges`/`NewRange`/`Range`, `StyleRunes`, themed styles | Already a dep; provides the range-painting primitives the match block and the existing search highlighter use. *(VERIFIED)* |
| `github.com/alecthomas/chroma/v2` | **v2.27.0** (NEW — not yet in go.mod) | Syntax highlighting: lexers, custom style builder, `terminal16m` truecolour formatter | The de-facto pure-Go highlighter, already named as the approved highlighter in CLAUDE.md. `terminal16m` resets ANSI per line (slice-safe). *(VERIFIED: Go module proxy `go list -m`, v2.27.0 latest)* |
| `github.com/charmbracelet/x/ansi` | v0.11.7 (already a dep) | `Cut`, `TruncateWc`, `StringWidth`, `Strip` for cell-accurate truncation of long/minified lines | Already a dep; used by both `search/highlight.go` and the viewport internals. *(VERIFIED)* |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| stdlib `unicode/utf8` | stdlib | byte→rune offset conversion for the match span | Reuse the exact pattern in `search/highlight.go` (`utf8.RuneCountInString(line[:byteOffset])`). |
| stdlib `os` / `bufio` / `unicode/utf8.Valid` | stdlib | bounded file read + binary/non-UTF8 detection in the load `tea.Cmd` | Read in the command; detect non-UTF8 via `utf8.Valid` and/or a NUL-byte scan to pick the plaintext fallback (D-08). |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Whole-file lex once + cache colored lines | True viewport-only lex (lex just the visible slice each scroll) | Faster on huge files but produces **wrong colors at slice boundaries** for multi-line tokens (block comments/strings). Reserve for the large-file degrade path only. |
| Custom per-line match painter | `viewport.SetHighlights` (native dim-all + bright-active) | Native path is elegant and gives D-04 for free, BUT it strips the token fg inside the match (Pitfall 1) and expects byte offsets into the **whole content** (not per-result). Acceptable only if losing token-fg-in-match is OK. |
| `chroma.NewStyleBuilder` custom Miami style | A built-in chroma style (e.g. `styles.Get("monokai")`) | Built-in styles **violate SC-1** ("follows the active theme") — they ship an unrelated palette. Must build from `Theme`. |
| `terminal16m` (truecolour) formatter | `terminal256` / `terminal16` | Miami-1984 uses 24-bit hex; truecolour preserves it. The repo already renders truecolor (lipgloss hex). Use `terminal16m`. |
| Glamour markdown render | — | Explicitly out of scope (D-06). Do not import Glamour this phase. |

**Installation:**
```bash
GO111MODULE=on GOTOOLCHAIN=auto go get github.com/alecthomas/chroma/v2@v2.27.0
```
*(This pulls one transitive dep, `github.com/dlclark/regexp2/v2 v2.2.1`, used by Chroma's regex lexers — VERIFIED during research probe.)*

**Version verification:** `go list -m -versions github.com/alecthomas/chroma/v2` → latest is **v2.27.0** (2026 era; the alpha→2.27 range is on the proxy). The `go get` resolved cleanly from the official Go module proxy. *(VERIFIED: Go module proxy)*

## Package Legitimacy Audit

> slopcheck targets npm/PyPI, not the Go module ecosystem. For Go, the authoritative legitimacy signal is resolution via the Go module proxy + checksum DB (`sum.golang.org`), which `go get` enforces automatically and which committed `go.sum` entries lock. Chroma is additionally pre-vetted in CLAUDE.md as the project's chosen highlighter.

| Package | Registry | Age | Source Repo | Check | Disposition |
|---------|----------|-----|-------------|-------|-------------|
| `github.com/alecthomas/chroma/v2` | Go proxy + sum.golang.org | mature (v2 line 2021→2.27.0) | github.com/alecthomas/chroma | Resolved via proxy + checksum DB; named in CLAUDE.md | Approved |
| `github.com/dlclark/regexp2/v2` (transitive of chroma) | Go proxy + sum.golang.org | mature | github.com/dlclark/regexp2 | Pulled automatically by chroma; checksum-locked | Approved (transitive) |

**Packages removed:** none.
**Packages flagged:** none. The Go module proxy + `go.sum` checksum verification (already the project's supply-chain discipline per STATE.md "go.sum committed for supply-chain integrity") covers legitimacy; the planner should ensure `go.sum` is committed after `go get` (consistent with Phase 1).

## Architecture Patterns

### System Architecture Diagram

```
                         user presses Enter on a result row (D-01)
                                        │
                                        ▼
   internal/app/app.go handleKey ── m.selected = sel; m.hasSelected = true  (app.go:244-248)
   (Phase 6 will bind left-click into THIS SAME transition — D-02)
                                        │  emit load tea.Cmd carrying (path, lineNumber, submatches, innerW, innerH)
                                        ▼
   ┌──────────────────── tea.Cmd worker (off the Update loop — SC-4) ──────────────────┐
   │  1. os.ReadFile(path) bounded read              ── read error ──► PreviewErrMsg     │
   │  2. utf8.Valid / NUL scan  ──► binary/non-UTF8 ──► plaintext path (D-08)            │
   │  3. size / line-count check ──► over threshold ──► plain FgText lines (D-09)        │
   │  4. lexer = lexers.Match(filename) ?? lexers.Fallback                               │
   │  5. it, _ := lexer.Tokenise(nil, content)                                           │
   │  6. formatters.TTY16m.Format(buf, miamiStyle, it)   (resets ANSI per line)          │
   │  7. split colored output on "\n" → []string coloredLines                            │
   └──────────────────────────────────┬─────────────────────────────────────────────────┘
                                        │  PreviewLoadedMsg{ lines, lineNumber, submatches, lexed bool, notice }
                                        ▼
   internal/app Update ── (optional stale-guard: latest-selection-wins) ──► m.preview.SetContentLines(...)
                                        │
                                        ▼
   internal/panes/preview.go
     • viewport.SetContentLines(coloredLines)
     • viewport.LeftGutterFunc = gutter(styles, matchLine0)        (D-07 number + marker)
     • per-line match painter over visible slice                    (D-03/D-04 background block)
     • viewport.SetYOffset(matchLine0 - vp.Height()/2)  clamp [0,max] (PRV-02 center, D-10)
                                        │
                                        ▼
                       View(focused) → bordered pane → terminal
```

### Recommended Project Structure
```
internal/
├── preview/                 # NEW: pure, testable highlight + load helpers
│   ├── load.go              # ReadAndHighlight(path,filename,w,h,threshold) → typed result (pure-ish; I/O isolated)
│   ├── chromastyle.go       # MiamiChromaStyle(theme.Theme) *chroma.Style  (SC-1 theme-derived)
│   └── load_test.go         # table tests: go/md/binary/large/missing
├── panes/
│   └── preview.go           # EXTEND: SetContentLines + gutter + center + match painter
├── theme/
│   └── styles.go            # EXTEND: MatchVisible, MatchActive, Gutter, GutterMatchLine roles
└── app/
    └── app.go               # EXTEND: emit load tea.Cmd on the m.selected transition; handle PreviewLoadedMsg/PreviewErrMsg
```
*(Putting the chroma.Style builder in a new `internal/preview` pkg that imports `internal/theme` keeps panes free of raw hex — SC-5 — while still deriving every color from the active `Theme`. The planner may alternatively place `MiamiChromaStyle` in `internal/theme`; either satisfies SC-1/SC-5. Document the choice.)*

### Pattern 1: Whole-file lex once → per-line colored slices (the safe default)
**What:** On open, lex the entire file and produce one ANSI-colored string per source line, cached for the life of the open file.
**When to use:** Every file under the large-file threshold (the common case).
**Why it's correct:** Chroma's `terminal16m` formatter resets SGR at each `\n` and re-emits it on the next line, so splitting on `\n` yields self-contained colored lines the viewport can slice with no escape leakage. Lexing the whole file (not a slice) is the only way multi-line tokens (block comments, strings) get correct colors.
```go
// Source: VERIFIED against chroma v2.27.0 formatters/tty_truecolour.go (per-line reset)
//         and lexers/lexers.go (Match/Fallback)
import (
    "bytes"
    "github.com/alecthomas/chroma/v2/formatters"
    "github.com/alecthomas/chroma/v2/lexers"
)

func highlightFile(content, filename string, style *chroma.Style) ([]string, bool) {
    lexer := lexers.Match(filename)   // by filename/extension
    if lexer == nil {
        lexer = lexers.Analyse(content) // content sniff fallback
    }
    lexed := lexer != nil
    if lexer == nil {
        lexer = lexers.Fallback        // plaintext (D-08)
    }
    it, err := lexer.Tokenise(nil, content)
    if err != nil {
        return strings.Split(content, "\n"), false
    }
    var buf bytes.Buffer
    if err := formatters.TTY16m.Format(&buf, style, it); err != nil {
        return strings.Split(content, "\n"), false
    }
    return strings.Split(buf.String(), "\n"), lexed // one colored string per line
}
```

### Pattern 2: Custom Miami-1984 Chroma style (SC-1, theme-following)
**What:** Build a `*chroma.Style` whose token colors come from the active `theme.Theme`, not a stock palette.
**When to use:** Always — this is the only SC-1-compliant way to highlight.
```go
// Source: VERIFIED against chroma v2.27.0 style.go (NewStyleBuilder/Add/Build) + chroma/v2 root TokenType consts
import "github.com/alecthomas/chroma/v2"

func MiamiChromaStyle(t theme.Theme) *chroma.Style {
    hex := func(c color.Color) string { return lipgloss.Color-to-"#rrggbb"(c) } // helper: render color.Color to hex
    b := chroma.NewStyleBuilder("miami1984")
    b.Add(chroma.Background, "bg:"+hex(t.BgCharcoal))           // surface matches the pane
    b.Add(chroma.Text, hex(t.FgText))
    b.Add(chroma.Keyword, hex(t.AccentLavender))
    b.Add(chroma.Operator, hex(t.AccentLavender))
    b.Add(chroma.NameFunction, hex(t.AccentCyan))
    b.Add(chroma.NameClass, hex(t.AccentCyan))
    b.Add(chroma.LiteralString, "#...")                         // pastel pink derived from SunsetPink (UI-SPEC)
    b.Add(chroma.Comment, hex(t.BorderMuted)+" italic")
    s, _ := b.Build()
    return s
}
```
*Token-type constants are exported from the `chroma` package root (`chroma.Keyword`, `chroma.Comment`, `chroma.NameFunction`, `chroma.LiteralString`, `chroma.Background`, `chroma.Text`, etc.). `Add` takes a Pygments-format entry string (e.g. `"#b794f6 bold"` or `"bg:#0d0a14"`). Derive every color from `theme.Theme` — no literal hex except as the documented anchors from the UI-SPEC, ideally expressed as `theme.Theme` fields so SC-5 holds.* *(VERIFIED: style.go AddAll/Add signatures; CITED: Pygments style-entry format)*

### Pattern 3: Native viewport gutter (D-07)
**What:** Use `viewport.LeftGutterFunc` to render right-aligned line numbers + a marker glyph on the matched line.
```go
// Source: VERIFIED against bubbles v2.1.0 viewport.go (GutterFunc/GutterContext)
p.vp.LeftGutterFunc = func(ctx viewport.GutterContext) string {
    if ctx.Soft || ctx.Index >= ctx.TotalLines {
        return styles.Gutter.Render(strings.Repeat(" ", gutterWidth))
    }
    n := ctx.Index + 1 // GutterContext.Index is 0-based; line numbers are 1-based
    if n == matchLine1 {
        return styles.GutterMatchLine.Render(fmt.Sprintf("%*d▸ ", gutterWidth-2, n))
    }
    return styles.Gutter.Render(fmt.Sprintf("%*d  ", gutterWidth-2, n))
}
```
*The gutter's rendered width MUST be constant across all lines (the GutterFunc doc requires it) or columns misalign — reserve the marker column on every line (blank when not the match). The `Soft` branch matters only if `SoftWrap` is on; this phase keeps SoftWrap **off** (no soft-wrap per UI-SPEC) so the `Soft` case won't fire, but handle it defensively.* *(VERIFIED)*

### Pattern 4: Center-on-match scroll (PRV-02, D-10)
**What:** Place the matched line at the vertical middle, clamped to file edges.
```go
// Source: VERIFIED against bubbles v2.1.0 viewport.go (SetYOffset clamps to [0,maxYOffset])
matchLine0 := match.LineNumber - 1            // viewport offsets are 0-based
target := matchLine0 - p.vp.Height()/2        // UI-SPEC: floor(viewportHeight/2)
p.vp.SetYOffset(target)                        // SetYOffset clamps internally (D-10 edge-clamp is automatic)
```
*Do NOT use `viewport.EnsureVisible` for centering — it only scrolls when the line is **out of view** and parks it at the top edge, not the middle (Pitfall 4). `SetYOffset` already `clamp`s to `[0, maxYOffset()]`, so D-10's "can't scroll past line 1 or EOF" is handled by the viewport itself.* *(VERIFIED)*

### Anti-Patterns to Avoid
- **Lexing the visible slice in isolation** for the normal path — wrong colors for multi-line tokens. Lex the whole file once; reserve slice/plain rendering for the large-file degrade path. *(VERIFIED via chroma tokeniser semantics)*
- **Calling `viewport.SetHighlights` and assuming D-03 holds** — it strips the token foreground inside the match (Pitfall 1).
- **Importing a built-in Chroma style** (`monokai`, etc.) — violates SC-1.
- **Reading the file or lexing in `Update`** — violates SC-4/D-09. Always in a `tea.Cmd`.
- **Hardcoding hex in `preview.go`** — SC-5. All color via `Styles` + the theme-derived chroma style.
- **Using `viewport.SetContent(strings.Join(lines,"\n"))`** when you already have per-line slices — prefer `viewport.SetContentLines([]string)` (avoids a join+resplit and is the v2.1.0 API). *(VERIFIED: SetContentLines exists)*

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Scrollable viewport with clamp | Custom scroll/offset math | `viewport` v2.1.0 (`SetYOffset`, `ScrollDown`, `maxYOffset` clamp) | Already a dep + the shell; clamping (D-10) is built in. |
| Line-number gutter | Manual per-line string prefixing | `viewport.LeftGutterFunc` | Native, kept stable across horizontal scroll, width-consistent contract. |
| Syntax tokenizing | Any Go regex/lexer | Chroma `lexers.Match` + `Tokenise` | CLAUDE.md mandate; hundreds of language lexers. |
| ANSI-color emission | Hand-built SGR escapes | Chroma `formatters.TTY16m` | Correct truecolour SGR + per-line reset (slice-safe). |
| Cell-accurate truncation of long/minified lines | `s[:n]` byte slicing | `ansi.TruncateWc` / `ansi.Cut` (already used in search/highlight.go) | Multibyte + ANSI-aware; byte slicing corrupts escapes and CJK width. |
| byte→rune offset mapping for the match span | Re-derive offset math | Reuse `search/highlight.go` `HighlightLine` pattern (`utf8.RuneCountInString(line[:b])`) | Already solved + table-tested for ASCII/CJK/tab/truncation. |
| Binary detection | Custom heuristics | `utf8.Valid(bytes)` + NUL-byte scan | Stdlib; matches the rg `lines.bytes` non-UTF8 signal already modeled in `message.go`. |

**Key insight:** The viewport in bubbles v2.1.0 is far more capable than the v1 viewport most training data describes — it has gutter, highlight, and style-line hooks. The phase is mostly *wiring* (file-load `tea.Cmd` + theme-derived chroma style + center math + a careful match painter), not building primitives.

## Common Pitfalls

### Pitfall 1: `StyleRanges` / `SetHighlights` strips the token foreground inside the match (BREAKS D-03 literally)
**What goes wrong:** Both `lipgloss.StyleRanges` and the viewport's `SetHighlights` render a highlighted span as `rng.Style.Render(ansi.Strip(substr))`. The `ansi.Strip` removes the Chroma SGR from the matched substring, then re-renders it with ONLY the highlight style. If `MatchActive`/`MatchVisible` are background-only (per D-03 "keep the token foreground"), the matched text loses its syntax color and shows in the terminal default foreground over the accent background.
**Why it happens:** `StyleRanges` is built for highlighting *plain* text (search-in-text), not for compositing a background over already-colored text.
**How to avoid:** Decide the contract explicitly (Open Question 1):
  - **Option A (simplest, recommended for MVP):** Accept that the matched span renders default-fg-on-accent-bg. This is still distinct and legible (it IS the VS Code selection look) and arguably satisfies SC-3 ("legible over any syntax color") because the token color is replaced by a known-legible fg. It slightly relaxes D-03's "keep the token foreground" but keeps the background-block intent. **Flag this to the user via discuss-phase.**
  - **Option B (faithful to D-03):** Write a per-line painter that locates the match cell-range and **injects** the background SGR (`\033[48;2;r;g;bm … \033[49m`) around the existing colored run without stripping the foreground. More code; needs careful handling of resets emitted by Chroma mid-line. Reuse the byte→rune→cell mapping from `search/highlight.go`.
**Warning signs:** In a golden/teatest snapshot, the matched word appears in plain off-white over the accent block while surrounding tokens keep their colors. *(VERIFIED: lipgloss ranges.go line 26 `rng.Style.Render(ansi.Cut(stripped,...))`; viewport highlight.go uses `lipgloss.StyleRanges`.)*

### Pitfall 2: Viewport-only lexing miscolors multi-line tokens
**What goes wrong:** Lexing just the visible slice colors a line that is *inside* a block comment as if it were code (the `/*` opener is off-screen above).
**How to avoid:** Lex the whole file once (Pattern 1). Reserve true slice-lexing for the large-file degrade path, where wrong boundary colors are an accepted tradeoff for not freezing.
**Warning signs:** Scrolling changes the color of a line that didn't change.

### Pitfall 3: byte vs rune vs cell offsets for the match span (the recurring repo landmine)
**What goes wrong:** `search.Match.Submatches` are **byte** offsets into `Match.Line` (the single matched line as rg reported it), NOT rune indices and NOT cell columns. Painting at byte offsets shifts the highlight right by N on any line with N multibyte runes before the match — exactly the bug `search/highlight.go` was written to fix.
**How to avoid:** Convert byte→rune with `utf8.RuneCountInString(line[:byteOffset])`, then to cells via the `ansi`/displaywidth path (already in `highlight.go`). Also handle the tab-expansion shift (`shiftForTabs` in highlight.go) consistently with how the previewed line is rendered. Note: submatch offsets are relative to *that line's bytes*, while the viewport's native `SetHighlights` wants offsets into the **whole file content** — another reason to prefer a per-line painter keyed off `LineNumber`.
**Warning signs:** Highlight block is offset to the right on lines containing accented chars/CJK/tabs. *(VERIFIED: message.go ByteRange doc + highlight.go.)*

### Pitfall 4: `EnsureVisible` does not center
**What goes wrong:** Using `viewport.EnsureVisible(line,…)` (or relying on `SetHighlights`'s internal `showHighlight`→`EnsureVisible`) for PRV-02. `EnsureVisible` only scrolls when the line is outside the viewport and lands it at the **top** edge, not the middle — fails "centers on the matched line."
**How to avoid:** Compute `SetYOffset(matchLine0 - Height()/2)` (Pattern 4). *(VERIFIED: viewport.go EnsureVisible body.)*

### Pitfall 5: Border already subtracted — do NOT re-subtract (carried from Phase 1/2)
**What goes wrong:** `app.relayout()` feeds the preview `RightInnerWidth`/`BodyInnerHeight` with the border already removed (`computeLayout`). Re-subtracting in `preview.go` shrinks the pane.
**How to avoid:** Treat `p.width`/`p.height` as inner dimensions; pass straight to `vp.SetWidth/SetHeight` (preview.go already does this). Use `p.height` (inner) as the viewport height for centering math. *(VERIFIED: app.go:414-415, preview.go SetWidth/SetHeight comments.)*

### Pitfall 6: Stale slow load painting over a newer selection
**What goes wrong:** If a slow large-file load is in flight and the user selects a different result, the late `PreviewLoadedMsg` could overwrite the newer content.
**How to avoid:** D-01 makes this rare (explicit open only), but an epoch/"latest-selection-wins" guard mirroring the Phase 2 search epoch (`search.message.go`) is cheap insurance. Carry a `previewEpoch` bumped on each open; drop a `PreviewLoadedMsg` whose epoch != current. Claude's discretion (CONTEXT.md) whether to include — recommended for robustness on large files. *(VERIFIED: epoch pattern in app.go searchEpoch + message.go.)*

### Pitfall 7: Large-file freeze from lexing minified JS/JSON
**What goes wrong:** A 5 MB single-line minified bundle handed to Chroma can take seconds — frozen UI even inside a `tea.Cmd` if the result is then painted naively, and huge memory for the token slice.
**How to avoid:** Size/line-length threshold check BEFORE lexing (D-09): if `len(content) > maxBytes` OR longest line > maxLineLen, skip Chroma entirely → plain `FgText` lines + the "Large file — showing plain text." `Banner` notice (UI-SPEC copy). Threshold is Claude's discretion (suggest ~256 KB-1 MB and/or any line > a few thousand cells). *(CITED: UI-SPEC §Copywriting "Large/minified degrade"; D-09.)*

## Code Examples

### Reading + classifying a file in the load `tea.Cmd` (D-08/D-09)
```go
// Source: stdlib; mirrors message.go's non-UTF8 (lines.bytes) modeling
func loadPreviewCmd(epoch int, m search.Match, innerW, innerH int, style *chroma.Style) tea.Cmd {
    return func() tea.Msg {
        b, err := os.ReadFile(m.Path)
        if err != nil {
            return PreviewErrMsg{Epoch: epoch} // "Couldn't open this file." (UI-SPEC)
        }
        if len(b) > maxBytes {                  // D-09 degrade
            return PreviewLoadedMsg{Epoch: epoch, Lines: splitPlain(b), LineNumber: m.LineNumber,
                Submatches: m.Submatches, Notice: noticeLarge}
        }
        if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 { // D-08 binary/non-UTF8
            return PreviewLoadedMsg{Epoch: epoch, Lines: splitPlain(b), LineNumber: m.LineNumber,
                Submatches: m.Submatches, Notice: noticeBinary}
        }
        lines, lexed := highlightFile(string(b), filepath.Base(m.Path), style) // Pattern 1
        return PreviewLoadedMsg{Epoch: epoch, Lines: lines, LineNumber: m.LineNumber,
            Submatches: m.Submatches, Lexed: lexed}
    }
}
```

### Emitting the load from the existing selection seam (app.go:244-248, D-01/D-02)
```go
// EXTEND the existing Submit case so left-click (Phase 6) can reuse selectAndLoad().
case key.Matches(msg, m.keys.Submit):
    if sel, ok := m.results.SelectedMatch(); ok {
        m.selected, m.hasSelected = sel, true
        m.previewEpoch++
        return m, loadPreviewCmd(m.previewEpoch, sel, m.preview.InnerW(), m.preview.InnerH(), m.chromaStyle)
    }
    return m, nil
```

## Runtime State Inventory

> Phase 3 is a greenfield feature pane (new code + extending existing seams), not a rename/refactor/migration. No stored data, live-service config, OS-registered state, secrets, or build artifacts carry phase-specific strings to migrate.

- **Stored data:** None — preview is read-only; no persistence touched (persistence is Phase 4).
- **Live service config:** None.
- **OS-registered state:** None.
- **Secrets/env vars:** None.
- **Build artifacts / installed packages:** One NEW Go dependency (`chroma/v2` + transitive `regexp2/v2`) added to `go.mod`/`go.sum`. After `go get`, commit `go.sum` (matches Phase 1 supply-chain discipline). No stale artifacts.

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Bubbles v1 viewport (content string only, no gutter/highlight) | Bubbles v2.1.0 viewport with `LeftGutterFunc`, `SetHighlights`, `SetContentLines`, `StyleLineFunc`, `EnsureVisible` | v2 line | Most "build a gutter / build highlight" advice in training data is obsolete; use natives. |
| Chroma `quick.Highlight` (writes to a Writer with named style strings) | Direct `lexers.Match` + `lexer.Tokenise` + `formatters.TTY16m.Format` with a **custom** `*chroma.Style` | n/a (always available) | The named-style `quick` path can't follow the active theme (SC-1); build the style object. |

**Deprecated/outdated:**
- Do NOT use the v1 `viewport.Model` API shapes from training memory (e.g. `viewport.New(w,h)` positional ctor) — v2 uses `viewport.New(opts ...Option)` with `WithWidth/WithHeight`, and `SetWidth/SetHeight` setters (preview.go already uses the v2 form). *(VERIFIED.)*

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|-------|---------|---------------|
| A1 | Accepting "match span loses token fg" (Option A, Pitfall 1) is acceptable to the user despite D-03's "keep the token foreground" literal wording | Pitfall 1 / Open Q1 | If user insists on faithful D-03, planner must budget the custom SGR-injecting painter (Option B) — more tasks. **Confirm in discuss-phase.** |
| A2 | Whole-file lex-once is fast enough for normal files; only files past the threshold need the plain degrade | Pattern 1 / Pitfall 7 | If common files are huge, more aggressive lazy strategy needed. Low risk for a search tool over source trees. |
| A3 | The custom Miami chroma style + `terminal16m` truecolour is the SC-1-correct route (vs mapping a built-in) | Pattern 2 | None material — this is the only theme-following option. |
| A4 | Large-file threshold ~256 KB-1 MB / very-long-line cap is "sane" (D-09 discretion) | Pitfall 7 | Threshold is tunable; wrong value only affects when degrade kicks in, never correctness. |
| A5 | A `color.Color`→`#rrggbb` hex helper is needed to feed Chroma `Add(...)` Pygments strings (Theme stores `color.Color`) | Pattern 2 | Trivial; `lipgloss`/`go-colorful` can render hex. Planner must add the helper. |

## Open Questions (RESOLVED)

1. **D-03 fidelity vs. `StyleRanges` foreground-stripping (HIGH priority).**
   - What we know: stock `StyleRanges`/`SetHighlights` strip the Chroma fg inside the match (VERIFIED).
   - What's unclear: whether the user accepts the matched span rendering in default-fg-on-accent-bg (Option A) or requires the token fg preserved under the block (Option B, custom painter).
   - **RESOLVED: Option B (custom painter).** User confirmed during plan-phase (2026-06-22) that keeping the token foreground under the accent block is non-negotiable per D-03 as written. Implemented in 03-02 Task 3 (custom SGR-injecting per-line painter; stock `SetHighlights`/`StyleRanges`/`StyleRunes` explicitly forbidden for the match span; reuses only the byte→rune→cell math from `search/highlight.go`).

2. **Whether to use the viewport's native `SetHighlights` dual-intensity path at all.**
   - What we know: it gives D-04 (dim-all + bright-active) for free but (a) strips fg per Q1 and (b) takes whole-content byte offsets, not per-result line offsets.
   - **RESOLVED: No — custom per-line painter.** Consequent to Q1=Option B, the native `SetHighlights` path is not used; the custom painter keyed off `match.LineNumber` + visible-line submatch scanning supplies both dim and bright intensities (03-02 Task 2 theme roles + Task 3 painter).

3. **Re-highlighting all visible occurrences (D-04) requires per-line submatch data, but `search.Match` only carries submatches for the matched line.**
   - What we know: `search.Match` has submatches for one line; D-04 wants every occurrence on every visible line highlighted.
   - **RESOLVED: Client-side scan of visible lines.** 03-02 Task 3 scans only the visible viewport lines for the query term to paint dim-intensity blocks, reserving the bright block for the opened submatch — cheap and avoids re-running rg.

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|------------|------------|-----------|---------|----------|
| Go toolchain | build | ✓ | go1.25.0 | — |
| `chroma/v2` module | syntax highlighting | ✓ (resolves via proxy) | v2.27.0 | plaintext lexer if unavailable (it's a normal go.mod dep) |
| bubbles v2.1.0 viewport | preview pane | ✓ (already in go.mod) | v2.1.0 | — |
| ripgrep (`rg`) | upstream search (Phase 2) | n/a for this phase | — | Phase 3 consumes `search.Match` already produced; does not invoke rg |

**Missing dependencies with no fallback:** none.
**Missing dependencies with fallback:** none (chroma is a standard go.mod add).

## Validation Architecture

### Test Framework
| Property | Value |
|----------|-------|
| Framework | Go `testing` + `github.com/charmbracelet/x/exp/teatest/v2` (already a dep) + golden snapshots (`x/exp/golden` already transitively present) |
| Config file | none — `go test ./...` |
| Quick run command | `GO111MODULE=on GOTOOLCHAIN=auto go test ./internal/preview/ ./internal/panes/ -run Preview -count=1` |
| Full suite command | `GO111MODULE=on GOTOOLCHAIN=auto go test ./... -count=1` |

*Repo pattern (VERIFIED in `internal/app/results_stream_test.go`): a synchronous `driver` steps the root `Model` through `Update(msg)` and reads `m.View().Content`, injecting canned messages so no real subprocess runs. Phase 3 should drive the preview the same way: inject a canned `PreviewLoadedMsg` and assert the rendered viewport content — NO real file I/O or rg in unit tests.*

### Phase Requirements → Test Map
| Req / SC | Behavior | Test Type | Automated Command | File Exists? |
|----------|----------|-----------|-------------------|-------------|
| PRV-01 / SC-1 | Selecting a result renders the file with theme-following syntax colors | unit (golden) | `go test ./internal/preview -run TestHighlightFile_Go -count=1` | ❌ Wave 0 |
| PRV-01 / SC-1 | Active theme drives colors (custom chroma style, no stock palette) | unit | `go test ./internal/preview -run TestMiamiChromaStyle -count=1` | ❌ Wave 0 |
| PRV-02 / SC-2 | Viewport centers on the matched line; context above/below visible | unit | `go test ./internal/panes -run TestPreviewCenterOnMatch -count=1` | ❌ Wave 0 |
| D-10 | Center clamps at file top and bottom (no scroll past line 1/EOF) | unit | `go test ./internal/panes -run TestPreviewCenterClamp -count=1` | ❌ Wave 0 |
| SC-3 / D-03/D-04 | Matched span carries the accent background block; opened match brighter than other visible occurrences | unit (golden) | `go test ./internal/panes -run TestPreviewMatchBlock -count=1` | ❌ Wave 0 |
| D-07 | Gutter shows right-aligned line numbers; matched line marked | unit (golden) | `go test ./internal/panes -run TestPreviewGutter -count=1` | ❌ Wave 0 |
| D-08 | Binary/non-UTF8/unlexable → plain text + notice, gutter+match still apply | unit | `go test ./internal/preview -run TestLoad_Binary -count=1` | ❌ Wave 0 |
| D-09 / SC-4 | Large/minified file degrades to plain text + notice; load runs in a tea.Cmd (no Update I/O) | unit | `go test ./internal/preview -run TestLoad_LargeDegrade -count=1` | ❌ Wave 0 |
| SC-4 | File read + highlight happen in a tea.Cmd, not Update (assert Update emits a Cmd, returns fast) | unit (driver) | `go test ./internal/app -run TestPreviewLoadIsCommand -count=1` | ❌ Wave 0 |
| SC-5 | No raw hex in `internal/panes/preview.go` | unit (existing guard) | `go test ./internal/theme -run TestNoRawHexInPanes -count=1` | ✅ exists (extend its scan to preview.go) |
| Error | Read error → "Couldn't open this file." copy | unit | `go test ./internal/panes -run TestPreviewError -count=1` | ❌ Wave 0 |

### Sampling Rate
- **Per task commit:** `go test ./internal/preview ./internal/panes -count=1`
- **Per wave merge:** `go test ./... -count=1`
- **Phase gate:** Full suite green before `/gsd:verify-work`.

### Wave 0 Gaps
- [ ] `internal/preview/load_test.go` — covers PRV-01, D-08, D-09 (highlightFile + classify)
- [ ] `internal/preview/chromastyle_test.go` — covers SC-1 (MiamiChromaStyle derives from Theme)
- [ ] `internal/panes/preview_test.go` — covers PRV-02, D-03, D-04, D-07, D-10, error copy (golden snapshots)
- [ ] `internal/app/preview_load_test.go` — covers SC-4 (Update emits load Cmd on selection; stale-epoch guard if adopted)
- [ ] Extend existing `TestNoRawHexInPanes` (in `internal/theme/styles_test.go`) so its file scan includes `preview.go` post-implementation (SC-5)
- [ ] Verify golden update flow used in repo (look for `-update` flag pattern in `x/exp/golden`); seed golden files in Wave 0 as RED, fill GREEN on implement.

## Security Domain

> Phase 3 is a read-only, local-filesystem feature. No auth/session/access-control/crypto surfaces. The only relevant ASVS-adjacent concern is input handling.

| ASVS Category | Applies | Standard Control |
|---------------|---------|-----------------|
| V5 Input Validation | yes (file content) | Treat file bytes as untrusted display data: detect non-UTF8/binary and route to plaintext (D-08); cell-truncate long lines (`ansi.TruncateWc`) so a crafted minified/long line cannot break rendering or freeze the UI (D-09). Chroma output is ANSI we generate — fine — but raw file bytes are never written to the terminal unsanitized (the plaintext path renders bytes as text via lipgloss/viewport, which width-measures and truncates). |
| V6 Cryptography | no | — |

| Threat Pattern | STRIDE | Mitigation |
|----------------|--------|------------|
| Malicious file with embedded ANSI escapes shown raw could spoof UI / move cursor | Tampering/Spoofing | The plaintext degrade path must render bytes as data (lipgloss `Render` / viewport content measures width and does not pass through raw control sequences uninterpreted as positioning). Confirm the plain path strips or neutralizes control bytes; `utf8.Valid` + NUL check catches most binary, but a UTF-8 file with embedded `\033[` sequences is valid text — consider stripping C0/ANSI from the plaintext path before display. |
| Huge/minified file DoS (freeze) | Denial of Service | Size/line threshold → plain degrade in a `tea.Cmd` (D-09, Pitfall 7). |

*Recommend the planner add a small "strip raw ANSI/control bytes from displayed file text" step on the plaintext path (the Chroma path already controls all SGR). Low effort, closes the embedded-escape spoofing vector.*

## Sources

### Primary (HIGH confidence)
- `charm.land/bubbles/v2@v2.1.0/viewport/viewport.go` + `highlight.go` + `keymap.go` (module cache) — full viewport API: `New(opts)`, `SetContent`, `SetContentLines`, `SetYOffset`/`YOffset`, `Height`/`Width`, `EnsureVisible`, `SetHighlights`/`HighlightStyle`/`SelectedHighlightStyle`/`HighlightNext`, `LeftGutterFunc`/`GutterFunc`/`GutterContext`, `StyleLineFunc`, `maxYOffset` clamp, View order (styleLines→highlightLines→gutter).
- `charm.land/lipgloss/v2@v2.0.4/ranges.go` + `runes.go` — `StyleRanges`/`NewRange`/`Range` (foreground-stripping behavior confirmed), `StyleRunes`.
- `github.com/alecthomas/chroma/v2@v2.27.0` — `style.go` (`NewStyleBuilder`/`Add`/`AddAll`/`Build`/`MustNewStyle`), `lexers/lexers.go` (`Match`/`Get`/`Analyse`/`Fallback`/`PlaintextRules`), `formatters/tty_truecolour.go` (`TTY16m`/`terminal16m`, per-line ANSI reset), `formatters/api.go` (registry), `quick/quick.go`, `iterator.go`/`coalesce.go`.
- `github.com/charmbracelet/x/ansi@v0.11.7/truncate.go` + `width.go` — `Cut`, `TruncateWc`, `StringWidth`, `Strip`.
- Go module proxy (`go list -m -versions github.com/alecthomas/chroma/v2`) — latest v2.27.0; clean resolution + checksum.
- Repo source: `internal/app/app.go` (selection seam :244-248, resize fan-out :414-415, epoch pattern), `internal/panes/preview.go` (viewport shell), `internal/search/message.go` (`Match`/`ByteRange` byte-offset contract), `internal/search/highlight.go` (`HighlightLine` byte→rune→cell + tab shift + `TruncateWc`), `internal/theme/styles.go`+`theme.go` (Styles factory, Miami palette), `internal/panes/results.go` (`SelectedMatch`), `internal/app/results_stream_test.go` (teatest `driver` pattern).

### Secondary (MEDIUM confidence)
- Pygments style-entry string format used by `chroma.StyleBuilder.Add` (`"#rrggbb bold italic"`, `"bg:#rrggbb"`) — standard Chroma/Pygments convention; CITED from chroma style.go usage, not separately fetched.

### Tertiary (LOW confidence)
- Exact large-file threshold values (D-09 discretion) — no authoritative source; tuning recommendation only.

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH — every API verified against the actual module cache for the pinned versions.
- Architecture (viewport-native gutter/highlight, whole-file lex, center math): HIGH — read the viewport and chroma source directly.
- Compositing landmine (Pitfall 1): HIGH — confirmed by reading `lipgloss/ranges.go` and viewport `highlight.go` line by line.
- Match-occurrence data (Open Q3): MEDIUM — `search.Match` shape verified, but D-04's "all visible occurrences" needs a client-side strategy decision.
- Large-file thresholds: LOW — discretionary tuning.

**Research date:** 2026-06-22
**Valid until:** 2026-07-22 (charm v2 + chroma are stable; ~30 days)
