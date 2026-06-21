# Phase 2: Search Core - Pattern Map

**Mapped:** 2026-06-21
**Files analyzed:** 9 (5 new, 4 modified)
**Analogs found:** 9 / 9 (every new/modified file has a same-repo analog)

> No CONTEXT.md (discuss-phase skipped). File list extracted from `02-RESEARCH.md` §"Recommended Project Structure" + `02-UI-SPEC.md` §"Component Inventory" + ROADMAP plans 02-01/02-02/02-03. All analogs are existing Phase 1 files in this codebase — Phase 2 lives entirely inside the Phase 1 contract (injected `theme.Styles`, pure layout, injectable exec seams, table/teatest tests).

## File Classification

| New/Modified File | New? | Role | Data Flow | Closest Analog | Match Quality |
|-------------------|------|------|-----------|----------------|---------------|
| `internal/search/args.go` | new | service (pure builder) | transform | `internal/app/layout.go` (`computeLayout`) | role-match (pure fn) |
| `internal/search/message.go` | new | model (typed structs + tea.Msg) | transform | `02-RESEARCH.md` Code Examples + `internal/app/keys.go` (typed-contract style) | partial (no NDJSON analog) |
| `internal/search/stream.go` | new | service (subprocess streamer) | streaming | `internal/preflight/ripgrep.go` (os/exec + injectable seams) | role-match (exec seam) |
| `internal/search/highlight.go` | new | utility (byte→rune→cell paint) | transform | `internal/theme/styles.go` (`GradientHelpBar` per-rune paint) | role-match (rune paint) |
| `internal/panes/searchbar.go` | modify | component | request-response | itself (Phase 1 shell) + `internal/app/app.go` (focus FSM) | exact |
| `internal/panes/results.go` | modify | component (virtualized tree) | streaming | `internal/panes/preview.go` (viewport pane) + `internal/app/layout.go` (height budget) | role-match |
| `internal/app/app.go` | modify | controller (root Model) | event-driven / streaming | itself (Phase 1 Update/Cmd FSM) | exact |
| `internal/app/keys.go` | modify | config (keymap) | — | itself (Phase 1 keyMap) | exact |
| `internal/search/*_test.go` + `internal/app/*_test.go` | new | test | — | `internal/preflight/ripgrep_test.go` (table+seams) + `internal/app/app_test.go` (teatest/v2) | exact |

---

## Pattern Assignments

### `internal/search/args.go` (service, pure transform) — NEW

**Analog:** `internal/app/layout.go` — `computeLayout` is the repo's exemplar of a **pure, table-tested function**: no Bubble Tea, no global state, deterministic. `buildArgs` must follow the same discipline (RESEARCH Pattern 1, SRCH-01/03/04/05/08/09).

**Pattern to replicate — pure function + named constants + doc comment naming the requirement IDs** (`layout.go:47-77`):
```go
// computeLayout splits a terminal of size w×h into the 3-pane layout at the
// given left-column percentage. It is PURE: no Bubble Tea, no global state, fully
// table-testable (RESEARCH Validation, TestLayoutSplit).
func computeLayout(w, h, leftPct int) layout { ... }
```

**Convention to apply:** `buildArgs(SearchOpts) []string` returns a fresh slice, no side effects; flag mapping lives ONLY here (keep it out of `stream.go`). Use the exact flag map from RESEARCH §Q5 (`-s`/`-i`, `-w`, `-F` when regex off, `-g 'pat'` / `-g '!pat'`, then `--`, query, paths). Mirror `layout.go`'s doc-comment style that cites the requirement and the test name.

**Layout-constant analog** (`layout.go:7-16`) — co-locate Phase 2 named constants (e.g. `resultCap = 2000`) the same way layout constants are grouped with a UI-SPEC-citing comment block.

---

### `internal/search/message.go` (model, typed NDJSON) — NEW

