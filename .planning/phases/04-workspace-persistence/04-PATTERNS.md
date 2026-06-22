# Phase 4: Workspace Persistence - Pattern Map

**Mapped:** 2026-06-22
**Files analyzed:** 8 (3 new packages/files, 3 modified, 2 new test files)
**Analogs found:** 8 / 8 (every new file has a concrete in-repo analog)

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match Quality |
|-------------------|------|-----------|----------------|---------------|
| `internal/workspace/workspace.go` (NEW) | model / schema | transform (struct↔TOML) | `internal/search/args.go` (`SearchOpts` pure struct) | role-match (pure data struct) |
| `internal/workspace/store.go` (NEW) | service / store | file-I/O (read+atomic write, `.bak` recovery) | `internal/preview/load.go` (file read off Update) + `internal/config/paths.go` (XDG seam) | role-match |
| `internal/workspace/revalidate.go` (NEW) | utility | transform (stat → flag) | `internal/search/args.go` `BuildArgs` (pure mapper) | role-match |
| `internal/panes/foldersmodal.go` (NEW) | component / pane | event-driven (key capture) + request-response (tab-complete) | `internal/panes/searchbar.go` (textinput + sub-FSM) + `internal/panes/results.go` (stateful list pane) | exact (same package, same idioms) |
| `internal/app/app.go` (MODIFIED) | controller / root model | event-driven (modal capture, debounced save) | itself — extend existing `handleKey` FSM + `launchSearch`/epoch idioms | self |
| `internal/app/keys.go` (MODIFIED) | config | — | itself — extend `keyMap` | self |
| `main.go` (MODIFIED) | route / launch wiring | request-response (load→seed→run) | itself — extend existing seed at `main.go:38-42` | self |
| `internal/workspace/*_test.go` + `testdata/` (NEW) | test | — | `internal/preview/load_test.go` (seam-injected file I/O) + `internal/app/app_test.go` (teatest/v2) | role-match |

**Dependency note:** `go-toml/v2 v2.4.0` and `renameio/v2 v2.0.2` are already in `go.mod` but listed as **indirect** (`go.mod:27,31`). Promote both to direct `require` when first imported (`go mod tidy` after adding imports). `adrg/xdg v0.5.3` is already direct (`go.mod:9`).

## Pattern Assignments

### `internal/workspace/workspace.go` (model, transform)

**Analog:** `internal/search/args.go` — the established "pure data struct + tagged fields + no Bubble Tea" discipline. RESEARCH §"Architectural Responsibility Map" explicitly says the schema package "Mirrors `internal/search/args.go` purity discipline."

**Doc-comment + pure-struct pattern** (`args.go:1-31`): package doc states the purity contract ("pure or seam-tested — so the app layer stays thin"), then a struct where **every field carries an inline comment tying it to a requirement ID**. Mirror this exactly:
```go
// SearchOpts is the pure input to BuildArgs: ... It is the single source of truth
type SearchOpts struct {
	Query         string   // the literal or regex pattern (SRCH-01)
	CaseSensitive bool     // false → -i (ignore-case), true → -s (SRCH-03)
	...
}
```
New `Workspace`/`LastSearch` structs should carry `toml:"…"` tags (RESEARCH Pattern 4) AND the same per-field `// (PERS-0x / D-0x)` comments. The `LastSearch` fields map 1:1 onto `SearchOpts` (Query/CaseSensitive→Case/WholeWord→Word/Regex/Includes/Excludes) — keep names aligned so the restore wiring is obvious.

**`Default()` constructor:** no direct analog (greenfield), but follow the research excerpt: `Default() Workspace { return Workspace{Version: 1, Theme: "miami-1984"} }` — empty `Folders` (D-04, no `["."]`).

---

### `internal/workspace/store.go` (service, file-I/O)

**Analogs:** `internal/preview/load.go` (file read discipline) + `internal/config/paths.go` (the path seam this builds on).

**Path seam consumption** (`internal/config/paths.go:22-24`): `config.ConfigDir()` returns the absolute XDG dir, path-only. `store.go` takes `dir string` (passed in, NOT calling `config.ConfigDir()` itself — keeps it seam-testable with a temp dir), exactly as `Load(dir)`/`Save(dir, ws)` in RESEARCH Pattern 2/4.

