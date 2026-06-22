# Phase 03: Preview Pane - Pattern Map

**Mapped:** 2026-06-22
**Files analyzed:** 7 (4 created, 3 modified)
**Analogs found:** 7 / 7 (every new/modified file has a strong in-repo analog)

> Every pattern below is extracted from the **live codebase**, not from RESEARCH.md examples. Where RESEARCH and the live code agree, the live code wins. The planner should copy these real signatures, not invent shapes.

---

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match Quality |
|-------------------|------|-----------|----------------|---------------|
| `internal/preview/load.go` (NEW) | service (pure load+highlight helper) | file-I/O + transform | `internal/search/stream.go` (tea.Cmd I/O off Update) + `internal/search/message.go` (typed msg contract) | role-match (I/O-in-Cmd + typed msg) |
| `internal/preview/chromastyle.go` (NEW) | utility / factory | transform (Theme → chroma.Style) | `internal/theme/styles.go` `NewStyles(Theme)` factory | role-match (Theme-derived factory) |
| `internal/panes/preview.go` (MODIFY) | component (Bubble Tea v2 pane) | request-response (render visible slice) | `internal/panes/results.go` (viewport-less list pane) + existing `preview.go` shell | exact (sibling pane + the file itself) |
| `internal/theme/styles.go` (MODIFY) | config (style factory) | transform | itself — the Phase 2 role-add diff (`MatchHighlight` etc.) | exact (same file, same edit shape) |
| `internal/app/app.go` (MODIFY) | controller (root MVU) | event-driven (msg routing) | itself — the Phase 2 search slice (`launchSearch`/epoch/`WaitForMsg` wiring) | exact (same file, same pattern) |
| `internal/preview/load_test.go` + `internal/panes/preview_test.go` (NEW) | test | — | `internal/panes/results_layout_test.go` (View golden) + `internal/search/highlight_test.go` (pure table) | exact |
| `internal/app/preview_load_test.go` (NEW) | test (driver) | — | `internal/app/results_stream_test.go` (`driver`/`step`/`pump`) | exact |

---

## Pattern Assignments

### `internal/panes/preview.go` (component, request-response) — MODIFY

**Analog A (the file itself):** the existing shell already has the field shape, the resize fan-out, and the `View(focused)` border-only contract. Extend, do not rewrite.

**Current struct + constructor** (`internal/panes/preview.go:13-26`):
```go
type Preview struct {
	styles theme.Styles
	vp     viewport.Model
	width  int
	height int
}

func NewPreview(s theme.Styles) Preview {
	vp := viewport.New()
	vp.SetContent(s.Base.Render("Select a result to preview.")) // empty-state copy — keep VERBATIM
	return Preview{styles: s, vp: vp}
}
```
*Planner: ADD fields for loaded state (e.g. `lines []string`, `matchLine int` (1-based), `submatches []search.ByteRange`, `notice string`, `lexed bool`). Add a `Load(...)`/`SetContent(...)` method the app calls on `PreviewLoadedMsg`. The empty-state string `"Select a result to preview."` is contractual (UI-SPEC §Copywriting) — do not change it.*

**Resize fan-out — treat width/height as INNER dims, pass straight through** (`internal/panes/preview.go:30-43`, RESEARCH Pitfall 5):
```go
func (p *Preview) SetWidth(w int) {
	p.width = w
	if w > 0 {
		p.vp.SetWidth(w) // border already subtracted by computeLayout — do NOT re-subtract
	}
}
func (p *Preview) SetHeight(h int) {
	p.height = h
	if h > 0 {
		p.vp.SetHeight(h)
	}
}
```
*Planner: `p.height` IS the viewport inner height — use it directly for the center-on-match math `SetYOffset(matchLine0 - p.vp.Height()/2)`. There is currently NO `InnerW()/InnerH()` accessor (RESEARCH §"Code Examples" assumes one) — the app reads inner dims from `computeLayout` (`lay.RightInnerWidth`/`lay.BodyInnerHeight`), not from the pane. Either add accessors OR pass the dims the app already has.*