**Analog:** No NDJSON decoder exists yet. Closest in-repo style guides:
- `internal/app/keys.go` — the repo convention of a **typed struct as the single source of truth** with a doc comment enumerating each field's meaning (`keys.go:16-22`).
- `02-RESEARCH.md` §"Code Examples" gives the concrete `rgLine`/`rgData` tagged-union structs (byte-offset `Start`/`End`, text vs base64 `bytes`).

**Pattern to replicate — documented typed contract** (`keys.go:16-22`):
```go
// keyMap is the application's key.Binding set. It is the single source of truth ...
type keyMap struct {
    NextPane   key.Binding
    ...
}
```

**Convention to apply:** Define the 5 NDJSON shapes (`begin`/`match`/`end`/`summary`; ignore `context` per RESEARCH §Q4) as typed structs with json tags, plus the **tea.Msg wrapper types** (`matchBatchMsg`, `beginMsg`, `endMsg`, `summaryMsg`, `errMsg`, `streamReadyMsg`) each carrying an `epoch int` (RESEARCH Pattern 3 stale-guard). Each message type is a value type returned through the channel — same "typed message" idiom the app already uses for `tea.Msg` switches in `app.go:84`.

---

### `internal/search/stream.go` (service, streaming subprocess) — NEW

**Analog:** `internal/preflight/ripgrep.go` — the repo's ONLY existing `os/exec` user, and it establishes the **injectable-seam testability pattern** that the search streamer must follow so tests never spawn real `rg`.

**Injectable-seam pattern to replicate** (`ripgrep.go:25-47`):
```go
// Injectable seams. Tests replace these to simulate "rg present/missing", feed
// y/n/EOF on stdin, and assert install behavior without performing real installs.
var (
    lookPath = exec.LookPath
    runCommand = func(command string) error {
        c := exec.Command("sh", "-c", command)
        c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
        return c.Run()
    }
    stdin io.Reader = os.Stdin
    isTTY = func() bool { return term.IsTerminal(os.Stdin.Fd()) }
)
```

**Convention to apply (the critical adaptation):**
- Expose a **`runRG` seam** (default `exec.CommandContext(ctx, "rg", args...)`) the same way `ripgrep.go` exposes `runCommand`, so tests inject a fake process / canned NDJSON reader. Note the contrast: preflight uses `exec.Command("sh","-c",...)` because its command is a FIXED constant (threat T-04-CMDI); the **search streamer MUST use `exec.CommandContext(ctx,"rg", args...)` with `[]string` argv and NEVER `sh -c`** (RESEARCH Security §V5 — user query/globs are tampering surface; `--` separator + `[]string` is the mitigation).
- Stderr capture separate from stdout (`var stderr bytes.Buffer; cmd.Stderr = &stderr`) — same "wire the streams explicitly" habit as `runCommand` wiring Stdin/Stdout/Stderr (`ripgrep.go:35`); here it prevents stderr corrupting the NDJSON stream (RESEARCH Pitfall 5).
- `bufio.Scanner` with a **raised buffer** `sc.Buffer(make([]byte,0,64<<10), 16<<20)` (RESEARCH §Q4) — preflight already uses `bufio.NewScanner(stdin)` (`ripgrep.go:91`) but at default size; the search path adds the 16MB ceiling for minified lines.
- Exit-code mapping `0/1=ok (1=no-match), 2=error` via `*exec.ExitError` (RESEARCH Code Examples) — surface stderr first line as `errMsg` (P2-D13), never crash.
- Streaming returns a `tea.Cmd` that emits `streamReadyMsg{epoch, ch}`, then `waitForMsg(ch)` reads one msg and re-issues itself (RESEARCH Pattern 2). Bounded channel `make(chan tea.Msg, 1024)` for backpressure; batch matches before sending (RESEARCH §Q3).

---

### `internal/search/highlight.go` (utility, byte→rune→cell transform) — NEW

