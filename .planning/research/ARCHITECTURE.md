# Architecture Research

**Domain:** Go + Bubble Tea multi-pane TUI (VS Code-style search/replace utility)
**Researched:** 2026-06-19
**Confidence:** HIGH

The single most useful reference for this project is **charmbracelet/crush** — Charm's own
production TUI of comparable complexity (multi-pane, subprocess/backend streaming, dialogs,
themes, diff views). Its "smart root model + dumb components + centralized Styles" pattern is
the de-facto standard for apps at this scale and is the spine of the recommendation below.

## Standard Architecture

### System Overview

```
┌─────────────────────────────────────────────────────────────────────┐
│                       Bubble Tea Runtime (event loop)                 │
│         tea.Program — owns terminal, single message channel           │
└───────────────┬──────────────────────────────────┬──────────────────┘
                │ msgs in                  cmds out  │  (p.Send from goroutines)
                ▼                                     ▼
┌─────────────────────────────────────────────────────────────────────┐
│                    Root Model  (AppModel) — ROUTER                    │
│  • owns layout, window size, global keymap, focus state, theme        │
│  • priority dispatch: dialogs → global keys → focused pane            │
│  ┌──────────────┬───────────────┬──────────────┬─────────────────┐   │
│  │ Search Bar   │ Results List  │ Preview Pane  │ Dialog/Overlay  │   │
│  │ (query +     │ (bubbles/list │ (viewport +   │ stack (modal:   │   │
│  │  inc/exc     │  grouped by   │  Chroma hl +  │  replace confirm│   │
│  │  globs)      │  file)        │  inline edit) │  theme picker,  │   │
│  │              │               │               │  workspace mgr) │   │
│  └──────┬───────┴───────┬───────┴──────┬───────┴────────┬────────┘   │
│         │ each child = independent Model (Init/Update/View)           │
└─────────┼───────────────┼──────────────┼────────────────┼───────────┘
          │               │               │                │
          ▼               ▼               ▼                ▼
┌─────────────────────────────────────────────────────────────────────┐
│                    Service / Domain Layer (no tea import)             │
│  ┌───────────┐ ┌────────────┐ ┌──────────┐ ┌──────────┐ ┌─────────┐  │
│  │ search    │ │ replace     │ │ theme    │ │ workspace│ │ config  │  │
│  │ (rg exec, │ │ (apply/diff │ │ (load    │ │ (autosave│ │ (paths, │  │
│  │  --json   │ │  /undo log) │ │  built-in│ │  named   │ │  XDG    │  │
│  │  stream)  │ │             │ │  +custom)│ │  state)  │ │  dirs)  │  │
│  └─────┬─────┘ └──────┬──────┘ └────┬─────┘ └────┬─────┘ └────┬────┘  │
└────────┼──────────────┼─────────────┼────────────┼───────────┼───────┘
         ▼              ▼              ▼            ▼           ▼
   ripgrep subprocess  filesystem   theme files   workspace JSON   $XDG_CONFIG
   (stdout pipe)       (read/write) (TOML/JSON)    files            /tui-search/
```

### Component Responsibilities

| Component | Responsibility | Typical Implementation |
|-----------|----------------|------------------------|
| **Root Model (AppModel)** | Layout, window-size fan-out, global keymap, focus state machine, theme distribution, dialog stack, message routing | One `struct` implementing `tea.Model`; `Update` is a priority dispatcher |
| **Search Bar** | Query + include/exclude glob inputs; emits "run search" command | 3× `bubbles/textinput`, internal sub-focus among the fields |
| **Results List** | Display streamed matches grouped by file; selection; scroll | `bubbles/list` with custom delegate, OR a custom viewport-backed list if grouping/perf demands it |
| **Preview Pane** | Render selected file with syntax highlight; inline edit mode | `bubbles/viewport` (read) + `bubbles/textarea` (edit) + Chroma for highlighting |
| **Dialog/Overlay stack** | Modal flows: replace diff/confirm, theme picker, workspace manager, help | Stack of small `tea.Model`s; top of stack captures all input |
| **search service** | Build `rg --json` args from query+globs, exec, stream stdout incrementally | `os/exec` + `bufio.Scanner` + `p.Send`/channel-fed `tea.Cmd` |
| **replace service** | Compute diffs, apply edits atomically, write undo journal | Pure Go file I/O; produces diff structs the UI renders |
| **theme service** | Load built-in + custom theme files into a `Theme` struct; validate | TOML/JSON decode → `Theme` → `Styles` factory |
| **workspace service** | Load/save named workspaces; debounced autosave | JSON files in config dir; one "active workspace" pointer |
| **config service** | Resolve XDG paths, locate `rg`, app-level prefs | `os.UserConfigDir()` + small loader |