**View — border-only focus, no content dimming** (`internal/panes/preview.go:47-53`):
```go
func (p Preview) View(focused bool) string {
	style := paneStyle(p.styles, focused).Width(p.width)
	if p.height > 0 {
		style = style.Height(p.height)
	}
	return style.Render(p.vp.View())
}
```
*`paneStyle` is the shared focus helper (`internal/panes/searchbar.go:274-279`): focused → `s.FocusedPane`, blurred → `s.BlurredPane`. Focus changes border color ONLY (D-08/D-09). Keep this exact shape; the new gutter/match-block rendering must happen INSIDE `p.vp` content, never by recoloring the border or dimming text.*

**Analog B (sibling pane) for the state-machine render switch** — `internal/panes/results.go:309-345` shows the established "switch on state → render body, compose with `lipgloss.JoinVertical` + a `Banner` notice row" pattern. The preview's state precedence (error > degrade-notice > loading > content > empty, UI-SPEC §Copywriting) should mirror this `View` switch shape:
```go
// results.go:316-325 — copy this switch/compose shape for preview states
switch r.state {
case stateEmpty:
	body = r.styles.Base.Render("No search yet — type a query and press Enter.")
case stateErrored:
	body = r.renderError()
case stateNoResults:
	body = r.renderNoResults()
default:
	body = r.renderList()
}
```
*Notice banners reuse `styles.Banner` (UI-SPEC: `PreviewNotice` = existing `Banner` role, NO new role). Compose a 1-row notice above plain content exactly like results.go:330-336 (`renderNoResults` joins `Base` + `Banner`).*

---

### Match background-block painter (the core compositing pattern) — in `internal/panes/preview.go`

**Analog:** `internal/search/highlight.go` `HighlightLine` (`internal/search/highlight.go:31-87`) — the byte→rune→cell conversion is ALREADY SOLVED and table-tested. The preview's per-line painter MUST reuse this discipline (RESEARCH Pitfall 3).

**The exact byte→rune mapping to replicate** (`internal/search/highlight.go:54-86`):
```go
lineBytes := len(line)
idx := make([]int, 0, 8)
for _, sm := range submatches {
	start, end := sm.Start, sm.End
	if start < 0 { start = 0 }
	if end > lineBytes { end = lineBytes }
	for end > 0 && !utf8.RuneStart(line[end-1]) { end-- } // clamp to rune boundary
	if start >= end { continue }
	rStart := utf8.RuneCountInString(line[:start]) // BYTE→RUNE — the load-bearing line
	rEnd := utf8.RuneCountInString(line[:end])
	for i := rStart; i < rEnd; i++ { idx = append(idx, i) }
}
return lipgloss.StyleRunes(line, idx, match, normal)
```
*Tab handling (`shiftForTabs`, highlight.go:39-45, 92-108) and `ansi.TruncateWc(line, maxCells, "…")` (highlight.go:48-50) are part of the same pattern — copy both so the match block lands on the right cells over CJK/tabs/truncated lines.*

**CRITICAL DEVIATION (RESEARCH Pitfall 1 / Open Q1 — flag for planner):**
`HighlightLine` ends with `lipgloss.StyleRunes(line, idx, match, normal)`. That call (like `StyleRanges`/`viewport.SetHighlights`) renders the matched span via `style.Render(ansi.Strip(substr))` — it **strips any existing ANSI foreground inside the span**. For the results list that is fine (the line is plain text). For the preview the line is **already Chroma-colored**, so reusing `StyleRunes`/`StyleRanges` verbatim will **erase the token foreground inside the match** (default-fg-on-accent-bg). This breaks D-03's literal "keep the token foreground."
- The byte→rune→cell *index math* from `highlight.go` is fully reusable.
- The final *paint step* is NOT — choose Option A (accept fg-loss, simplest, VS Code-like) or Option B (custom SGR-injecting painter that wraps the existing colored run in a background SGR without stripping). RESEARCH Open Q1 + Assumption A1 say confirm with the user; default to Option A for MVP.

---

### `internal/preview/load.go` (service, file-I/O + transform) — NEW