**Analog:** `internal/theme/styles.go` — `GradientHelpBar` is the repo's existing **per-rune painting helper**: it iterates runes and applies a per-position style, returning a styled string. `highlightLine` does the structurally identical thing (iterate the matched span, apply `StyleRunes`).

**Per-rune paint pattern to replicate** (`styles.go:56-76`):
```go
func (s Styles) GradientHelpBar(text string, width int) string {
    runes := []rune(text)
    if width < 1 || len(runes) == 0 {
        return text                       // defensive: zero-size never crashes
    }
    ...
    for i, r := range runes {
        ...
        b.WriteString(lipgloss.NewStyle().Foreground(stops[idx]).Render(string(r)))
    }
    return b.String()
}
```

**Convention to apply:**
- Same **defensive early-return on empty/zero input** (`styles.go:58-60`) — return the line unchanged when there are no submatches or width < 1.
- Convert rg **byte offsets → rune indices** before painting (RESEARCH §Q1 / Code Examples `runeIndices`): `utf8.RuneCountInString(line[:startByte])`. Do NOT index rg offsets as runes directly (Pitfall 1).
- Paint with `lipgloss.StyleRunes(line, idx, matchStyle, normalStyle)` (rune-index API). The match style = lavender + bold + underline (P2-D05) and MUST come from injected `theme.Styles` / `theme.Theme` fields, NOT raw hex — same SC-5 rule the whole `theme` package enforces. **Add a new Styles field (e.g. `MatchHighlight`, `SelectedRow`, `ActiveToggle`, `InactiveToggle`, `Banner`) in `NewStyles` derived from existing `Theme` accents** (`styles.go:31-42`) rather than constructing colors at the call site.
- Cell-width truncation (`ansi.StringWidth` / `ansi.TruncateWc`) is a separate axis from highlight span selection (RESEARCH §Q1 step 4); expand tabs before measuring (A6).

**Where the new theme roles go (modify `internal/theme/styles.go`):** extend the `Styles` struct + `NewStyles` factory the same way the existing fields are built — one accent → one style, with a comment citing the P2 decision:
```go
// existing pattern at styles.go:35-41 — add fields like:
//   MatchHighlight: base.Foreground(t.AccentLavender).Bold(true).Underline(true), // P2-D05
//   ActiveToggle:   base.Foreground(t.AccentCyan).Bold(true),                     // P2-D06
//   SelectedRow:    base.Foreground(t.AccentLavender),                            // P2-D07
```

---

### `internal/panes/searchbar.go` (component) — MODIFY

**Analog:** itself (Phase 1 shell) + `internal/app/app.go` focus FSM.

**Existing structure to extend** (`searchbar.go:19-26, 31-43, 63-75`): three `textinput.Model` fields built via a `mk(placeholder)` helper, rendered with bold labels inside `paneStyle(focused)`. Keep the placeholders verbatim (`searchbar.go:39-41`).

**Sub-focus FSM to add — copy the `Focus` enum idiom from `app.go:17-32`:**
```go
type Focus int
const ( FocusSearchBar Focus = iota; ...; focusCount )
func (f Focus) Next() Focus { return (f + 1) % focusCount }
func (f Focus) Prev() Focus { return (f + focusCount - 1) % focusCount }
```
Apply the identical wrapping-enum pattern for an internal `subFocus` (query → include → exclude → toggleBar, P2-D15). Active field shown by **bold lavender label** (new `Styles` role), NOT a border change and NOT dimming others (P2-D15 / D-09).

**Focus-driven style selection to reuse** (`searchbar.go:79-84`): the `paneStyle(s, focused)` helper already returns `FocusedPane`/`BlurredPane` by bool — reuse it unchanged for the pane border; sub-focus is a label-color overlay on top, not a border swap.