## Recommended Project Structure

```
tui-search/
├── main.go                    # wire config, build root model, tea.NewProgram
├── internal/
│   ├── tui/                   # ALL Bubble Tea code lives here
│   │   ├── app.go             # root AppModel: Update router, focus, dialog stack
│   │   ├── keys.go            # global keymap (bubbles/key bindings + help)
│   │   ├── msgs.go            # typed messages crossing component boundaries
│   │   ├── layout.go          # size computation, JoinHorizontal/Vertical composition
│   │   ├── searchbar/         # query + glob inputs component
│   │   ├── results/           # results list component + item delegate
│   │   ├── preview/           # viewport + textarea + highlight glue
│   │   └── dialog/            # overlay stack + replace-confirm, theme-picker, workspace-mgr
│   ├── search/                # rg invocation + --json streaming parser (NO tea import)
│   ├── replace/               # diff, apply, undo journal (NO tea import)
│   ├── theme/                 # Theme struct, Styles factory, built-in + file loaders
│   ├── workspace/             # named workspace model + autosave
│   └── config/                # XDG paths, rg discovery, app prefs
├── themes/                    # embedded built-in theme files (//go:embed), incl. Miami-1984
└── go.mod
```

### Structure Rationale

- **`internal/tui/` vs `internal/<service>/`:** Hard boundary. Service packages MUST NOT import
  Bubble Tea/Lip Gloss. They expose plain Go functions/structs and channels. The TUI layer wraps
  them in `tea.Cmd`s. This keeps domain logic testable without a terminal and prevents the classic
  "everything tangled in Update" mess.
- **Component-per-folder under `tui/`:** Each pane is an independent `tea.Model`. The root composes
  them. Mirrors Crush's `pages/components` layout.
- **`msgs.go` as a shared vocabulary:** All cross-component messages are typed and defined in one
  place so routing stays legible.
- **`//go:embed themes/`:** Built-in themes ship in the binary (single self-contained binary goal);
  custom themes are loaded from the config dir at runtime via the same decoder.

## Architectural Patterns

### Pattern 1: Smart Root Model, Dumb Components (tree-of-models)

**What:** One root `AppModel` owns global concerns and routes messages to child models. Children
are self-contained `tea.Model`s with their own `Init/Update/View`. (Crush's exact pattern; also the
leg100 "tree-of-models" recommendation.)
**When to use:** Any app with >2 panes or modal dialogs. This project qualifies clearly.
**Trade-offs:** Root `Update` grows; mitigate by delegating to helper methods per message family.
Alternative composition libs (`bubbleboxer`, `bubblezone`) exist but add a dependency for what is
~100 lines of routing; recommend hand-rolling for control.

**Example:**
```go
func (m AppModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    switch msg := msg.(type) {
    case tea.WindowSizeMsg:                 // broadcast to all children
        m.size = msg
        return m.propagateSize()
    case tea.KeyMsg:
        if m.dialogs.Active() {             // 1. dialogs capture input first
            return m.updateDialog(msg)
        }
        if cmd, handled := m.globalKeys(msg); handled { // 2. global shortcuts
            return m, cmd
        }
        return m.routeToFocused(msg)        // 3. focused pane
    }
    return m.routeToAll(msg)                // non-key msgs fan out as needed
}
```

### Pattern 2: Streaming Subprocess via Channel-Fed Commands

**What:** Long-running `rg` runs in a goroutine started by a `tea.Cmd`. Output is parsed line-by-line
(`rg --json`, NDJSON: `begin`/`match`/`context`/`end`/`summary`) and pushed into the program. Two
viable mechanisms:
  1. **`tea.Cmd` that reads one item then re-issues itself** — the command reads the next match from
     a channel and returns a `matchMsg`; its handler returns the same read-command again, draining the
     stream one message per loop tick. Clean, ordered, idiomatic.
  2. **`p.Send(msg)` from the goroutine** — capture the `*tea.Program` and push messages directly.
     Simpler for high-volume bursts but ordering vs other commands is not guaranteed.