**Atomic write** (RESEARCH Pattern 2, CLAUDE.md-locked): `os.MkdirAll(dir, 0o755)` first (Pitfall 6 — `ConfigDir` never creates the dir), then `toml.Marshal` → `renameio.WriteFile(path, data, 0o644)`. NEVER `os.WriteFile`/direct overwrite (CLAUDE.md "What NOT to Use").

**Strict decode + corrupt `.bak`** (RESEARCH Pattern 4 + Code Examples): `toml.NewDecoder(f).DisallowUnknownFields()`; on decode error call `backupCorrupt(path)` (rename → `.bak`, non-clobbering timestamp fallback) then return `Default(), corrupt=true`. `errors.Is(err, fs.ErrNotExist)` → fresh start (corrupt=false). Mirror the `backupCorrupt` excerpt in RESEARCH verbatim — best-effort rename that must not crash startup.

**No I/O in Update** — this package only exposes pure functions; the app calls them from a `tea.Cmd` (see app.go assignment), same as `preview.ReadAndHighlight` is called from `loadPreviewCmd` (`load.go:59-63`).

---

### `internal/workspace/revalidate.go` (utility, transform)

**Analog:** `internal/search/args.go` `BuildArgs` (`args.go:44-67`) — a pure function returning a fresh slice, fully table-testable, no side effects beyond `os.Stat`.

**Pattern** (RESEARCH Code Examples, D-08): `ReValidate([]string) []FolderState` where `FolderState{Path string; Missing bool}`; `Missing = err != nil || !fi.IsDir()`. **Flag, never prune** (anti-pattern in RESEARCH). Missing-ness is runtime-only — never written to TOML (RESEARCH anti-pattern: "Storing the 'missing' flag in the TOML").

---

### `internal/panes/foldersmodal.go` (component, event-driven + request-response)

**Analogs:** `internal/panes/searchbar.go` (textinput ownership + internal FSM + injected Styles) and `internal/panes/results.go` (stateful list pane with cursor + render states).

**Package purity rule** (`searchbar.go:1-5`, `results.go` header): "no hex literal and no direct lipgloss color constructor appears in this package (SC-5 / THM-01)." The modal styles ONLY via injected `theme.Styles` — add new style roles to `theme/styles.go` if needed (see Shared Patterns).

**Constructor + injected Styles** (`searchbar.go:72-87`): `NewFoldersModal(s theme.Styles) FoldersModal` storing `styles theme.Styles`; build the add-folder `textinput.New()` here. Enable suggestions per RESEARCH Pattern 3:
```go
ti := textinput.New()
ti.ShowSuggestions = true   // built-in completer — no external dep (D-02)
```

**Tab-completion suggestion source** (RESEARCH Pattern 3 + Pitfall 2 — the load-bearing correctness detail): on every input update, recompute from the typed value's PARENT dir and set **full candidate paths** (`filepath.Join(dir, name)`), directories only, because `textinput` matches by whole-value prefix:
```go
func refreshSuggestions(ti *textinput.Model) {
	val := ti.Value()
	dir, frag := filepath.Split(val)
	if dir == "" { dir = "." }
	entries, _ := os.ReadDir(dir)
	var sugg []string
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), frag) {
			sugg = append(sugg, filepath.Join(dir, e.Name())) // FULL path (Pitfall 2)
		}
	}
	ti.SetSuggestions(sugg)
}
```

**Update forwards to textinput** (`searchbar.go:178-191`): the `SearchBar.Update` idiom — forward the message to the owned `textinput`, return its `tea.Cmd`. Copy this shape for the add-folder field; after each update, call `refreshSuggestions`.

**Accessors + Set* seam helpers** (`searchbar.go:91-200`): expose `Folders() []string`, `SetFolders(...)`, cursor accessors, and an `AddInput() string` for tests, mirroring `Query()`/`SetQuery()`. These ARE the seams the test plan (RESEARCH §"Wave 0 Gaps") asserts against.