**Analog:** `internal/search/stream.go` — the canonical "I/O off the Update loop in a `tea.Cmd`, return a typed epoch-stamped msg" pattern, plus `internal/search/message.go` for the typed-msg contract.

**tea.Cmd shape to copy** (`internal/search/stream.go:71-104` — note `func() tea.Msg` closure returning a typed msg; epoch threaded through):
```go
func StartSearch(ctx context.Context, epoch int, args []string) tea.Cmd {
	return func() tea.Msg {
		// ...do the work off the Update loop...
		return StreamReadyMsg{Epoch: epoch, Ch: ch}
	}
}
```
*Planner: `loadPreviewCmd(epoch int, m search.Match, innerW, innerH int, style *chroma.Style) tea.Cmd` returns `func() tea.Msg` that does `os.ReadFile`, classifies (binary/large via D-08/D-09), lexes+formats, and returns `PreviewLoadedMsg{Epoch: ...}` or `PreviewErrMsg{Epoch: ...}`. ALL I/O + lexing inside the closure (SC-4), never in `Update`.*

**Typed-msg contract to copy** (`internal/search/message.go:46-80` — exported fields, epoch first, doc comment explaining cross-package consumption):
```go
type StreamReadyMsg struct {
	Epoch int
	Ch    chan tea.Msg
}
type MatchBatchMsg struct {
	Epoch   int
	Matches []Match
}
type ErrMsg struct {
	Epoch int
	Line  string
}
```
*Define `PreviewLoadedMsg{ Epoch int; Lines []string; LineNumber int; Submatches []search.ByteRange; Lexed bool; Notice string }` and `PreviewErrMsg{ Epoch int }` in the same style — Epoch first, exported, doc-commented (the `internal/app` Update type-switches on them). Place these where the app can import them (the new `internal/preview` pkg, mirroring how `search.*Msg` live in `internal/search`).*

**Input already on the selection** (`internal/search/message.go:19-32`) — no need to re-run rg:
```go
type ByteRange struct { Start int; End int } // BYTE offsets into Line (message.go:19-22)
type Match struct {
	Path       string
	LineNumber int            // 1-based (message.go:29)
	Line       string
	Submatches []ByteRange    // BYTE offsets — convert before painting
}
```

**Binary/non-UTF8 detection** — stdlib, mirrors message.go's `lines.bytes` non-UTF8 modeling (message.go:92-109): use `utf8.Valid(b)` + `bytes.IndexByte(b, 0) >= 0` (NUL scan) → plaintext path (D-08). Large-file degrade: `len(b) > maxBytes` → plaintext + notice (D-09); threshold is Claude's discretion (~256 KB–1 MB / very-long-line cap).

**Scanner-buffer precedent for minified lines** (`internal/search/stream.go:18,111`): the repo already raises buffers for 16 MB single lines (`scannerMax = 16 << 20`). Reuse the same "huge single line is expected" mindset for the large-file threshold rationale.

---

### `internal/preview/chromastyle.go` (utility/factory, transform) — NEW

**Analog:** `internal/theme/styles.go` `NewStyles(t Theme) Styles` (`internal/theme/styles.go:43-64`) — the established "take a `Theme`, derive concrete style objects, no caller touches raw hex" factory.

**Factory shape to mirror** (`internal/theme/styles.go:43-63`):
```go
func NewStyles(t Theme) Styles {
	base := lipgloss.NewStyle().Foreground(t.FgText).Background(t.BgCharcoal)
	pane := base.Border(lipgloss.RoundedBorder())
	return Styles{
		// one accent → one style, derived from Theme fields, NO new hex
		MatchHighlight: base.Foreground(t.AccentLavender).Bold(true).Underline(true),
		Spinner:        base.Foreground(t.AccentCyan),
		// ...
	}
}
```
*Planner: `MiamiChromaStyle(t theme.Theme) *chroma.Style` lives here (or in `internal/theme`; document the choice). It must derive every token color from `theme.Theme` fields — `t.AccentLavender` (Keyword/Operator), `t.AccentCyan` (Name.Function/Class), `t.FgText` (Text), `t.BgCharcoal` (Background), `t.BorderMuted` (Comment), a SunsetPink-derived pastel (String) — per UI-SPEC §Chroma mapping. Do NOT import a built-in Chroma style (violates SC-1).*