**Convention to apply:**
- Add `Focus()/Blur()` on the active `textinput` (Bubbles v2 API) when sub-focus enters/leaves a field; add value getters (`Query()`, `Includes() []string`, `Excludes() []string`) that space-split include/exclude (SRCH-08/09).
- Toggle bar = 1-row `lipgloss.JoinHorizontal` of styled labels (`Aa`/`W`/`.*`), active=`ActiveToggle` (cyan+bold), inactive=`InactiveToggle` (muted+faint) — new injected Styles roles, no raw hex (SC-5). The pane already composes with `JoinVertical`; append the toggle row to the existing `rows` block (`searchbar.go:65-73`).
- `SetWidth` border-accounting (`searchbar.go:47-56`) stays — fan width into the new toggle bar too, subtract border per the layout discipline.

---

### `internal/panes/results.go` (component, virtualized streaming tree) — MODIFY / largely REPLACE

**Analog:** `internal/panes/preview.go` (viewport pane shell) + `internal/app/layout.go` (deterministic height budget). RESEARCH Pattern 4 says **do NOT use Bubbles `list`** — hand-roll a flattened-row slice over a known viewport height.

**Pane-shell pattern to keep** (`results.go:15-34`): `NewResults(s theme.Styles)` storing injected Styles; `SetWidth`/`SetHeight` recording dims; `View(focused bool)` rendering inside `paneStyle(r.styles, focused).Width(...).Height(...)`. The empty-state copy stays as the "no search yet" branch (`results.go:28`).

