# Walking Skeleton — tui-search

**Phase:** 1
**Generated:** 2026-06-20

## Capability Proven End-to-End

A developer can launch `tui-search` and — after a friendly pre-TUI ripgrep check — see the full 3-pane shell (search bar + results in a 30% left column, preview on the 70% right, gradient help bar) rendered in the Miami-1984 theme, switch focus between panes with Tab/Shift+Tab (distinct themed border), and have the layout reflow on window resize. This thinnest slice exercises the entire stack: module scaffold → pre-TUI ripgrep gate → `tea.NewProgram` → Theme→Styles factory → focus FSM + window-size fan-out → Bubbles help bar.

> Note on the generic-template "DB read/write" item: there is no database in Phase 1. That stack item maps here to the **XDG config-path resolution seam** (`internal/config/paths.go` via `adrg/xdg`) — **path only this phase**; actual persistence (read/write) is Phase 4. This substitution is deliberate.

## Architectural Decisions

| Decision | Choice | Rationale |
|---|---|---|
| Language / toolchain | Go, `go 1.25` floor in go.mod (toolchain auto-download) | charm.land v2 modules declare a 1.25 floor; CLAUDE.md's "1.22 works" is stale (RESEARCH Pitfall 2). Single static binary distribution. |
| TUI runtime | Bubble Tea **v2** `charm.land/bubbletea/v2` v2.0.7 | v2 GA; v1 forbidden for greenfield. **v2 idiom is law:** `View() tea.View` (not string); alt-screen/mouse are `tea.View` struct FIELDS (`v.AltScreen`, `v.MouseMode`), NOT program options. |
| Styling | Lip Gloss **v2** `charm.land/lipgloss/v2` v2.0.4 | Borders, JoinHorizontal/JoinVertical composition, `Blend1D` gradient. Corrects CLAUDE.md's v2.0.0. |
| Components | Bubbles **v2** `charm.land/bubbles/v2` v2.1.0 | `help`, `textinput`, `viewport`, `key` — don't hand-roll input/scroll/help primitives. `help.View(keymap)` takes the KeyMap as an arg. |
| Theme architecture | `theme.Theme` (palette) → `theme.NewStyles(Theme)` factory; panes consume injected `Styles`, **never raw hex** | Single source of truth for color (THM-01 / SC-5). Wired BEFORE any pane so no pane hardcodes a color and needs a retrofit (locked roadmap decision). Default theme: **Miami-1984** (restrained pastel synthwave; lavender+cyan accents; one sunset gradient on the help bar only). |
| Focus model | Root `AppModel` owns a `Focus` enum FSM (searchbar→results→preview) + window dimensions; children own their own scroll/input | One `WindowSizeMsg` arrives at root; root computes the 30/70 split via a pure `computeLayout(w,h,leftPct)` and fans `SetWidth/SetHeight` to children (border thickness subtracted — Pitfall 5). Focus = **border color only** (D-08), no content dimming (D-09). |
| Composition primitive | `lipgloss.JoinHorizontal`/`JoinVertical` (NOT the canvas/compositor) | Simpler/battle-tested for a static 30/70 split; canvas deferred to later overlay phases (dialogs) and sidesteps the bubblezone-vs-canvas conflict. |
| Pre-TUI tooling gate | `preflight.EnsureRipgrep()` runs in `main()` BEFORE `tea.NewProgram` | D-11 — sudo/package-manager output must not be swallowed by the alt-screen. Plain stdin/stdout. Confirmed `[y/N]` install only; non-TTY/decline/failure exits non-zero; install strings are hardcoded constants (no user input interpolated). |
| Config path | `internal/config/paths.go` via `adrg/xdg` | XDG-correct config dir (`tui-search/`). **Path only in Phase 1**; persistence is Phase 4. |
| Directory layout | `internal/{preflight,theme,app,panes,config}` + root `main.go` | Per RESEARCH §Recommended Project Structure. Each package is a seam later phases extend. |
| Test harness | Go stdlib `testing` + `github.com/charmbracelet/x/exp/teatest/**v2**` | The non-`/v2` teatest imports v1 Bubble Tea and won't compile against `View() tea.View`. Use the `/v2` path. Test-first: Wave 0 RED stubs precede implementation. |

## Stack Touched in Phase 1

- [x] Project scaffold — `go.mod` (`go 1.25`, pinned v2 stack), build/vet/test runner, `.gitignore`, committed `go.sum` (Plan 01-01)
- [x] Routing — the TUI's "routes" are the focus FSM + the 3-pane layout; one real `tea.NewProgram` renders the shell (Plans 01-03)
- [x] "Database" → **XDG config-path resolution** seam via `adrg/xdg` (path only — read/write is Phase 4) (Plan 01-04)
- [x] UI — three styled pane shells + gradient help bar, all wired to the injected `theme.Styles`; Tab/Shift+Tab focus + resize reflow (Plan 01-03)
- [x] Deployment — documented local full-stack run command: `go run .` (after the ripgrep gate) renders the shell; full suite: `go test ./... && go vet ./... && go build ./...`

## Out of Scope (Deferred to Later Slices)

- Actual search / `rg --json` streaming (Phase 2) — panes are styled shells only this phase.
- Syntax-highlighted file preview / Glamour / Chroma (Phase 3).
- Config/workspace **persistence** read/write, TOML schema, autosave (Phase 4) — only the path seam exists now.
- Replace engine, diff preview, atomic writes, undo (Phase 5).
- Inline editing + mouse click-to-focus/scroll (Phase 6) — keyboard-only this phase; mouse mode is set as a View field but no mouse handling is wired.
- Runtime theme switching, additional built-in themes, custom theme files, named workspaces (Phase 7) — one default theme (Miami-1984) ships now.
- Silent/unattended ripgrep auto-install — explicitly rejected (D-14).

## Subsequent Slice Plan

Each later phase adds one vertical slice on top of this skeleton without altering its architectural decisions (v2 idiom, Theme→Styles factory, focus-FSM + window-size fan-out contract, pre-TUI gate, XDG seam):

- Phase 2: streaming `rg --json` search → virtualized grouped results with glob filters + option toggles + keyboard nav (fills the searchbar/results shells).
- Phase 3: syntax-highlighted, match-centered preview (fills the preview viewport shell).
- Phase 4: workspace persistence — TOML read/write at the XDG path, autosave, restore-on-launch.
- Phase 5: safe multi-file replace — diff preview, per-match toggle, confirm, atomic write, snapshot undo, TOCTOU guard.
- Phase 6: inline editing in the preview pane + mouse focus/scroll.
- Phase 7: runtime theme switching + extra/custom themes + named workspaces.
