# Phase 4: Workspace Persistence - Research

**Researched:** 2026-06-22
**Domain:** On-disk TOML persistence (atomic, debounced autosave + safe restore) and the codebase's first modal-overlay dialog, in Bubble Tea v2 / Lip Gloss v2 / Bubbles v2.
**Confidence:** HIGH (stack is CLAUDE.md-locked and version-verified against live registries + `go doc`; only the autosave-debounce wiring and the modal overlay are genuinely new patterns, both verified against the installed v2 APIs)

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions
- **D-01:** Folders are managed in a **keypress-invoked modal overlay** (centered over the 3-pane layout, Esc to close) — NOT a persistent left column, NOT the results pane. The modal lists folders and hosts add + remove. Build it as the **reusable** dialog pattern Phase 5 (confirm) and Phase 7 (named-workspace) reuse.
- **D-02:** Add-folder uses a **text input with path tab-completion** (in scope this phase). No filesystem directory-browser. Relative paths resolve to absolute on add.
- **D-03:** Add is **validated**: a path that doesn't exist or isn't a directory shows an inline modal error and is NOT added. (This is the *add* rule; *restore* uses a softer "flag missing" rule — D-08.)
- **D-04:** **Empty folder list ⇒ search runs against nothing.** Results pane shows an "Add a folder to search" prompt; queries no-op until a folder exists. This **removes** today's implicit-CWD default (`paths = ["."]`). CWD is no longer an implicit search root.
- **D-05:** **NO multi-entry search history** (no ring buffer, no recall list, no picker). Instead: **last-search persistence**. Multi-entry history is deferred.
- **D-06:** Persisted last-search state = **query text + include/exclude globs + case/word/regex toggles**. Search input is **never cleared** when focus moves to the folders modal / preview / (future) editing. On relaunch the full last-search state restores into the search bar.
- **D-07:** On launch, after restoring last search, the app **auto-runs** the restored search — but **only when folders AND a non-empty query both exist**. An empty/fresh workspace just shows the "add a folder" prompt; no rg process spawned.
- **D-08:** Saved folders are **re-validated (stat-check) at two moments**: on launch, and each time the folders modal opens. Folders that no longer resolve to a directory are **flagged "missing"** (greyed/warning), **NOT auto-pruned**. User removes missing folders manually; search skips them.
- **D-09:** A **corrupt / unparseable** workspace file ⇒ fall back to a **default empty workspace** AND **notify** (status-line message), while **preserving** the corrupt file by renaming it to `.bak` (don't clobber). Honors "never destroy data silently." Formally narrows PERS-02 / SC-3's "recent search/replace history" to **"last search state."**
- **D-10:** In-progress query/glob text is **saved as-typed, debounced** (short idle window, Claude's discretion — e.g. ~250ms), so an un-submitted half-typed query survives a crash/quit.
- **D-11:** **Discrete deliberate actions write immediately (atomic), NOT debounced**: folder add/remove, toggle flips, (future) theme change. Continuous typing (D-10) is the ONLY debounced path. Both paths funnel through a **single atomic-write save function**.

### Claude's Discretion
- TOML workspace **schema shape and field names** (per `go-toml/v2`); forward-compatible enough for Phase 7's named-workspace manager to build on.
- Exact **debounce interval** (D-10) and the **atomic-write plumbing** (`renameio/v2`).
- **Tab-completion mechanics** for the add-folder input (D-02): completion source, cycling vs inline, prefix matching.
- The single workspace's **filename / location** under `config.ConfigDir()` (CLAUDE.md suggests `workspaces/*.toml`; naming is discretion, e.g. a `default` workspace file).
- Modal **styling**, **key bindings** to open the modal / remove a selected folder, "missing folder" visual treatment — all themed via injected `Styles` (no raw colors, Phase 1 SC-5).
- How the **active theme name** is serialized (fixed to Miami-1984 this phase; Phase 7 makes it switchable).

### Deferred Ideas (OUT OF SCOPE)
- **Real-time filesystem watching** (fsnotify live folder/file sync) — its own future phase. This phase ships on-demand re-validation (D-08) only.
- **Multi-entry search history + recall UI** (ring buffer + picker / shell-style ↑/↓ recall) — deferred (D-05); may return "if useful enough."
- **Built-in directory browser** for add-folder — tab-completion (D-02) covers the need.
- **Auto-prune missing folders** — rejected for D-08 (would lose temporarily-unmounted drives); may return as opt-in "clean up missing" later.
- **Multiple NAMED workspaces** (WS-04/WS-05) are **NOT deferred** — they are **Phase 7**, built on this phase's single-workspace layer.
</user_constraints>

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| WS-01 | User can add a folder to the active workspace | Modal overlay (Pattern 1) + add-folder textinput with built-in `textinput` suggestions (Pattern 3) + validated `os.Stat` IsDir add (D-03); folder list mutates → immediate atomic save (D-11). |
| WS-02 | User can remove a folder from the active workspace | Modal list cursor + remove keybinding → mutate `Workspace.Folders` → immediate atomic save (D-11) → re-seed `app.paths`. |
| WS-03 | User can view the list of folders in the workspace | Modal renders the folder list with per-folder missing flag from on-open re-validation (D-08). |
| PERS-01 | Workspace auto-saves with no explicit save action | Single `Save(Workspace)` atomic fn (renameio) reached via two triggers: debounced typing (D-10, `tea.Tick`) + immediate discrete actions (D-11). No save command exists. |
| PERS-02 | Saved state = folders + globs + theme + last search state | One TOML `Workspace` struct (Pattern: Schema) holding Folders, Includes, Excludes, Theme, and a `LastSearch` table (query+globs+toggles). "history" narrowed to last-search per D-09. |
| PERS-03 | On launch the app restores last-used state | `Load()` in `main.go` → seed `paths` seam (replaces CWD, D-04) → restore searchbar fields (D-06) → re-validate (D-08) → auto-run iff folders+query (D-07). Corrupt file → `.bak` + empty default + notify (D-09). |
</phase_requirements>

## Summary

This phase introduces the project's **persistence layer** and its **first modal dialog** — two genuinely new patterns on an otherwise-proven search/preview core. The persistence stack is fully locked by `CLAUDE.md` (`pelletier/go-toml/v2` strict decode, `google/renameio/v2` atomic write, `adrg/xdg` config dir, already an indirect dep), so the research focus is *correct usage*, not selection: how to express a forward-compatible TOML schema, how to fold a debounced-typing save (D-10) and an immediate discrete-action save (D-11) through one atomic write function entirely inside `tea.Cmd`s, and how to recover from a corrupt file by preserving it as `.bak` (D-09).

Two ecosystem facts simplify the UI work substantially. First, **Bubbles v2 `textinput` already ships autocomplete** (`SetSuggestions` / `ShowSuggestions` / `AcceptSuggestion`+`NextSuggestion` key bindings) — so path tab-completion (D-02) needs **no external dependency**; the only work is repopulating suggestions from the typed path's parent directory on each keystroke (prefix matching is value-prefix, not segment-aware, so suggestions must be full candidate paths). Second, **Lip Gloss v2 ships both `Place` and a `Canvas`/`Layer` compositor** — for a single centered modal over an already-rendered frame, `lipgloss.Place` over the composed body string is the lighter, lower-risk choice; the `Canvas`/`Layer` compositor is the heavier tool reserved for true z-ordered multi-layer composition (and carries the documented bubblezone-conflict caveat). The modal must integrate with the existing `Focus` FSM as a **modal-capture state**: while open it swallows all keys except Esc, so Tab/search keys don't leak to the panes behind it.

The restore-on-launch wiring threads cleanly through existing seams: the `paths []string` seam in `app.go` (today defaulting to `["."]`) becomes workspace-sourced (D-04), the searchbar's existing `SetQuery/SetInclude/SetExclude` + toggle setters restore last-search state (D-06), and `BuildArgs` already produces no search root when `Paths` is empty — but the app must **short-circuit before launching rg** on empty paths (D-04) rather than running rg with no path (which rg interprets as "search CWD recursively").

**Primary recommendation:** Build one `internal/workspace` package (schema + `Load`/`Save` + corrupt-file recovery, all pure or seam-tested), thread `Save` through a single `tea.Cmd` reached by a `tea.Tick` debounce (typing) and direct calls (discrete actions); build the modal as a reusable `internal/panes` overlay rendered with `lipgloss.Place`, integrated as a `modalOpen` capture state in the root model; and do all load/seed/auto-run wiring in `main.go` + `app.New`.

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| Workspace TOML schema + encode/decode | `internal/workspace` (data) | — | Pure, table-/golden-testable; no Bubble Tea. Mirrors `internal/search/args.go` purity discipline. |
| Atomic write + `.bak` corrupt recovery | `internal/workspace` (data) | `internal/config` (path) | File I/O + renameio live with the schema; path comes from `config.ConfigDir()`. |
| Debounced + immediate save triggers | `internal/app` (Update→Cmd) | `internal/workspace` (Save) | Trigger timing/epoch is app concern; the actual write is a pure `Save(ws)` the Cmd calls. |
| Folders modal overlay (open/list/add/remove) | `internal/panes` (view+state) | `internal/app` (focus capture) | Modal is a reusable pane component; the root model owns the modal-open capture FSM. |
| Path tab-completion | `internal/panes` (modal) | `internal/workspace` or a small fs helper (suggestion source) | `textinput` does the cycling; a helper lists sibling dirs for the typed prefix. |
| Restore-on-launch (load→seed→auto-run) | `main.go` + `internal/app` | `internal/workspace` (Load) | Launch wiring lives in main; seeding searchbar/paths + auto-run is app state. |
| Empty-folders no-op | `internal/app` | `internal/search` (BuildArgs guard) | App must NOT call rg when `paths` is empty (D-04); guard is an app-side branch before launch. |

## Standard Stack

> The stack is **LOCKED by CLAUDE.md** (§"Config dir & persistence", §"What NOT to Use"). Do not propose alternatives — these were chosen deliberately. Versions below are verified against live registries on 2026-06-22.

### Core (new this phase)
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| `github.com/pelletier/go-toml/v2` | v2.4.0 (latest; v2.0.0 published 2022-04-28) `[VERIFIED: Go module proxy + go doc Decoder/StrictMissingError]` | Encode/decode the workspace TOML; **strict decode** via `Decoder.DisallowUnknownFields()` | CLAUDE.md default for all TOML I/O; 2–5× faster than BurntSushi (unmaintained). Exposes `StrictMissingError` (`Errors []DecodeError`, `Unwrap() []error`) for clean error surfacing. |
| `github.com/google/renameio/v2` | v2.0.2 (published 2026-01-10) `[VERIFIED: Go module proxy + go doc WriteFile]` | Atomic file writes for save + (no-clobber) corrupt-file handling | Write-temp-then-rename so a crash mid-save never leaves a half/0-byte workspace file. `WriteFile(filename, data, perm, opts...)` mirrors `os.WriteFile`. Honors "never destroy data silently." |

### Supporting (already present)
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| `github.com/adrg/xdg` | v0.5.3 (already a **direct** dep) `[VERIFIED: go.mod]` | Resolve config dir | Already used by `config.ConfigDir()`. Workspace file lives under it; no new call needed beyond `config.ConfigDir()`. |
| `charm.land/bubbles/v2/textinput` | v2.1.0 (already present) `[VERIFIED: go doc]` | Add-folder input **+ built-in autocomplete** | `SetSuggestions`/`ShowSuggestions`/`CurrentSuggestion`/`MatchedSuggestions` + KeyMap `AcceptSuggestion`/`NextSuggestion`/`PrevSuggestion`. This is the tab-completion engine (D-02) — **no external completer dep.** |
| `charm.land/lipgloss/v2` | v2.0.4 (already present) `[VERIFIED: go doc Place/Canvas/Layer]` | Modal overlay rendering | `lipgloss.Place(w,h,Center,Center,modalStr)` over the composed body for the centered dialog (D-01). `Canvas`/`Layer` exist but are heavier — reserve for true z-stacking. |
| `charm.land/bubbletea/v2` | v2.0.7 (already present) `[VERIFIED: go doc Tick]` | Debounce + I/O Cmds | `tea.Tick(d, fn)` for the D-10 debounce timer; all file reads/writes in `tea.Cmd`s. |

### Alternatives Considered (and rejected per CLAUDE.md)
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| `go-toml/v2` | `BurntSushi/toml` | CLAUDE.md "What NOT to Use" — unmaintained, ~2–5× slower, no `DisallowUnknownFields` ergonomics. **Rejected.** |
| `renameio/v2` | `os.WriteFile` / direct overwrite | CLAUDE.md "What NOT to Use" — crash mid-write corrupts/zeroes the file, violates the safety constraint. **Rejected.** |
| `textinput` built-in suggestions | a `go-prompt`-style completer lib | Adds a heavyweight dependency for a feature `textinput` already provides (Tab-accept + cycle). **Rejected — use the built-in.** |
| `lipgloss.Place` overlay | `bubblezone/v2` / `Canvas`+`Layer` | Heavier; CLAUDE.md flags a Canvas/compositor↔bubblezone conflict caveat. For one centered modal, `Place` is sufficient and lowest-risk. Defer Canvas to a real multi-layer need. |
| `adrg/xdg` | `os.UserConfigDir` | Already chosen + wired in Phase 1; no reason to change. |

**Installation:**
```bash
# CLAUDE.md-locked persistence libs (new direct deps this phase):
GO111MODULE=on GOTOOLCHAIN=auto go get github.com/pelletier/go-toml/v2@v2.4.0
GO111MODULE=on GOTOOLCHAIN=auto go get github.com/google/renameio/v2@v2.0.2
# adrg/xdg, textinput, lipgloss, bubbletea are already present (go.mod).
# go-udiff is already an indirect dep (Phase 5 promotes it; NOT needed this phase).
```

**Version verification (performed 2026-06-22):**
- `go-toml/v2`: proxy `@v/list` shows v2.0.0 (2022-04-28) … v2.4.0 (2026-06-16). `go doc` confirms `Decoder.DisallowUnknownFields()` + `StrictMissingError{ Errors []DecodeError }`.
- `renameio/v2`: proxy `@latest` = v2.0.2 (2026-01-10). `go doc` confirms `WriteFile(filename, data, perm, opts...)`.
- `doublestar/v4`: latest v4.10.0 — **NOT recommended this phase** (ripgrep owns globbing; client-side glob validation is optional and unneeded for folder paths).

## Package Legitimacy Audit

> Ecosystem = **Go modules**. slopcheck 0.6.1 ran with `--ecosystem go`. **Read the go-toml note below — slopcheck produced a confirmed false positive on a CLAUDE.md-locked dependency.**

| Package | Registry | Age | Source Repo | slopcheck | Disposition |
|---------|----------|-----|-------------|-----------|-------------|
| `github.com/pelletier/go-toml/v2` | Go proxy | **4+ yrs** (v2.0.0 = 2022-04-28; latest tag v2.4.0 = 2026-06-16) | github.com/pelletier/go-toml | **[SLOP] — FALSE POSITIVE** | **APPROVED (keep).** See note. |
| `github.com/google/renameio/v2` | Go proxy | v2.0.2 = 2026-01-10 (repo years old) | github.com/google/renameio | [OK] | Approved |
| `github.com/bmatcuk/doublestar/v4` | Go proxy | v4.10.0 (mature) | github.com/bmatcuk/doublestar | [OK] | **Not used this phase** (optional only) |

**The go-toml [SLOP] verdict is a confirmed false positive — do NOT remove this package.** slopcheck's Go-ecosystem checker read the **most-recent tag time** (v2.4.0, 2026-06-16) as the package *creation* date and reported "created 6 days ago." Independent verification refutes this on three axes: (1) the Go module proxy reports `v2.0.0` published **2022-04-28** (4+ years old); (2) `go doc` against the real installed package confirms the documented `Decoder.DisallowUnknownFields()` and `StrictMissingError` API; (3) it is the explicit CLAUDE.md-locked, "What NOT to Use lists the *alternative*" dependency. The "No source repository linked" warning appeared for **all three** OK/SLOP packages alike — a quirk of how the Go proxy exposes metadata to slopcheck, not a real signal.

**Packages removed due to slopcheck [SLOP]:** none (the one [SLOP] is a verified false positive on a locked dep).
**Packages flagged [SUS]:** none.

*slopcheck WAS available (0.6.1). renameio/v2 is tagged `[VERIFIED]` (registry + `go doc` API confirmation). go-toml/v2 is tagged `[VERIFIED]` on the strength of the independent proxy-age + `go doc` API checks that override slopcheck's false positive — but the planner should still treat the install as a known-good locked dep and need not add a human-verify checkpoint.*

## Architecture Patterns

### System Architecture Diagram

```
                              ┌──────────────────────────────────────────────┐
   LAUNCH (main.go)           │                                              │
   ─────────────────          │             internal/workspace               │
   config.ConfigDir() ───────▶│  Load(dir) ──┬─ parse OK ─▶ Workspace{       │
                              │              │              Folders, Inc/Exc,│
                              │              │              Theme, LastSearch}│
                              │              └─ parse ERR ─▶ rename→.bak,     │
                              │                              return empty +   │
                              │                              CorruptErr (D-09)│
                              └───────┬──────────────────────────────────────┘
                                      │ Workspace (+ corrupt flag)
                                      ▼
   app.New(styles, ws) ──▶ seed paths[] (D-04, replaces ["."]) ────────────────┐
                       ├──▶ searchbar.SetQuery/SetInclude/SetExclude            │
                       │     + restore toggles (D-06)                           │
                       ├──▶ re-validate folders → missing flags (D-08)          │
                       └──▶ if len(paths)>0 && query!="" : auto-run (D-07) ──────┤
                                                                                 ▼
   RUNTIME (Update)                                          ┌──────── rg stream (existing)
   ────────────────                                          │
   key 'f' ─▶ modalOpen=true ─▶ re-validate (D-08) ─▶ Place(modal) over body
        modal captures ALL keys except Esc
        ├─ type path ─▶ textinput + repopulate suggestions from parent dir (D-02)
        ├─ Tab ─▶ textinput.AcceptSuggestion / NextSuggestion (D-02)
        ├─ Enter (add) ─▶ os.Stat IsDir? ─yes─▶ abs-path, append Folders,
        │                                        IMMEDIATE Save (D-11), re-seed paths[]
        │                                 ─no──▶ inline modal error (D-03)
        ├─ remove key ─▶ drop Folders[i], IMMEDIATE Save (D-11), re-seed paths[]
        └─ Esc ─▶ modalOpen=false

   searchbar typing (query/glob) ─▶ schedule tea.Tick(250ms) debounce ─┐
   toggle flip / folder add|remove ─▶ IMMEDIATE Save ─────────────────┤
   ctrl+c quit (debounce pending) ─▶ tea.Sequence(saveNow, Quit) ──────┤  (D-10 quit-flush)
                                                                       ▼
                              ┌──── saveCmd (tea.Cmd) ──▶ workspace.Save(ws)
                              │       ▲ ONE atomic write fn
                              │       │  renameio.WriteFile(path, toml, 0644)
                              └───────┘  (temp-on-same-fs + rename, fsync)

   empty paths[] ─▶ App SHORT-CIRCUITS before launchSearch (D-04):
                    results pane shows "Add a folder to search", NO rg spawn.
```

### Recommended Project Structure
```
internal/
├── workspace/              # NEW — persistence package (pure + seam-tested)
│   ├── workspace.go        #   Workspace schema struct + toml tags + Default()
│   ├── store.go            #   Load(dir)/Save(dir,ws): strict decode, renameio, .bak recovery
│   ├── revalidate.go       #   ReValidate([]Folder) → per-folder missing flags (D-08)
│   ├── workspace_test.go   #   round-trip golden + strict-decode + corrupt-fixture tests
│   └── testdata/           #   good.toml, corrupt.toml, unknown-field.toml fixtures
├── panes/
│   └── foldersmodal.go     # NEW — reusable modal overlay (list + add input + missing flags)
├── config/paths.go         # UNCHANGED — ConfigDir() already the seam
├── app/app.go              # MODIFIED — modalOpen capture state, save triggers, seed paths
└── search/args.go          # UNCHANGED — BuildArgs already empty-paths-clean; guard is app-side
main.go                     # MODIFIED — Load workspace, pass to app.New, drop ["."] default
```

### Pattern 1: Centered modal overlay via `lipgloss.Place` + a capture FSM state
**What:** Render the existing 3-pane `body` string, then overlay a centered, bordered modal on top of it; while the modal is open the root model captures all keys except Esc.
**When to use:** D-01 folders modal (and the Phase 5 confirm / Phase 7 named-workspace dialogs that reuse this exact pattern).
**Example:**
```go
// internal/app/app.go — View(): overlay the modal when open.
// Source: charm.land/lipgloss/v2 go doc (Place); verified 2026-06-22.
func (m Model) View() tea.View {
    // ... compute `content` (leftCol + preview + helpBar) as today ...
    if m.modalOpen {
        modal := m.foldersModal.View()                 // bordered dialog string
        content = lipgloss.Place(
            m.width, m.height,
            lipgloss.Center, lipgloss.Center,
            modal,                                       // centered over the frame
        )
        // (Optional dim: render body first, then Place modal over it — Place's
        //  whitespace fills the surround; for a true "see-through" dim you would
        //  use the Canvas/Layer compositor, which is heavier — defer per CLAUDE.md.)
    }
    v := tea.NewView(content)
    v.AltScreen = true
    v.MouseMode = tea.MouseModeCellMotion
    return v
}

// Update/handleKey: a modal-capture branch placed BEFORE the focus switch so the
// panes behind never see the keys (Tab must not cycle panes while the modal owns input).
func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
    if msg.String() == "ctrl+c" {                       // ctrl+c always wins
        return m, tea.Sequence(m.saveNow(), tea.Quit)   // flush pending debounce first (D-10)
    }
    if m.modalOpen {
        return m.handleModalKey(msg)                      // Esc closes; everything else → modal
    }
    // ... existing pane-cycle / focus routing unchanged ...
}
```
**Key nuance:** `lipgloss.Place` *replaces* the frame with the centered modal-on-whitespace; the panes behind are not visible through it. That is acceptable for a focused folders dialog. If a dimmed-backdrop look is wanted, that requires the `Canvas`/`Layer` compositor (`NewCanvas(w,h).Compose(bodyLayer).Compose(modalLayer.X(..).Y(..).Z(1))`) — heavier, and CLAUDE.md warns it can conflict with bubblezone. **Start with `Place`; only escalate to Canvas if a real backdrop need emerges.**

### Pattern 2: One atomic `Save`, two trigger paths (debounced + immediate)
**What:** A single pure-ish `workspace.Save(dir, ws) error` that does the atomic write, reached from the app by (a) a `tea.Tick` debounce for typing and (b) direct immediate calls for discrete actions — both as `tea.Cmd`s, never in `Update` body.
**When to use:** D-10 (debounced typing) + D-11 (immediate discrete actions) funneling through one writer (PERS-01).
**Example:**
```go
// internal/workspace/store.go — the ONE atomic writer.
// Source: github.com/google/renameio/v2 go doc (WriteFile); github.com/pelletier/go-toml/v2.
func Save(dir string, ws Workspace) error {
    if err := os.MkdirAll(dir, 0o755); err != nil { return err }   // ensure config dir exists
    data, err := toml.Marshal(ws)
    if err != nil { return err }
    path := filepath.Join(dir, "default.toml")
    // Atomic: temp-on-same-fs + rename; never a half/0-byte file (CLAUDE.md safety).
    return renameio.WriteFile(path, data, 0o644)
}

// internal/app/app.go — debounce token guards stale ticks (mirrors the searchEpoch idiom).
type saveDebounceMsg struct{ token int }

// scheduleSave bumps a token and arms a tea.Tick; only the latest token actually writes.
func (m *Model) scheduleSave() tea.Cmd {
    m.saveToken++
    tok := m.saveToken
    return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg {
        return saveDebounceMsg{token: tok}               // D-10 ~250ms idle window
    })
}

// Update: typing arms the debounce; discrete actions call saveNow() immediately.
case saveDebounceMsg:
    if msg.token != m.saveToken { return m, nil }        // a newer keystroke superseded — drop
    return m, m.saveNow()                                // collapse to the one writer

func (m Model) saveNow() tea.Cmd {                        // used by D-11 immediate path too
    ws := m.snapshotWorkspace()                          // build Workspace from current state
    dir := m.configDir
    return func() tea.Msg {
        if err := workspace.Save(dir, ws); err != nil {
            return saveErrMsg{err}                        // surface on status line
        }
        return saveOKMsg{}
    }
}
```
**Critical:** `snapshotWorkspace()` must be called in `Update` (reads model state) but the **write** runs inside the returned `tea.Cmd` (off the Update loop) — same discipline as the existing search/preview Cmds. Discrete actions (D-11) call `m.saveNow()` directly (no Tick); typing (D-10) returns `m.scheduleSave()`. On quit, wrap as `tea.Sequence(m.saveNow(), tea.Quit)` so the pending debounce flushes before exit (Pitfall 3 / OQ-2).

### Pattern 3: Path tab-completion with the built-in `textinput` suggestion engine
**What:** Use `textinput`'s native suggestion support; on every keystroke recompute the candidate list from the typed path's parent directory; Tab accepts/cycles.
**When to use:** D-02 add-folder completion — **no external dep.**
**Example:**
```go
// internal/panes/foldersmodal.go
// Source: charm.land/bubbles/v2/textinput go doc (SetSuggestions/ShowSuggestions/KeyMap); 2026-06-22.
ti := textinput.New()
ti.ShowSuggestions = true                                // enable the built-in completer
// KeyMap.NextSuggestion / AcceptSuggestion default to Tab-style bindings (verify exact keys).

// On each Update of the input, repopulate suggestions from the typed prefix's DIR:
func refreshSuggestions(ti *textinput.Model) {
    val := ti.Value()
    dir, frag := filepath.Split(val)                     // "src/pa" → dir="src/", frag="pa"
    if dir == "" { dir = "." }
    entries, _ := os.ReadDir(dir)
    var sugg []string
    for _, e := range entries {
        if e.IsDir() && strings.HasPrefix(e.Name(), frag) {
            sugg = append(sugg, filepath.Join(dir, e.Name()))  // FULL path — see nuance
        }
    }
    ti.SetSuggestions(sugg)
}
```
**Key nuance (verified via `go doc`):** `textinput` matches a suggestion only when the **whole current value is a prefix of the suggestion** (`MatchedSuggestions` filters by value-prefix). Therefore suggestions must be **full candidate paths** (`dir+name`), not bare basenames — otherwise nothing matches once the user has typed any directory segment. Filter to **directories only** (folders, not files) since only dirs are addable. Resolve to absolute (`filepath.Abs`) on the *add* action (D-02), not during completion.

### Pattern 4: Forward-compatible TOML schema with strict decode
**What:** A flat-ish `Workspace` struct with explicit `toml:"…"` tags and a nested `LastSearch` table, decoded with `DisallowUnknownFields()` so typos/garbage surface as errors (feeding the D-09 fallback), while staying additively extensible for Phase 7.
**When to use:** PERS-02 schema (Claude's discretion on shape).
**Example:**
```go
// internal/workspace/workspace.go
// Source: github.com/pelletier/go-toml/v2 go doc (Decoder.DisallowUnknownFields, StrictMissingError).
type Workspace struct {
    Version    int        `toml:"version"`            // schema version → forward migration hook (Phase 7)
    Folders    []string   `toml:"folders"`            // absolute paths (WS-01/02/03); missing-flag is runtime, not stored
    Theme      string     `toml:"theme"`              // "miami-1984" fixed this phase; Phase 7 switches it
    LastSearch LastSearch `toml:"last_search"`        // D-06 last-search state (NOT a history array — D-05)
}
type LastSearch struct {
    Query    string   `toml:"query"`
    Includes []string `toml:"includes"`
    Excludes []string `toml:"excludes"`
    Case     bool     `toml:"case_sensitive"`
    Word     bool     `toml:"whole_word"`
    Regex    bool     `toml:"regex"`
}
func Default() Workspace { return Workspace{Version: 1, Theme: "miami-1984"} }  // empty folders (D-04)

// store.go Load — strict decode; on ANY parse error, .bak the file and return Default()+corrupt flag.
func Load(dir string) (Workspace, bool, error) {            // (ws, corrupt, ioErr)
    path := filepath.Join(dir, "default.toml")
    f, err := os.Open(path)
    if errors.Is(err, fs.ErrNotExist) { return Default(), false, nil }  // fresh start, not corrupt
    if err != nil { return Default(), false, err }
    defer f.Close()
    var ws Workspace
    dec := toml.NewDecoder(f).DisallowUnknownFields()       // strict: unknown field → StrictMissingError
    if derr := dec.Decode(&ws); derr != nil {
        f.Close()
        backupCorrupt(path)                                  // rename → .bak, DON'T clobber (D-09)
        return Default(), true, nil                          // corrupt=true → app notifies + empty ws
    }
    return ws, false, nil
}
```
**Forward-compat for Phase 7:** keep the single-workspace file as `default.toml` under `config.ConfigDir()/workspaces/` so Phase 7's named manager can add sibling `*.toml` files without migrating this one; the `Version` field gives a migration hook. Decide whether `version` mismatch is a hard error or a best-effort decode (recommend: decode leniently on lower versions, treat higher-than-known as corrupt → `.bak`).

### Anti-Patterns to Avoid
- **Writing the workspace file in `Update`** — blocks the event loop. All file I/O goes in a `tea.Cmd` (Phase 2/3 discipline). Snapshot the struct in Update, write in the Cmd.
- **Saving on every keystroke** — D-10 mandates a debounce; un-debounced typing would fsync-thrash. Use one `tea.Tick` per idle window with a token guard.
- **Letting Tab/search keys leak to panes while the modal is open** — the modal must be a capture state checked *before* the existing focus/pane-cycle routing, else Tab cycles panes behind the dialog.
- **Running rg with empty `Paths`** — `BuildArgs` with no path makes rg search **CWD recursively** (rg's default), silently reintroducing the implicit-CWD behavior D-04 explicitly removes. **Guard app-side: if `len(paths)==0`, skip `launchSearch` entirely and show the prompt.**
- **Clobbering the corrupt file** — D-09 requires rename-to-`.bak`, never overwrite. Use a non-colliding `.bak` name (`default.toml.bak`, or timestamped if one already exists).
- **Auto-pruning missing folders** — D-08 forbids it; flag, don't delete.
- **Storing the "missing" flag in the TOML** — missing-ness is a runtime stat result (re-checked on launch + modal-open), not persisted state. Persist only the folder path.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Atomic file write | temp-file + `os.Rename` plumbing by hand | `renameio.WriteFile` | Handles temp-on-same-filesystem, fsync, perms, cleanup on error — the exact edge cases CLAUDE.md flags. |
| TOML encode/decode + strict mode | a parser or `encoding/*` shim | `go-toml/v2` `Marshal` + `Decoder.DisallowUnknownFields()` | Maintained, fast, and `StrictMissingError` gives structured per-field errors for D-09. |
| Path autocomplete UI (cycling, accept-on-Tab) | a custom completer + key handling | `textinput.SetSuggestions` + `ShowSuggestions` | Bubbles v2 ships it; only the *suggestion source* (reading sibling dirs) is yours. |
| Centered overlay positioning | manual cursor-position math | `lipgloss.Place(w,h,Center,Center,…)` | Lip Gloss computes the centering against the frame dimensions. |
| Config-dir resolution | hardcoded `~/.config` | `config.ConfigDir()` (already `adrg/xdg`) | XDG-correct, already wired in Phase 1. |
| Debounce timer | a goroutine + channel + `time.After` by hand | `tea.Tick` + token guard | Integrates with the MVU loop; the token guard (mirroring `searchEpoch`) drops stale ticks cleanly. |
| Flush-pending-work-on-quit | a manual blocking write in the key handler | `tea.Sequence(saveNow, tea.Quit)` | Runs the save Cmd to completion before the program tears down — MVU-correct, no event-loop blocking. |

**Key insight:** The entire persistence surface is "glue between four mature libraries." The only genuinely bespoke logic is (1) the corrupt→`.bak`→empty→notify recovery flow (D-09, ~20 lines), (2) the save-trigger debounce/immediate fan-in + quit-flush (D-10/D-11), and (3) the modal capture-FSM integration. Everything else is library calls.

## Runtime State Inventory

> This is a **greenfield persistence** phase (no rename/refactor of existing on-disk state — the workspace file does not yet exist). The inventory below covers the one real concern: the **behavioral default change** D-04 introduces.

| Category | Items Found | Action Required |
|----------|-------------|------------------|
| Stored data | **None.** No workspace file is written today — `config.ConfigDir()` is path-only (verified: `internal/config/paths.go` doc-comment "no reads, writes, or persistence happen here"). This phase creates the first persisted file. | New file format; no migration of existing data. |
| Live service config | None — no external services. | None. |
| OS-registered state | None. | None. |
| Secrets/env vars | `XDG_CONFIG_HOME` influences `config.ConfigDir()` (via `adrg/xdg`) — already handled; the workspace file simply lands under it. | None (existing behavior). |
| Build artifacts | None. | None. |
| **Behavioral default (not on-disk state, but a runtime contract change)** | `main.go:42` seeds `app.New(styles, []string{"."})` and `app.go:98-99` defaults empty `paths` to `["."]`. **D-04 removes the implicit CWD root.** | **Both spots must change:** `main.go` passes workspace folders (possibly empty); `app.New`'s `len(paths)==0 → ["."]` fallback must be **deleted** (empty must stay empty so D-04's "no search" prompt fires). |

**The canonical question — "after files are updated, what runtime systems still carry the old behavior?"** Answer: the `["."]` default lives in **two** places (`main.go:42` and `app.go:98-99`). Changing only one silently keeps CWD-search alive. Both must be addressed, and a test must assert that an empty workspace yields an empty `paths` (not `["."]`).

## Common Pitfalls

### Pitfall 1: Empty `Paths` silently searches CWD
**What goes wrong:** `BuildArgs` emits `--json … -- <query>` with no path args; ripgrep then searches the current working directory recursively. D-04's "search nothing" becomes "search everything under CWD."
**Why it happens:** ripgrep treats a missing path operand as "search `.`". `BuildArgs` is correct (it just appends `o.Paths...`); the bug is *calling* it with empty paths instead of short-circuiting.
**How to avoid:** In the app, branch **before** `launchSearch`: `if len(m.paths)==0 { m.results.ShowEmptyPrompt(); return m,nil }`. Also delete the `app.New` `["."]` fallback.
**Warning signs:** Results appear on a fresh first-launch with zero folders added; teatest shows matches when `Folders` is empty.

### Pitfall 2: `textinput` suggestions never match after typing a path segment
**What goes wrong:** You feed basenames (`pkg`, `cmd`) as suggestions; once the user types `src/`, the value `src/p` is no longer a prefix of `pkg`, so `MatchedSuggestions` returns nothing and Tab does nothing.
**Why it happens:** `textinput` filters suggestions by *whole-value prefix*, not by the last path segment.
**How to avoid:** Always set **full candidate paths** (`filepath.Join(dir, name)`) as suggestions; recompute on every keystroke from the typed value's parent dir.
**Warning signs:** Completion works at the top level but stops once a `/` is typed.

### Pitfall 3: Debounced save races with quit (un-submitted text lost)
**What goes wrong:** User types, then quits within the 250ms window; the `tea.Tick` never fires; the half-typed query is lost — exactly what D-10 promises to preserve.
**Why it happens:** The debounce delays the write; quit aborts pending Cmds.
**How to avoid:** On quit (the `q`/`ctrl+c` path that calls `tea.Quit`), issue a **final synchronous-ish `saveNow()`** via a small `tea.Sequence(m.saveNow(), tea.Quit)` so the last state flushes before exit. (Discrete actions are already immediate, so only the typing path needs the quit-flush.) **Implemented in Plan 04-02 Task 2** — the ctrl+c branch returns `tea.Sequence(m.saveNow(), tea.Quit)` and `TestQuitFlushesPendingSave` asserts no data loss on immediate quit.
**Warning signs:** Quit immediately after typing → restart shows stale/older query.

### Pitfall 4: Modal keys leak to the panes behind it
**What goes wrong:** Tab (pane-cycle) or `q` reaches the root focus router while the modal is open, cycling panes or quitting from inside the dialog.
**Why it happens:** The existing `handleKey` runs pane-cycle/focus logic unconditionally.
**How to avoid:** Add the `if m.modalOpen { return m.handleModalKey(msg) }` capture branch *before* the pane-cycle switch (after only the `ctrl+c` unconditional quit). Esc closes the modal; the modal's own input handles Tab as suggestion-accept.
**Warning signs:** Pressing Tab inside the add-folder field changes the focused pane border behind the modal.

### Pitfall 5: Strict decode rejects a *future* (Phase 7) field and nukes a good file
**What goes wrong:** A Phase-7-written file with a new field is opened by this phase's strict decoder → `StrictMissingError` → treated as corrupt → `.bak`'d, losing the user's data.
**Why it happens:** `DisallowUnknownFields()` is intentionally strict; forward fields look like garbage.
**How to avoid:** Gate strictness on the `Version` field: only `.bak`-on-unknown-field for files at or below the known version; for higher versions, prefer a clear "newer version" message over destructive fallback. Recommend documenting this version-handshake decision explicitly (Open Q1).
**Warning signs:** Downgrading the binary corrupts a workspace written by a newer build.

### Pitfall 6: `MkdirAll` missing before first save
**What goes wrong:** First-ever save fails because `config.ConfigDir()/workspaces/` doesn't exist (`ConfigDir` is path-only and never created the dir).
**Why it happens:** Phase 1 deliberately didn't create the directory.
**How to avoid:** `os.MkdirAll(dir, 0o755)` at the top of `Save` (and before `renameio.WriteFile`, which needs the dir to exist for its temp file).
**Warning signs:** First autosave returns an ENOENT error on a clean machine.

## Code Examples

### Corrupt-file `.bak` preservation (D-09)
```go
// internal/workspace/store.go
// No library does this — it's the bespoke "never destroy data silently" flow.
func backupCorrupt(path string) {
    bak := path + ".bak"
    if _, err := os.Stat(bak); err == nil {
        bak = path + "." + time.Now().Format("20060102-150405") + ".bak" // don't clobber an old .bak
    }
    _ = os.Rename(path, bak) // best-effort; failure to rename must not crash startup
}
```

### Restore-and-auto-run wiring (main.go + app.New, D-04/D-06/D-07)
```go
// main.go — replaces the []string{"."} seed.
// Source: existing main.go:33-42 seam + workspace.Load contract above.
dir := config.ConfigDir()
ws, corrupt, _ := workspace.Load(dir)               // corrupt → empty ws + flag (D-09)
styles := theme.NewStyles(theme.Miami1984())
model := app.New(styles, ws, dir, corrupt)          // pass ws + dir + corrupt notice
p := tea.NewProgram(model)

// app.New: seed paths from ws.Folders (NO ["."] fallback — D-04), restore searchbar (D-06),
// and Init() decides auto-run (D-07).
func (m Model) Init() tea.Cmd {
    if len(m.paths) > 0 && m.searchbar.Query() != "" {
        return m.launchSearch()                      // auto-run only when both present (D-07)
    }
    return nil                                        // else: "add a folder" prompt, no rg
}
```

### On-open folder re-validation (D-08)
```go
// internal/workspace/revalidate.go
type FolderState struct{ Path string; Missing bool }
func ReValidate(folders []string) []FolderState {
    out := make([]FolderState, len(folders))
    for i, p := range folders {
        fi, err := os.Stat(p)
        out[i] = FolderState{Path: p, Missing: err != nil || !fi.IsDir()}  // flag, don't prune
    }
    return out
}
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Hand-rolled completer libs (go-prompt) for TUI autocomplete | Bubbles v2 `textinput` native `SetSuggestions`/`ShowSuggestions` | Bubbles v2 (2026) | No external completer dep needed for D-02. |
| `lipgloss.Place`/`JoinVertical` overlay only | Lip Gloss v2 adds `Canvas`/`Layer` compositor for z-stacked layers | Lip Gloss v2.0 (Jun 2026) | True backdrop-dim overlays are now possible — but `Place` remains the lighter choice for a single modal. |
| `os.WriteFile` then hope | `renameio/v2` atomic write | mature | Crash-safe saves; matches the project safety constraint. |

**Deprecated/outdated:** `BurntSushi/toml` (unmaintained — CLAUDE.md). Bubble Tea/Lip Gloss/Bubbles **v1** (legacy — this repo is v2 throughout).

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|-------|---------|---------------|
| A1 | `textinput` default `NextSuggestion`/`AcceptSuggestion` bindings are Tab-friendly (the KeyMap fields exist and are verified; the exact default *keys* were not dumped). | Pattern 3 | If the default key isn't Tab, the planner must set `KeyMap.AcceptSuggestion`/`NextSuggestion` explicitly to Tab — a one-line config, low risk. |
| A2 | A non-dimmed `lipgloss.Place` overlay (panes hidden behind the modal, not see-through) is acceptable UX for the folders dialog. | Pattern 1 | If a dimmed backdrop is required, escalate to `Canvas`/`Layer` (heavier, bubblezone caveat). Confirm desired look at plan/UI time. |
| A3 | Workspace file name = `default.toml` under `ConfigDir()/workspaces/`; Phase 7 adds sibling named files. | Pattern 4 | Purely a naming choice (D-discretion); changing it later is trivial before any file ships. |
| A4 | `version` mismatch handling (lenient-decode-lower / corrupt-higher) is the right forward-compat rule. | Pitfall 5 / Open Q1 | If Phase 7 chooses a different migration strategy, this phase's strict-vs-version gate may need adjustment — surfaced as Open Q1. |
| A5 | ~250ms is a good debounce idle window (D-10 left it to discretion). | Pattern 2 | Too short = fsync churn; too long = more data-loss-on-crash window. 250ms is a safe middle; tune if needed. |

## Open Questions (RESOLVED)

1. **Schema version handshake for forward-compat (Phase 7).** — **RESOLVED (planner disposition):** non-destructive for higher-than-known versions. Strict decode `.bak`s only genuine parse failures (D-09); a *higher* `Version` field is treated as "written by a newer build" and is NOT clobbered. Plan 04-01 (workspace store) implements lenient-decode-on-lower / preserve-on-higher per Pitfall 5; the destructive `.bak` path is reserved for true `StrictMissingError` parse failures.
   - What we know: a `Version` field + strict decode lets us detect drift; `StrictMissingError` fires on unknown fields.
   - What's unclear: whether a *higher-than-known* version should be treated as corrupt (`.bak` + empty, destructive) or shown as "written by a newer version, refusing to load" (non-destructive).
   - Recommendation: **non-destructive** for higher versions (don't `.bak` a newer-but-valid file); `.bak` only for genuine parse failures. Plan should pick one explicitly.

2. **Quit-flush of the debounced save (D-10 vs the quit path).** — **RESOLVED:** YES, flush on quit. Plan 04-02 Task 2 replaces the ctrl+c branch's `return m, tea.Quit` with `return m, tea.Sequence(m.saveNow(), tea.Quit)`, so a pending debounced (half-typed) query is written synchronously before the program exits. `TestQuitFlushesPendingSave` asserts the saveFn spy is invoked exactly once before quit — D-10's "survives quit" promise is now enforced, not just recommended (see Pitfall 3, threat T-04-11).
   - What we know: discrete actions save immediately; typing is debounced.
   - What's unclear: whether the existing quit keybindings should flush a pending debounced save before `tea.Quit`.
   - Recommendation: yes — wrap quit as `tea.Sequence(m.saveNow(), tea.Quit)` when a debounce is pending (Pitfall 3). Cheap insurance for D-10's "survives quit" promise.

3. **Status-line surface for the corrupt-file notice (D-09) and save errors.** — **RESOLVED:** a transient `statusMsg` string field on the root Model, rendered above the help bar in the AccentCyan warning style when non-empty. Plan 04-02 Task 2 adds this field and routes `saveOKMsg`/`saveErrMsg` (and Plan 03's corrupt-file notice) through it — no separate status-line component, the help-bar row is reused.
   - What we know: D-09 wants a user notification; there is no status-line component yet (the help bar is the only bottom row).
   - What's unclear: whether to reuse the help-bar row, add a transient status line, or show the notice inside the (auto-opened?) modal.
   - Recommendation: a small transient status message rendered above/over the help bar; planner decides placement. This also serves save-error feedback.

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|------------|------------|-----------|---------|----------|
| Go toolchain | build/test | ✓ | 1.22.2 local; go.mod targets 1.25.0 (auto-toolchain) | Use `GO111MODULE=on GOTOOLCHAIN=auto` prefix (per MEMORY.md) so module resolution works. |
| `go-toml/v2` | TOML I/O | ✓ (registry) | v2.4.0 | None needed — locked dep. |
| `renameio/v2` | atomic write | ✓ (registry) | v2.0.2 | On Linux/macOS (project target) works; Windows is out of scope per REQUIREMENTS. |
| `adrg/xdg` | config dir | ✓ (go.mod) | v0.5.3 | Already wired. |
| ripgrep (`rg`) | auto-run on restore (D-07) | runtime dep (preflight-gated) | — | Preflight already guards absence (Phase 1, UI-03); restore auto-run inherits that gate. |

**Missing dependencies with no fallback:** none.
**Missing dependencies with fallback:** Go local toolchain is 1.22.2 while go.mod declares 1.25.0 — the `GOTOOLCHAIN=auto` prefix (MEMORY.md) resolves this; all build/test commands MUST carry `GO111MODULE=on GOTOOLCHAIN=auto`.

## Validation Architecture

> `workflow.nyquist_validation = true` (verified in `.planning/config.json`) — section included.

### Test Framework
| Property | Value |
|----------|-------|
| Framework | Go stdlib `testing` + `github.com/charmbracelet/x/exp/teatest/v2` (TUI) + `x/exp/golden` (golden files, already an indirect dep) |
| Config file | none — `go test ./...` |
| Quick run command | `GO111MODULE=on GOTOOLCHAIN=auto go test ./internal/workspace/...` |
| Full suite command | `GO111MODULE=on GOTOOLCHAIN=auto go test ./...` |

### Phase Requirements → Test Map
| Req ID | Behavior | Test Type | Automated Command | File Exists? |
|--------|----------|-----------|-------------------|-------------|
| PERS-02 | Workspace round-trips through TOML (Marshal→Decode == original) | unit (golden/round-trip) | `go test ./internal/workspace -run TestRoundTrip` | ❌ Wave 0 |
| PERS-02 | Strict decode rejects unknown field → returns `StrictMissingError` path | unit | `go test ./internal/workspace -run TestStrictDecode` | ❌ Wave 0 |
| PERS-03 / D-09 | Corrupt fixture → `.bak` created, original gone, `Default()` returned, corrupt flag true | unit (fixture) | `go test ./internal/workspace -run TestCorruptRecovery` | ❌ Wave 0 |
| PERS-01 / D-11 | Folder add/remove triggers an immediate `Save` (one atomic write) | unit (seam: inject Save spy) | `go test ./internal/app -run TestImmediateSaveOnFolderChange` | ❌ Wave 0 |
| PERS-01 / D-10 | Typing arms a debounce; only the latest token writes (stale tokens dropped) | unit (token guard) | `go test ./internal/app -run TestDebouncedSave` | ❌ Wave 0 |
| PERS-01 / D-10 | Quit (ctrl+c) within the debounce window flushes the pending save before exit (no data loss) | unit (seam: Save spy + tea.Sequence) | `go test ./internal/app -run TestQuitFlushesPendingSave` | ❌ Wave 0 |
| WS-01 / D-03 | Add: non-existent / non-dir path → inline error, NOT added | unit | `go test ./internal/panes -run TestAddFolderValidation` | ❌ Wave 0 |
| WS-01/02/03 | Modal opens (key), lists folders, add appends, remove drops | teatest/v2 | `go test ./internal/app -run TestFoldersModal` | ❌ Wave 0 |
| WS-03 / D-08 | Re-validate flags a missing folder, does NOT prune it | unit | `go test ./internal/workspace -run TestReValidateMissing` | ❌ Wave 0 |
| D-04 | Empty `Folders` ⇒ empty `paths` (no `["."]`) ⇒ no rg, prompt shown | teatest/v2 + unit | `go test ./internal/app -run TestEmptyFoldersNoSearch` | ❌ Wave 0 |
| PERS-03 / D-07 | On launch with folders+query: search auto-runs; with empty: no rg | teatest/v2 (inject startSearchFn spy) | `go test ./internal/app -run TestRestoreAutoRun` | ❌ Wave 0 |
| D-06 | Searchbar fields (query/globs/toggles) restore from workspace | unit (searchbar setters) | `go test ./internal/app -run TestRestoreSearchState` | ❌ Wave 0 |

### Sampling Rate
- **Per task commit:** `GO111MODULE=on GOTOOLCHAIN=auto go test ./internal/workspace/... ./internal/panes/... ./internal/app/...`
- **Per wave merge:** `GO111MODULE=on GOTOOLCHAIN=auto go test ./...`
- **Phase gate:** full suite green + `go vet ./...` before `/gsd:verify-work`.

### Wave 0 Gaps
- [ ] `internal/workspace/workspace_test.go` — round-trip + strict-decode (PERS-02)
- [ ] `internal/workspace/store_test.go` + `testdata/{good,corrupt,unknown-field}.toml` — corrupt recovery + `.bak` (PERS-03/D-09)
- [ ] `internal/workspace/revalidate_test.go` — missing-flag-not-prune (WS-03/D-08)
- [ ] `internal/panes/foldersmodal_test.go` — add-validation, suggestion source (WS-01/D-02/D-03)
- [ ] `internal/app/app_test.go` additions — immediate vs debounced save, quit-flush, empty-folders no-rg, restore auto-run, restore search state (PERS-01/D-04/D-06/D-07/D-10/D-11); reuse the existing `startSearchFn` injection seam (`app.go:82`) so no real rg spawns.
- [ ] No framework install needed — `testing` + `teatest/v2` + `golden` already present.
- [ ] The `app.New` signature change (adding workspace/dir/corrupt params) will require updating the existing `newTestModel` helper (`app_test.go:22-26`) — flag as a touch-point so current tests keep compiling.

*Inject a `Save` function seam (a field defaulting to `workspace.Save`, mirroring `startSearchFn`) so save-trigger tests assert calls without touching disk.*

## Sources

### Primary (HIGH confidence)
- `go doc` (live, against installed/resolved modules, 2026-06-22): `charm.land/lipgloss/v2` (`Place`, `Canvas`, `Layer`), `charm.land/bubbles/v2/textinput` (`Model` suggestion methods, `KeyMap`), `charm.land/bubbletea/v2` (`Tick`, `Sequence`), `github.com/pelletier/go-toml/v2` (`Decoder`, `DisallowUnknownFields`, `StrictMissingError`), `github.com/google/renameio/v2` (`WriteFile`).
- Go module proxy (proxy.golang.org, 2026-06-22): `go-toml/v2` versions (v2.0.0 2022-04-28 … v2.4.0 2026-06-16), `renameio/v2` v2.0.2 (2026-01-10), `doublestar/v4` v4.10.0.
- Repo source (verified signatures): `internal/config/paths.go`, `main.go:33-42`, `internal/app/app.go` (paths seam :68/:98-99, `New` :89, argv reads :407-415, `startSearchFn` seam :82), `internal/panes/searchbar.go` (Query/Includes/Excludes + Set*/Toggle* + sub-focus FSM), `internal/search/args.go` (`SearchOpts.Paths`, `BuildArgs`), `internal/theme/theme.go`, `internal/app/app_test.go` (teatest/v2 pattern), `go.mod`, `.planning/config.json`.

### Secondary (MEDIUM confidence)
- `CLAUDE.md` §"Config dir & persistence", §"What NOT to Use", §"Version Compatibility" — locked stack rationale (treated as authoritative directives, not independently re-verified beyond version checks above).

### Tertiary (LOW confidence)
- slopcheck 0.6.1 go-ecosystem output — produced a **confirmed false positive** on go-toml/v2 (mis-read tag age); used only as a prompt to independently verify package age via the proxy. Not relied upon for any disposition.

## Project Constraints (from CLAUDE.md)

- **Persistence stack is LOCKED:** `pelletier/go-toml/v2` (strict decode → clear errors/fallback), `google/renameio/v2` (atomic writes), `adrg/xdg` (config dir). Do not substitute.
- **What NOT to Use:** `BurntSushi/toml`, `ioutil.WriteFile`/direct overwrite, in-Go glob matching, hardcoded `~/.config`, Bubble Tea/Lip Gloss/Bubbles v1, mixing v1+v2.
- **Never destroy data silently** (project constraint) — generalizes to D-09 corrupt-file `.bak` preservation, atomic save (D-11), and the D-10 quit-flush (half-typed query survives quit).
- **No raw colors in panes** (Phase 1 SC-5) — the folders modal + missing-folder flag must style via injected `theme.Styles` only.
- **`tea.Cmd` I/O discipline** (Phases 2-3) — all workspace reads/writes and the debounce run in `tea.Cmd`s, never in `Update`.
- **Go invocation** (MEMORY.md) — prefix every `go` command with `GO111MODULE=on GOTOOLCHAIN=auto` or imports error against the 1.22.2 local toolchain / 1.25.0 go.mod target.

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH — every library version verified against the live Go module proxy + `go doc` API surface; stack is CLAUDE.md-locked so no selection risk.
- Architecture (schema, save fan-in, restore wiring): HIGH — all target seams read and signatures confirmed in-repo; patterns mirror established Phase 2/3 idioms.
- Modal overlay: MEDIUM-HIGH — `Place` vs `Canvas` APIs verified; the dim-backdrop UX choice (A2) is the one open design call.
- Tab-completion: HIGH — `textinput` suggestion API verified; the value-prefix-matching nuance (Pitfall 2) is the key correctness detail.
- Pitfalls: HIGH — each traced to a verified code path or a verified API behavior.

**Research date:** 2026-06-22
**Valid until:** 2026-07-22 (stable, locked stack; re-verify only if charm v2 minor bumps land before planning)