**Height-budget discipline to replicate** (`layout.go` + `app.go:110-133` `relayout`): the count header (1 row), list body (remainder), and optional truncation banner (1 row) MUST be subtracted from the pane inner height **deterministically and purely**, exactly as `relayout` subtracts `searchBarHeight`/`borderThickness` (`app.go:117-123`). Pitfall 6 (don't double-count the border) is the carried Phase 1 rule. Consider a pure `computeResultsLayout(innerH, truncated bool)` helper mirroring `computeLayout`'s purity so it is table-testable.

**Virtualization convention to apply:**
- Model holds `[]Row` (file-header | match-row), `cursor int`, `scrollOffset int`, `cap=2000` (named const, P2-D03). `View` paints only `rows[scrollOffset : scrollOffset+viewportHeight]` — render cost O(viewport), not O(matches).
- Append until cap, then set `truncated=true` and signal cancel (RESEARCH §Q3). Render banner copy from UI-SPEC §Copywriting verbatim.
- Match rows call `highlight.HighlightLine(...)`; selected row = `SelectedRow` style (lavender fg, no bg, P2-D07); counts header uses bold `FgText` + cyan spinner (P2-D08). All via injected Styles — SC-5 still guarded by `TestNoRawHexInPanes` (`styles_test.go:56-93`), so this file must contain **no `#`-hex literal and no `lipgloss.Color(` call**.

---

### `internal/app/app.go` (root controller) — MODIFY

**Analog:** itself — the Phase 1 root Model already establishes every idiom Phase 2 plugs into.

**v2 message-switch + tea.Cmd return pattern to extend** (`app.go:83-105`):
```go
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    switch msg := msg.(type) {
    case tea.WindowSizeMsg: ...
    case tea.KeyPressMsg:
        switch {
        case key.Matches(msg, m.keys.Quit): return m, tea.Quit
        ...
        }
    }
    return m, nil
}
```
Add cases for the search message types (`streamReadyMsg`/`matchBatchMsg`/`beginMsg`/`endMsg`/`summaryMsg`/`errMsg`/`spinner.TickMsg`). **This is where the epoch-drop guard lives** (RESEARCH Pattern 3): `if msg.epoch != m.searchEpoch { return m, nil }` before applying. On a `*ReadyMsg`, return `waitForMsg(ch)`; after applying a batch, return `waitForMsg(ch)` again to pull the next (RESEARCH Pattern 2).

**State fields to add to `Model`** (`app.go:41-52`): `searchEpoch int`, `cancel context.CancelFunc`, `streamCh chan tea.Msg`, `spinner spinner.Model`. Follow the existing "Model owns coordination, panes own content" split documented at `app.go:39-40`.

**Focus-routing convention to apply** (`app.go:88-102`): route keys by `m.focus` — when `FocusSearchBar`, forward typed keys to `m.searchbar` (so `q` is literal in a field, P2-D19) and only treat `Enter` as submit; when `FocusResults`, run nav keys (P2-D17). Currently the Update has a flat key switch; Phase 2 nests it under a focus check. `Init()` (`app.go:78`) currently returns `nil` — start the spinner Tick from Init or from the search-start command.

**Search-start command:** on Enter → `m.searchEpoch++`, call `m.cancel()` if set, build `ctx, cancel := context.WithCancel(...)`, store cancel, return `startSearch(ctx, epoch, search.BuildArgs(opts))` batched via `tea.Batch` with the spinner Tick. `relayout` (`app.go:110-133`) must additionally budget the count-header/banner rows into the results pane height (see results.go entry).

---

### `internal/app/keys.go` (keymap config) — MODIFY

**Analog:** itself — the Phase 1 `keyMap` is the single source of truth feeding the help bar.

**Binding-definition pattern to extend** (`keys.go:16-50`): add bindings to the struct + `newKeyMap()` for the Phase 2 keys, each with `key.WithKeys(...)` + `key.WithHelp(...)` so help text never drifts from behavior:
```go
NextPane: key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "focus next")),
```
Add: toggles (`alt+c`/`alt+w`/`alt+r`, `space`, P2-D16), nav (`up`/`down`/`k`/`j`/`pgup`/`pgdown`/`home`/`end`, P2-D17), expand/collapse (`space`/`left`/`right`, P2-D18). v2 keystroke strings as already used (`keys.go:24-26`).

**Help-aggregation convention** (`keys.go:54-65`): update `ShortHelp()`/`FullHelp()` to surface the search-context hints (P2-D14) — they drive `m.helpBar()` (`app.go:168-171`).

---

### Tests (`internal/search/*_test.go`, `internal/app/*_test.go`) — NEW

**Analogs:** `internal/preflight/ripgrep_test.go` (table tests + seam snapshot/restore) and `internal/app/app_test.go` (teatest/v2 harness + pure-function table test).

**Pure unit / table-test pattern** for `args_test.go`, `message_test.go`, `highlight_test.go`, `exit_test.go` — mirror `TestLayoutSplit` (`app_test.go:73-125`): subtests with named cases asserting on a pure function's output (argv slice, decoded struct, highlighted string, exit mapping). RESEARCH §"Wave 0 Gaps" enumerates the cases (ASCII/héllo/CJK/tab/truncate for highlight; all 5 msg types incl. base64 `bytes` variant for decode).

**Seam snapshot/restore pattern** for `stream_test.go` — copy `withSeams` (`ripgrep_test.go:21-27`):
```go
func withSeams(t *testing.T) {
    t.Helper()
    orig := runRG
    t.Cleanup(func() { runRG = orig })
}
```
Override the `runRG`/process seam to feed canned NDJSON (incl. exit 1 no-match and exit 2 bad-regex stderr, P2-D13) so no real `rg` runs — exactly how the preflight tests stub `lookPath`/`runCommand`.

**teatest/v2 integration pattern** for `app` streaming/nav/cap tests — copy `newTestModel` (`app_test.go:22-26`) and the `teatest.WaitFor(..., tm.Output(), func(b []byte) bool {...})` + `tm.Send(tea.KeyPressMsg{...})` flow (`app_test.go:30-67`). **Import the `/v2` harness** `github.com/charmbracelet/x/exp/teatest/v2` (bare teatest pulls v1 and won't compile against `View() tea.View`) — noted at `app_test.go:9,16-17`. Needs a `testdata/` fixture tree with known matches (RESEARCH Wave 0 Gaps).

---

## Shared Patterns

### Injected Styles, never raw hex (SC-5)
**Source:** `internal/theme/styles.go:31-42` (`NewStyles` factory) + guarded by `internal/theme/styles_test.go:56-93` (`TestNoRawHexInPanes`).
**Apply to:** ALL new/modified pane + highlight code. New Phase 2 visual roles (match highlight, selected row, active/inactive toggle, banner, spinner) are **new fields on `Styles` derived from existing `Theme` accents** — added in `NewStyles`, consumed by panes. No `#`-hex, no `lipgloss.Color(` in `internal/panes/*` (the static guard fails the build otherwise).
```go
base := lipgloss.NewStyle().Foreground(t.FgText).Background(t.BgCharcoal)
pane := base.Border(lipgloss.RoundedBorder())
return Styles{ ..., FocusedPane: pane.BorderForeground(t.AccentLavender), ... }
```

### Pure, table-tested functions for all non-UI logic
**Source:** `internal/app/layout.go:47-77` (`computeLayout`).
**Apply to:** `buildArgs`, NDJSON decode, `highlightLine`, exit-code mapping, results height budgeting. No Bubble Tea imports, no globals, deterministic — so a table test in the matching `*_test.go` covers it (RESEARCH Validation map).

### Injectable exec seams for subprocess testability
**Source:** `internal/preflight/ripgrep.go:25-47` (package-level `var` seams) + `internal/preflight/ripgrep_test.go:21-27` (`withSeams` snapshot/restore).
**Apply to:** `internal/search/stream.go` — a `runRG` seam defaulting to `exec.CommandContext(ctx,"rg",args...)`. CONTRAST: search uses `[]string` argv + `--` (NEVER `sh -c`, unlike preflight's fixed-constant `sh -c`) because the query/globs are user-controlled (Security §V5).

### v2 Bubble Tea idioms
**Source:** `internal/app/app.go` (whole file) + `internal/app/app_test.go:9`.
**Apply to:** every Update/Cmd/Msg addition. `View()` returns `tea.View` struct (`app.go:139-163`), keys matched via `key.Matches` against `tea.KeyPressMsg` (`app.go:88-102`), commands returned from Update, tests use `teatest/v2`. All charm imports use `charm.land/*` vanity paths (`app.go:8-11`).

### Documented typed contract as single source of truth
**Source:** `internal/app/keys.go:16-22` (keyMap) + `internal/theme/styles.go:12-18` (Styles struct).
**Apply to:** `internal/search/message.go` typed NDJSON + tea.Msg structs, and any new option/opts struct (`SearchOpts`). One struct, doc comment enumerating fields + the requirement/decision it serves.

---

## No Analog Found

No file is fully without a same-repo analog. The two genuinely-novel logic units (per RESEARCH §"Don't Hand-Roll" key insight) have only *structural* analogs, not behavioral ones — the planner should lean on `02-RESEARCH.md` Code Examples for the actual algorithms:

| File / Logic | Role | Data Flow | Why partial | Fallback source |
|--------------|------|-----------|-------------|-----------------|
| `internal/search/message.go` NDJSON tagged-union decode | model | transform | No JSON decoder exists in the repo yet | RESEARCH §Code Examples (`rgLine`/`rgData`), §Q4 message-type table |
| `internal/search/highlight.go` byte→rune→cell conversion | utility | transform | `GradientHelpBar` is per-rune paint but does no byte→rune offset math | RESEARCH §Q1 + Code Examples (`runeIndices`), `lipgloss.StyleRunes`, `x/ansi` |
| epoch-tagged stale-result drop + bounded-channel streaming | controller/service | streaming | No streaming subprocess exists; preflight is one-shot blocking exec | RESEARCH Pattern 2 + Pattern 3 |

---

## Metadata

**Analog search scope:** `internal/` (all 13 Go files read: app/, panes/, preflight/, theme/, config/)
**Files scanned:** 13 source + 3 planning docs
**Pattern extraction date:** 2026-06-21