**Stateful list + render states** (`results.go:13-66`): `Results` holds `rows`, `cursor`, `scrollOffset`, a `resultState` enum, and renders exactly one state. The modal mirrors this: hold `folders []FolderState`, a `cursor`, and an inline-error string (D-03); render the folder list (with per-folder missing flag from D-08), the add input, and any validation error.

**SetWidth/SetHeight fan-out** (`searchbar.go:204-216`, `results.go:73-77`): `SetWidth(w)`/`SetHeight(h)` recording dims and fanning width into the textinput. The modal needs these so the app's `relayout` can size it before `lipgloss.Place` centers it.

**View renders a bordered block** (`searchbar.go:223-235`): `paneStyle(b.styles, focused).Width(b.width).Render(rows)` joins labeled rows with `lipgloss.JoinVertical`. The modal's `View()` returns the bordered dialog STRING that the app then centers (it does not place itself).

**Add validation** (RESEARCH WS-01/D-03): on Enter, `os.Stat` + `IsDir()`; reject with inline modal error if not a dir; on success `filepath.Abs` then append. `os.Stat` mirrors `revalidate.go`.

---

### `internal/app/app.go` (controller, event-driven — MODIFIED)

**Analog:** itself. Extend the existing FSM, epoch, and Cmd idioms — do not invent new patterns.

**Modal capture branch** (extend `handleKey`, `app.go:239-261`): the existing `handleKey` checks `ctrl+c` first (`app.go:241-243`), THEN pane-cycle. Insert the modal-capture branch **immediately after the `ctrl+c` guard and BEFORE the pane-cycle switch** (RESEARCH Pattern 1 + Pitfall 4) so Tab/`q`/search keys never leak to the panes behind:
```go
if key.Matches(msg, m.keys.Quit) && msg.String() == "ctrl+c" {
	return m, tea.Quit
}
if m.modalOpen {
	return m.handleModalKey(msg)   // Esc closes; everything else → modal
}
// ... existing NextPane/PrevPane/Widen/Narrow switch unchanged ...
```
Add `modalOpen bool` and `foldersModal panes.FoldersModal` fields to `Model` (alongside `searchbar`/`results`/`preview`, `app.go:58-60`). Add an "open modal" key (e.g. `f`) — route it in the focus-independent switch (`app.go:246-261`) and re-validate folders on open (D-08).

**Debounced save via epoch/token guard** (mirror `searchEpoch`, `app.go:63` + the stale-drop guard `app.go:153-155`): the search slice bumps `searchEpoch` and drops stale messages with `if msg.Epoch != m.searchEpoch { return m, nil }`. Copy this EXACT idiom for the save debounce — `saveToken int` field + `saveDebounceMsg{token int}`; the handler drops superseded tokens (RESEARCH Pattern 2):
```go
case saveDebounceMsg:
	if msg.token != m.saveToken { return m, nil }  // newer keystroke superseded — drop
	return m, m.saveNow()
```
`scheduleSave()` arms `tea.Tick(250*time.Millisecond, …)` (RESEARCH Pattern 2). Typing → `scheduleSave()`; discrete actions (folder add/remove, toggle flip) → `saveNow()` directly (D-11).

**Save Cmd discipline** (mirror `launchSearch`, `app.go:396-421` + `selectAndLoad`, `app.go:129-135`): `snapshotWorkspace()` reads model state **in Update** (like `launchSearch` reads `m.searchbar.*` at `app.go:407-415`), then the actual `workspace.Save(dir, ws)` runs **inside the returned `tea.Cmd`** (like the rg launch / `preview.LoadCmd` run off-loop). Return `saveOKMsg`/`saveErrMsg`. NEVER write in the Update body (anti-pattern).

**`startSearchFn` seam → add a `saveFn` seam** (`app.go:80-82`): the existing injectable `startSearchFn` field defaults to `search.StartSearch` and lets tests assert argv without a real subprocess. RESEARCH §"Wave 0 Gaps" mandates the identical idiom: add a `saveFn func(dir string, ws workspace.Workspace) error` field defaulting to `workspace.Save` so save-trigger tests assert calls without touching disk.