**The `color.Color` → `#rrggbb` helper** (RESEARCH Assumption A5): `Theme` stores `image/color.Color` (`internal/theme/theme.go:15-24`), but `chroma.StyleBuilder.Add` wants a Pygments hex string. Add a small `colorToHex(color.Color) string` helper (e.g. via `lipgloss`/`go-colorful`). This is the only NEW piece with no direct analog — but it is trivial and stays inside the theme-derived factory (so SC-5 holds: no literal hex constants in the pane).

---

### `internal/theme/styles.go` (config, transform) — MODIFY

**Analog:** the file itself — the Phase 2 role-add (`MatchHighlight`/`SelectedRow`/`Banner`/...) is the EXACT diff shape to repeat for the four new roles.

**Add fields to the `Styles` struct** (mirror `internal/theme/styles.go:22-29`):
```go
// Phase 2 precedent — copy this comment+field style for the new roles
MatchHighlight lipgloss.Style // matched span: lavender + bold + underline (P2-D05)
Banner         lipgloss.Style // truncation/empty banner: muted + faint (P2-D12)
```
*Add: `MatchVisible` (dim cyan-purple bg, keeps token fg), `MatchActive` (brighter cyan bg, keeps token fg), `Gutter` (BorderMuted fg, faint), `GutterMatchLine` (AccentLavender fg, bold). `PreviewNotice` is NOT a new field — reuse `Banner` (UI-SPEC §New roles).*

**Populate in `NewStyles`** (mirror `internal/theme/styles.go:55-62`, one accent → one style, derived from `base`):
```go
// background-only blocks so Chroma token fg survives (D-03)
MatchVisible:    base.Background(t.???),                     // dim cyan-purple, derived (D-04 dim)
MatchActive:     base.Background(t.???),                     // brighter cyan, derived (D-04 bright)
Gutter:          base.Foreground(t.BorderMuted).Faint(true), // D-07 normal gutter
GutterMatchLine: base.Foreground(t.AccentLavender).Bold(true), // D-07 matched-line marker
```
*The two match-bg anchors (`#3a3a5c` dim, `#2d6a8a` bright per UI-SPEC §Color) likely need NEW `Theme` fields (e.g. `MatchBgDim`/`MatchBgActive`) added to `theme.go` so SC-5 holds — the raw hex lives in `theme.go`'s `Miami1984()` (the ONE allowed place, alongside the existing `lipgloss.Color("#...")` anchors at theme.go:37-46), never in `styles.go` literals or panes. Decide: derive-by-blend from existing accents, or add explicit Theme fields. UI-SPEC calls these "starting anchors," tunable for AA contrast.*

---

### `internal/app/app.go` (controller, event-driven) — MODIFY

**Analog:** the file itself — the Phase 2 search slice is the exact event-driven pattern (epoch bump on trigger, emit `tea.Cmd`, type-switch incoming msgs with epoch-drop guard).

**Emit the load Cmd from the EXISTING selection seam** (`internal/app/app.go:244-248` — the `Submit` case; D-01/D-02 require reusing THIS transition so Phase 6 left-click binds into the same path):
```go
// CURRENT (app.go:244-248) — Phase 3 extends this case to emit the load Cmd
case key.Matches(msg, m.keys.Submit):
	if sel, ok := m.results.SelectedMatch(); ok {
		m.selected = sel
		m.hasSelected = true
	}
```
*Planner: bump a new `m.previewEpoch++`, then `return m, loadPreviewCmd(m.previewEpoch, sel, innerW, innerH, m.chromaStyle)`. Note this case currently `return m, nil` at line 252 (shared with all FocusResults nav keys) — restructure so Submit returns its own Cmd. Extract a `selectAndLoad(sel)` helper so Phase 6 click reuses it (D-02).*