**When to use:** Use the re-issuing-read-command pattern as the default; it preserves ordering and
backpressure. Reserve `p.Send` for fire-and-forget progress.
**Trade-offs:** NEVER block `Update()` and NEVER spawn raw goroutines that mutate model state — only
the event loop touches the model. Carry a cancellation `context.Context` so a new search cancels the
prior `rg` process (kill the subprocess on `searchSupersededMsg`).

**Example:**
```go
// service layer (no tea import): returns a channel of parsed events
func Stream(ctx context.Context, q Query) (<-chan Event, error) { /* exec rg --json */ }

// tui layer: drain one event per command tick
func readNext(ch <-chan search.Event) tea.Cmd {
    return func() tea.Msg {
        ev, ok := <-ch
        if !ok { return searchDoneMsg{} }
        return searchEventMsg{ev}
    }
}
// in Update: case searchEventMsg: m.results.Add(msg.ev); return m, readNext(m.ch)
```

### Pattern 3: Theme Struct → Styles Factory (semantic indirection)

**What:** A `Theme` holds semantic color roles (not widget styles): `Background`, `Foreground`,
`Primary`, `Secondary`, `Accent`, `Error`, `Warning`, `Success`, `Match`, `Selection`,
`DiffAdd`, `DiffDel`, etc. A `Styles` struct holds every concrete `lipgloss.Style` and is BUILT from
a `Theme` by a `Styles(theme) Styles` factory. Switching theme = rebuild `Styles` and re-distribute
to every component. (This is precisely Crush's `quickStyle`/`DefaultStyles` semantic-role mapping.)
**When to use:** Always, when runtime theme switching is required. Components reference `styles.X`,
never raw colors, so one rebuild restyles the whole UI.
**Trade-offs:** One extra indirection layer; pays for itself immediately given Miami-1984 + custom
themes. Invalidate any cached renderers (e.g., a Chroma/Glamour formatter cache) on theme change,
exactly as Crush invalidates its markdown renderer cache.

**Example:**
```go
type Theme struct { Name string; Background, Foreground, Primary, Match, Selection lipgloss.Color /*...*/ }
type Styles struct { ResultMatch, ResultSelected, PreviewBorder, DialogFrame lipgloss.Style /*...*/ }
func New(t Theme) Styles {
    return Styles{
        ResultMatch:    lipgloss.NewStyle().Foreground(t.Match).Bold(true),
        ResultSelected: lipgloss.NewStyle().Background(t.Selection).Foreground(t.Foreground),
        // ...
    }
}
// on themeChangedMsg: m.styles = theme.New(newTheme); m = m.propagateStyles()
```

### Pattern 4: Undo as an Inverse-Edit Journal

**What:** A replace batch produces a journal entry: per file, the byte range(s) replaced and the
**original** text. Undo = re-apply the inverse. Keep the last N batches (spec requires at least the
last batch). Persist the journal alongside workspace state so undo survives within a session at minimum.
**When to use:** Mandatory here — multi-file replace is destructive and the spec demands safe undo.
**Trade-offs:** Simplest robust form stores full original content of touched files (cheap, bulletproof)
rather than minimal diffs; recommend full-original-snapshot per file for v1 (correctness over space).

### Pattern 5: Focus State Machine + Sub-Focus

**What:** Root holds a `focus` enum (`SearchBar | Results | Preview`). `Tab`/`Shift+Tab` and mouse
clicks change it; only the focused pane receives key input (and renders a focused border). Panes with
internal fields (search bar's 3 inputs) manage their own sub-focus when they hold focus. Dialogs sit
above focus entirely — when a dialog is active it owns all input.
**When to use:** Any multi-pane app. Drives both routing and visual affordance (border color = theme accent).

## Data Flow

### Request Flow (a search)

```
User types query + presses Enter in Search Bar
    ↓ (searchbar emits runSearchMsg{query, includes, excludes})
Root Update: cancel prior ctx, build rg args, start search.Stream(ctx, q)
    ↓ returns (chan Event); Root stores chan, issues readNext(chan)
rg subprocess → stdout (--json NDJSON) → service parses → chan Event
    ↓ readNext drains one event/tick → searchEventMsg → Results.Add(...)
Results List re-renders incrementally (streaming, never blocks)
    ↓ user selects a result → resultSelectedMsg{file, line}
Preview Pane loads file via loadFileCmd → Chroma highlight → viewport
```

### Replace Flow (destructive, gated)

```
User triggers replace → replace.Diff(query, replacement, scope) [service]
    ↓ diffReadyMsg → Dialog stack pushes ConfirmDialog (renders diff)
User confirms → replace.Apply(batch) writes files + appends undo journal
    ↓ replaceDoneMsg → re-run search to refresh results
User presses undo → replace.Undo(lastBatch) restores originals
```

### State Management

```
Active Workspace (in root model)
    ↓ any change (folder add/remove, glob edit, theme switch, query)
markDirty() → debounced autosaveCmd (e.g. 1–2s after last change)
    ↓ workspace.Save(name, state) → JSON in $XDG_CONFIG/tui-search/workspaces/
On launch: config.Load → workspace.LoadActive → seed root model
```

### Key Data Flows

1. **Streaming search:** subprocess → channel → one-event-per-command-tick → incremental list growth.
2. **Theme cascade:** `themeChangedMsg` → rebuild `Styles` → propagate to every child → cache invalidation.
3. **Debounced autosave:** mutations set a dirty flag; a timer `tea.Cmd` persists workspace state.
4. **Dialog round-trip:** root pushes dialog → dialog returns an `Action`/result msg → root acts → pops.

## Scaling Considerations

Note: "scale" here = codebase size searched and result volume, not concurrent users (single-user tool).

| Scale | Architecture Adjustments |
|-------|--------------------------|
| Small repo (<10k matches) | Naive: append every `matchMsg` to a `bubbles/list`. Fine. |
| Large repo (10k–100k matches) | Cap/virtualize: stop rendering past a threshold, show "N+ matches"; debounce list re-renders; keep results in a slice and let viewport window it. Custom list delegate beats stock list at this size. |
| Huge / pathological | Hard cap result count, rely on `rg` cancellation on new search, lazy-load file preview only on selection (never preload all). |

### Scaling Priorities

1. **First bottleneck — re-rendering the list on every match.** Fix: batch incoming matches (coalesce
   N events per frame) and/or window the visible range; don't re-layout the whole list per event.
2. **Second bottleneck — Chroma highlighting large files in preview.** Fix: highlight only the visible
   viewport region (or a window around the match), do it in a `tea.Cmd`, cache per-file results.

## Anti-Patterns

### Anti-Pattern 1: Spawning goroutines that mutate the model

**What people do:** Start a goroutine in `Update` that writes to model fields as `rg` output arrives.
**Why it's wrong:** Bubble Tea's model is owned by the single event loop; concurrent mutation races and
corrupts state. Charm explicitly warns against goroutines for this.
**Do this instead:** All I/O goes through `tea.Cmd`; deliver results as messages handled in `Update`.

### Anti-Pattern 2: Blocking work inside Update or View

**What people do:** Run `rg`, read files, or highlight synchronously in `Update`/`View`.
**Why it's wrong:** The UI processes messages only as fast as `Update`/`View` return; any blocking call
freezes input and rendering.
**Do this instead:** Offload to commands; show a spinner/progress message meanwhile.

### Anti-Pattern 3: Hardcoded colors scattered across components

**What people do:** Sprinkle `lipgloss.Color("#ff00ff")` throughout each view.
**Why it's wrong:** Runtime theme switching becomes impossible without touching every file.
**Do this instead:** Components read from an injected `Styles` built from a `Theme`; switch = rebuild + re-inject.

### Anti-Pattern 4: Service packages importing Bubble Tea

**What people do:** Put `tea.Cmd` returns and message types inside `search`/`replace` packages.
**Why it's wrong:** Couples domain logic to the UI runtime; can't unit-test without a terminal.
**Do this instead:** Services expose plain functions/channels; the `tui` layer adapts them to commands/messages.

### Anti-Pattern 5: Destructive replace without snapshot

**What people do:** Apply replacements in place, compute undo lazily from a diff.
**Why it's wrong:** Edge cases (encoding, CRLF, partial writes) make reconstruction fragile; data loss risk.
**Do this instead:** Snapshot original file content into the undo journal before writing; undo = restore.

## Integration Points

### External Services

| Service | Integration Pattern | Notes |
|---------|---------------------|-------|
| ripgrep (`rg`) | `os/exec` with `--json --line-buffered`; stream stdout via `bufio.Scanner` | Discover on PATH at startup; fail gracefully with clear message if missing. `--json` emits NDJSON with begin/match/context/end/summary; submatches give precise start/end offsets for highlighting. Map include/exclude globs to `--glob`/`--iglob`; `.gitignore` honored natively. |
| Filesystem | Direct Go I/O in `replace`/`preview` services | Atomic writes (temp + rename) for replace; respect file mode/encoding. |
| Theme files (TOML/JSON) | Decode into `Theme` at runtime from config dir | Same decoder as embedded built-ins; validate required roles, fall back to default on error. |

### Internal Boundaries

| Boundary | Communication | Notes |
|----------|---------------|-------|
| tui ↔ search/replace/theme/workspace services | tui wraps service calls in `tea.Cmd`; services return data/channels | Strict: services never import tea/lipgloss. |
| Root ↔ child panes | Typed messages + delegated `Update`/`View`; `Styles` + size injected down | Root is the only router; children don't reach across to siblings. |
| Root ↔ dialog stack | Push model / receive result `Action` msg / pop | Active dialog has input priority over all panes. |

## Suggested Build Order (dependency-driven)

The ordering below maximizes early end-to-end feedback and respects hard dependencies. Each step yields
a runnable app.

1. **Config + skeleton root model + layout** — XDG paths, `rg` discovery, a 3-pane shell with focus
   switching and window resize. *Foundation for everything; everything is injected through the root.*
2. **Theme layer (`Theme` → `Styles` factory) + Miami-1984 built-in** — wire `Styles` injection before
   panes accumulate hardcoded colors. *Cheap now, expensive to retrofit (Anti-Pattern 3).*
3. **Search service (`rg --json` streaming) + Search Bar + Results List** — the core value path. Prove
   the streaming command pattern end-to-end. *Depends on 1; defines the message vocabulary.*
4. **Preview Pane (viewport + Chroma highlight)** — load + highlight the selected result. *Depends on 3
   (selection) and 2 (styles).*
5. **Workspace persistence + autosave + named workspaces** — folders, globs, active theme, query history.
   *Depends on 1–3 existing as the state to persist.*
6. **Replace: diff → confirm dialog → apply + undo journal** — the destructive, safety-gated flow. *Last
   because it depends on search (scope), preview/diff rendering, and the dialog stack. Highest risk —
   flag for deeper phase research.*
7. **Inline editing in preview + custom theme file loading + mouse polish** — enhancements layered on a
   working core.

**Research flags:** Step 6 (atomic multi-file apply + robust undo across encodings/CRLF) and Step 3's
streaming/cancellation/coalescing under high match volume warrant phase-level deep research.

## Sources

- charmbracelet/crush — TUI architecture & appModel (root router, focus, dialog stack): https://deepwiki.com/charmbracelet/crush/5.1-tui-architecture-and-appmodel — HIGH
- charmbracelet/crush — Styling system (Theme→Styles semantic roles, cache invalidation): https://deepwiki.com/charmbracelet/crush/5.8-styling-system — HIGH
- Charm — Commands in Bubble Tea (Cmd = func() tea.Msg, async I/O): https://charm.land/blog/commands-in-bubbletea/ — HIGH
- leg100 — Tips for building Bubble Tea programs (tree-of-models, streaming, no goroutines): https://leg100.github.io/en/posts/building-bubbletea-programs/ — HIGH
- charmbracelet/bubbletea (framework, message loop, p.Send): https://github.com/charmbracelet/bubbletea — HIGH
- charmbracelet/lipgloss v2 (LightDark, BackgroundColorMsg, runtime color): https://github.com/charmbracelet/lipgloss — HIGH
- BurntSushi/ripgrep — `--json` output format (begin/match/context/end/summary, submatch offsets): https://github.com/BurntSushi/ripgrep/discussions/2814 and https://docs.rs/grep-printer — HIGH
- packagemain.tech — Developing a terminal UI in Go with Bubble Tea (composition basics): https://packagemain.tech/p/terminal-ui-bubble-tea — MEDIUM
- Building a Terminal IRC Client with Bubble Tea (focus toggling across panes): https://sngeth.com/go/terminal/ui/bubble-tea/2025/08/17/building-terminal-ui-with-bubble-tea/ — MEDIUM

---
*Architecture research for: Go + Bubble Tea multi-pane TUI search/replace tool*
*Researched: 2026-06-19*