**Empty-paths short-circuit** (D-04, RESEARCH Pitfall 1): in `launchSearch`/its caller, guard `if len(m.paths)==0 { show "add a folder" prompt; return m,nil }` BEFORE building argv — `BuildArgs` with empty `Paths` makes rg search CWD. Also **delete** the `app.go:98-99` `if len(paths)==0 { paths = []string{"."} }` fallback so empty stays empty.

**`New` signature change** (`app.go:89`): `New(s theme.Styles, paths []string)` becomes `New(s, ws, dir, corrupt)` (RESEARCH Code Examples). Seed `m.paths` from `ws.Folders` (no `["."]`), restore searchbar via `SetQuery/SetInclude/SetExclude` + toggle setters (`searchbar.go:194-200`, D-06), store `dir`/`corrupt`. **Touch-point:** `newTestModel` (`app_test.go:22-26`) calls `New(...)` with the old signature — update it so existing tests compile (RESEARCH flags this explicitly).

**Auto-run on launch** (RESEARCH Code Examples, D-07): replace `Init() tea.Cmd { return nil }` (`app.go:138`) with `if len(m.paths) > 0 && m.searchbar.Query() != "" { return m.launchSearch() }`.

---

### `main.go` (route, request-response — MODIFIED)

**Analog:** itself, `main.go:33-46`. The current seed already resolves `config.ConfigDir()` (`main.go:35`, currently discarded `_ =`) and builds Styles (`main.go:38`).

**Wiring** (RESEARCH Code Examples): keep it absolutely minimal — replace `main.go:35` `_ = config.ConfigDir()` and `main.go:42` `app.New(styles, []string{"."})` with:
```go
dir := config.ConfigDir()
ws, corrupt, _ := workspace.Load(dir)          // corrupt → empty ws + flag (D-09)
styles := theme.NewStyles(theme.Miami1984())
model := app.New(styles, ws, dir, corrupt)
p := tea.NewProgram(model)
```
The preflight gate (`main.go:28-31`) stays FIRST and untouched (load happens after it, before `tea.NewProgram`).

---

## Shared Patterns

### Injected Styles only — no raw color (SC-5 / THM-01)
**Source:** `internal/theme/styles.go:56-88` (`NewStyles`)
**Apply to:** `foldersmodal.go` (modal frame, list rows, missing-folder flag, inline error)
The modal must consume `theme.Styles` and never reference hex/`lipgloss.Color` directly (the package-doc rule in `searchbar.go:1-5` and `results.go`). Add new style roles to `NewStyles` if the modal needs them (e.g. a `Missing` faint/warning style and an `Error` style), each derived from an existing Theme accent — exactly how the Phase 2/3 roles are added at `styles.go:67-87` (one accent → one style, `// SC-5` comment per line). Reuse existing roles where possible: `FocusedPane`/`BlurredPane` (border), `Banner`/`InactiveToggle` (muted+faint for missing folders), `FieldLabelActive` (labels).

### tea.Cmd I/O discipline (read state in Update, do I/O in the Cmd)
**Source:** `internal/preview/load.go:59-63` (`loadPreviewCmd`) and `internal/app/app.go:129-135,396-421`
**Apply to:** every workspace read/write and the debounce
Snapshot the struct in Update; perform `workspace.Save`/`workspace.Load` inside the returned closure. Same rule the search and preview slices already follow. Return an epoch/token-stamped result message.

### Epoch/token stale-drop guard
**Source:** `internal/app/app.go:63` (`searchEpoch`) + the `if msg.Epoch != m.searchEpoch { return m, nil }` guard repeated at `app.go:153,160,167,183,190,198,207,214`; preview mirror at `internal/preview/message.go:19-24`
**Apply to:** the debounced-save token (`saveToken`/`saveDebounceMsg`) and any restore-time async work
The debounce reuses this exact "bump a counter; drop stale" pattern — the most-established idiom in the codebase. Mirror its naming.