**Epoch field + drop-guard pattern to copy** (`internal/app/app.go:61, 128-133`):
```go
searchEpoch int // bumped on every Enter; stamps the live run (app.go:61)

case search.StreamReadyMsg:
	if msg.Epoch != m.searchEpoch { // epoch-drop guard FIRST in every msg case
		return m, nil // stale run — drop
	}
```
*Add `previewEpoch int` and `selected search.Match`/`hasSelected bool` already exist (app.go:68-69). Handle `preview.PreviewLoadedMsg`/`PreviewErrMsg` as new cases in `Update` (app.go:121-192), each leading with `if msg.Epoch != m.previewEpoch { return m, nil }` (RESEARCH Pitfall 6 — recommended, Claude's discretion). On a valid `PreviewLoadedMsg`, call `m.preview.Load(...)`.*

**Where the inner dims come from** (`internal/app/app.go:414-415`) — already computed; feed these to `loadPreviewCmd`:
```go
m.preview.SetWidth(lay.RightInnerWidth)  // app.go:414
m.preview.SetHeight(lay.BodyInnerHeight) // app.go:415
```
*The app holds `lay.RightInnerWidth`/`lay.BodyInnerHeight` (layout.go:30-32). Pass them to the Cmd (or store last-known inner dims on the Model) so the load knows the truncation width + centering height.*

**chromaStyle field** — add `chromaStyle *chroma.Style` to `Model`, built once in `New(...)` from the theme (mirror how `New` builds `spinner` from `s.Spinner` at app.go:88). Threading it avoids rebuilding the style per load.

---

### Tests — NEW

**Driver pattern (app-level, SC-4)** — `internal/app/results_stream_test.go:23-50` is the exact harness:
```go
type driver struct{ m Model }
func (d *driver) step(msg tea.Msg) { mm, _ := d.m.Update(msg); d.m = mm.(Model) }
func (d *driver) pump(ch chan tea.Msg) { /* drain canned channel synchronously */ }
func (d *driver) view() string { return d.m.View().Content }
```
*`internal/app/preview_load_test.go`: build a `driver`, set a query, step Enter to select, assert `Update` returns a non-nil Cmd (load is a Cmd, not Update I/O — SC-4), then inject a canned `preview.PreviewLoadedMsg{Epoch:1, ...}` and assert `d.view()` contains the highlighted/centered content. Test the stale-epoch drop the same way `TestStaleEpochDropped` (results_stream_test.go:100-120) does. NO real file I/O — inject canned msgs.*

**Pure table test (load/classify)** — `internal/search/highlight_test.go` is the precedent for `internal/preview/load_test.go` (table cases: go/md/binary/large/missing → assert lexed flag + notice + line count).

**View golden / substring test (pane render)** — `internal/panes/results_layout_test.go:120-183` constructs a `Results` via `NewResults(theme.NewStyles(theme.Miami1984()))`, sets dims, and asserts on `View(focused)` output substrings. Mirror for `internal/panes/preview_test.go` (center-on-match, gutter, match block, clamp, error copy).

**Extend the existing SC-5 guard** — `internal/theme/styles_test.go:56-93` `TestNoRawHexInPanes` already scans every `internal/panes/*.go` for `#hex` and `lipgloss.Color(`. It will AUTOMATICALLY cover the new `preview.go` (no test change needed) — but the planner must ensure `preview.go` introduces NO hex/`lipgloss.Color(` (all color via injected `Styles`).

---

## Shared Patterns

### Focus / pane border (apply to: `preview.go` View)
**Source:** `internal/panes/searchbar.go:274-279` (`paneStyle`) + `internal/theme/styles.go:50-51`
```go
func paneStyle(s theme.Styles, focused bool) lipgloss.Style {
	if focused { return s.FocusedPane }
	return s.BlurredPane
}
```
Focused = `AccentLavender` border, blurred = `BorderMuted` border, NOTHING else differs (D-08/D-09). Already used by `preview.go:48`.

### tea.Cmd I/O discipline (apply to: `load.go`, the app load wiring)
**Source:** `internal/search/stream.go:71-104` + `WaitForMsg` (stream.go:152-156)
All file read + Chroma lex happen inside a `func() tea.Msg` closure returning a typed, epoch-stamped msg. NEVER in `Update`. (SC-4.)

### Epoch / latest-wins guard (apply to: app `Update` preview cases)
**Source:** `internal/app/app.go:128-133` (guard) + `internal/search/message.go:34-43` (why exported, epoch-first)
Bump `previewEpoch` on each open; drop any `Preview*Msg` whose `Epoch != m.previewEpoch`. (RESEARCH Pitfall 6.)

### byte→rune→cell offset mapping (apply to: preview match painter)
**Source:** `internal/search/highlight.go:31-108` (`HighlightLine` + `shiftForTabs`)
Reuse the index math (`utf8.RuneCountInString(line[:byteOffset])`, rune-boundary clamp, `shiftForTabs`, `ansi.TruncateWc`). Do NOT reuse the final `StyleRunes` paint verbatim over Chroma-colored text — it strips token fg (Pitfall 1).

### Theme-derived style factory, no raw hex in panes (apply to: styles.go, chromastyle.go)
**Source:** `internal/theme/styles.go:43-64` (`NewStyles`) + `internal/theme/theme.go:36-47` (`Miami1984` — the ONE place hex lives)
Every color derives from a `Theme` field. New match-bg anchors → new `Theme` fields in `theme.go`, never literals in `styles.go`/panes. Enforced by `TestNoRawHexInPanes` (styles_test.go:56-93).

### State-machine View compose (apply to: preview.go View)
**Source:** `internal/panes/results.go:316-345` (state switch) + `:330-336` (Base + Banner compose via `lipgloss.JoinVertical`)
Preview state precedence error > degrade-notice > loading > content > empty (UI-SPEC); notice rows use the existing `Banner` style.

---

## No Analog Found

| File / piece | Role | Data Flow | Reason |
|--------------|------|-----------|--------|
| `colorToHex(color.Color) string` helper (in chromastyle.go) | utility | transform | No existing color→hex converter in repo (Theme feeds `lipgloss` directly, never re-serializes to hex). Trivial new helper (RESEARCH A5); stays inside the theme-derived factory so SC-5 holds. |
| Chroma `lexers.Match`/`Tokenise`/`formatters.TTY16m` call site | service | transform | First use of Chroma in the repo (new go.mod dep `github.com/alecthomas/chroma/v2@v2.27.0` + transitive `regexp2/v2`). No in-repo analog — follow RESEARCH §Pattern 1 + CLAUDE.md. Whole-file lex once, split on `\n`, feed `viewport.SetContentLines`. |
| `viewport.LeftGutterFunc` gutter | component | render | First use of the v2.1.0 viewport gutter hook (existing `preview.go`/`results.go` don't use it). No in-repo analog — follow RESEARCH §Pattern 3; constant gutter width per render (reserve the marker column on every line). |
| Center-on-match `viewport.SetYOffset` | component | render | The existing `preview.go` viewport never scrolls programmatically. Follow RESEARCH §Pattern 4: `SetYOffset(matchLine0 - vp.Height()/2)` (clamps internally → D-10 free). Do NOT use `EnsureVisible` (Pitfall 4). |

---

## Metadata

**Analog search scope:** `internal/panes/`, `internal/search/`, `internal/app/`, `internal/theme/`
**Files scanned (read in full or targeted):** `panes/preview.go`, `panes/results.go` (key sections), `panes/searchbar.go` (paneStyle), `search/highlight.go`, `search/message.go`, `search/stream.go`, `app/app.go`, `app/results_stream_test.go`, `theme/styles.go`, `theme/theme.go`, `theme/styles_test.go`, `theme/styles_phase2_test.go`, `app/layout.go` (inner-dim accessors)
**Pattern extraction date:** 2026-06-22
**New dependency confirmed absent from go.mod:** `chroma/v2` not yet present (planner runs `GO111MODULE=on GOTOOLCHAIN=auto go get github.com/alecthomas/chroma/v2@v2.27.0`, commit go.sum).