### Injectable seam for off-disk/off-process testing
**Source:** `internal/app/app.go:80-82` (`startSearchFn`) and `internal/search/stream.go:42-58` (`runRG` var) and `internal/preview/load.go` (`ReadAndHighlight` extracted from the Cmd)
**Apply to:** the new `saveFn` field on `Model`, and keep `workspace.Load`/`Save` as package functions taking `dir` (not calling `config.ConfigDir()` internally) so tests pass `t.TempDir()`
This is the codebase's universal testability pattern — every I/O boundary is a swappable function. RESEARCH §"Wave 0 Gaps" mandates the `saveFn` seam.

### Epoch-stamped exported message types
**Source:** `internal/preview/message.go:34-48` and `internal/search/message.go`
**Apply to:** new `saveOKMsg`/`saveErrMsg`/`saveDebounceMsg` (app-internal, unexported is fine since app handles its own) and any cross-package corrupt-notice message
Note: save messages stay **inside** `internal/app` (lowercase), unlike `preview`/`search` messages which are exported for cross-package consumption — only export if another package must type-switch on them.

### Doc-comment-per-field requirement traceability
**Source:** `internal/search/args.go:23-31`, `internal/preview/message.go:34-41`
**Apply to:** `Workspace`/`LastSearch`/`FolderState` structs and the new `keyMap` bindings (`keys.go:21-44` shows the established `// binding — purpose (REQ-ID)` comment style)
Every persisted field gets a `// … (PERS-0x / D-0x)` trailing comment.

## Test Patterns

### Pure / seam-tested unit tests (workspace package)
**Analog:** `internal/preview/load_test.go` (injects file content, asserts classification) and `internal/search/args_test.go` (table-driven pure `BuildArgs`)
**Apply to:** `workspace_test.go` (round-trip Marshal→Decode, strict-decode rejects unknown field), `store_test.go` (corrupt fixture → `.bak` created + `Default()` + flag, using `t.TempDir()`), `revalidate_test.go` (missing flag, not pruned). Use `testdata/{good,corrupt,unknown-field}.toml` fixtures (RESEARCH §"Recommended Project Structure"). The repo has no existing `testdata/` under search, so this establishes the fixture convention — golden via `x/exp/golden` (already an indirect dep, RESEARCH §"Test Framework").

### teatest/v2 integration tests (app package)
**Analog:** `internal/app/app_test.go:22-67` — `newTestModel` builds the model and `teatest.NewTestModel(t, m, teatest.WithInitialTermSize(...))`; `tm.Send(tea.KeyPressMsg{...})` + `teatest.WaitFor(...)` assert rendered output.
**Apply to:** `TestFoldersModal` (open via key, add/remove), `TestEmptyFoldersNoSearch` (D-04 — assert no rg with empty folders), `TestRestoreAutoRun` (inject `startSearchFn` spy, assert it fires only with folders+query), `TestRestoreSearchState`. **Critical:** update `newTestModel` (`app_test.go:22-26`) for the new `New(...)` signature so all existing tests keep compiling.

## No Analog Found

| File | Role | Data Flow | Reason |
|------|------|-----------|--------|
| — | — | — | None. Every new file maps to an established in-repo idiom. |

The two **genuinely new mechanisms** (no existing analog, build from RESEARCH excerpts) are:
- **Corrupt-file `.bak` recovery flow** (`store.go`) — bespoke ~20-line flow; RESEARCH §"Code Examples" gives the `backupCorrupt` excerpt verbatim. No library or repo precedent.
- **`lipgloss.Place` modal overlay** (`app.go` `View`) — RESEARCH Pattern 1 gives the exact `lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modal)` call; the repo has no prior overlay. Integrate into the existing `View()` (`app.go:473-497`) just before `tea.NewView(content)`.

## Metadata

**Analog search scope:** `internal/{config,search,preview,panes,app,theme}`, `main.go`, `go.mod`
**Files scanned:** 11 (config/paths.go, search/args.go, search/stream.go, search/message.go ref, preview/load.go, preview/message.go, panes/searchbar.go, panes/results.go, app/app.go, app/keys.go, app/app_test.go, theme/styles.go, main.go)
**Pattern extraction date:** 2026-06-22
