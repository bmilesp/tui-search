# tui-search

## What This Is

A terminal UI (TUI) file and code text-search utility modeled on VS Code's search panel. Users add one or more folders to a workspace, search text/code across them with space-delimited include/exclude glob filters, and run find & replace within a single file or across many files with a safe preview/confirm/undo flow. It features a syntax-highlighted preview pane with inline editing, a Miami-1984 (synthwave/outrun) default color theme with switchable built-in and custom themes, and workspaces that save automatically. Built for developers who live in the terminal and want fast, scriptable, VS Code-style search without leaving it.

## Core Value

Fast, accurate text/code search across multiple folders with safe multi-file find & replace — entirely in the terminal.

## Requirements

### Validated

- [x] User can search text/code across all workspace folders — _Validated in Phase 2: search-core (Enter → streaming `rg --json` results, virtualized grouped-by-file, 2000-cap)_
- [x] User can filter results with space-delimited include globs and exclude globs (filenames and folder names), VS Code style — _Validated in Phase 2: search-core (include/exclude glob fields wired into `BuildArgs`)_
- [x] Search is powered by ripgrep (shell-out) for speed and native glob/.gitignore handling — _Validated in Phase 2: search-core (`internal/search` argv builder + NDJSON stream, injection-safe `[]string` argv)_
- [x] User can view a syntax-highlighted preview of files/matches — _Validated in Phase 3: preview-pane (PRV-01/PRV-02 — theme-derived Chroma highlight in a `tea.Cmd`, center-on-match with gutter, custom SGR match painter keeping token color under an accent block per D-03)_
- [x] User can add and remove folders to/from the active workspace — _Validated in Phase 4: workspace-persistence (WS-01/02/03 — folders-management modal with add-validation, dir tab-completion, missing-folder flags via flag-not-prune re-validation; literal path chars no longer shadowed by nav/remove bindings per code-review CR-01)_
- [x] Workspace state auto-saves (folders, include/exclude globs, active theme, last search & query history) — _Validated in Phase 4: workspace-persistence (PERS-01/02/03 — forward-compatible TOML at `workspaces/default.toml`, atomic save via renameio with strict load + non-clobbering `.bak` corrupt recovery, debounced + immediate save triggers with quit-flush, restore-on-launch seeding paths/query/globs/toggles before the TUI starts)_

### Active

- [ ] User can find & replace within a single file
- [ ] User can find & replace across multiple files
- [ ] Replace shows a diff preview, requires confirmation, and supports undo of the last replace batch
- [ ] User can inline-edit the focused file in the preview pane
- [ ] App ships with a Miami-1984 default theme and additional built-in switchable themes
- [ ] User can switch themes at runtime
- [ ] User can add custom themes via theme files (TOML/JSON) in the config directory
- [ ] User can create, name, and switch between multiple saved workspaces
- [ ] UI is driven by keyboard with mouse support (click to focus, scroll, context actions)

### Out of Scope

- Real-time collaborative editing — single-user terminal tool
- Full IDE features (LSP, debugging, refactoring) — this is search-first, not an editor
- Remote/SSH or cloud filesystem search — local filesystem only for v1
- Indexing/database-backed search — ripgrep is fast enough; no persistent index in v1
- Git operations beyond honoring .gitignore — not a git client

## Context

- **Ecosystem:** charm.land — Bubble Tea (TUI runtime), Lip Gloss (styling/layout), Bubbles (reusable components: textinput, viewport, list), Glamour (markdown rendering), Chroma (syntax highlighting). Language: Go.
- **Search backend:** ripgrep (`rg`) invoked as a subprocess. ripgrep provides regex, glob include/exclude, and .gitignore handling natively, which maps directly to the VS Code-style include/exclude UX.
- **Reference UX:** VS Code's Search panel — files-to-include / files-to-exclude fields are space-delimited globs; replace has per-result preview. This is the interaction users will expect.
- **Theme identity:** "Miami 1984" = synthwave / outrun / Miami Vice palette — hot pink, cyan, purple, sunset gradients on dark backgrounds.
- **Distribution:** single self-contained Go binary (ripgrep is the one external runtime dependency).

## Constraints

- **Tech stack:** Go + Bubble Tea / Lip Gloss / Bubbles / Glamour / Chroma (charm.land ecosystem) — user's chosen stack.
- **Dependency:** Requires `ripgrep` installed and on PATH — accepted tradeoff for speed and correctness.
- **Platform:** Terminal-based; target Linux/macOS first. Mouse support depends on terminal capabilities.
- **Safety:** Multi-file replace must never destroy data silently — preview, confirm, and undo are mandatory, not optional.
- **Performance:** Search results must stream/feel instant on large codebases (leverage ripgrep streaming).

## Key Decisions

| Decision | Rationale | Outcome |
|----------|-----------|---------|
| ripgrep (shell-out) for search | Fastest option; native glob + .gitignore + regex; battle-tested | — Pending |
| Go + Bubble Tea + Glamour stack | User chose charm.land; mature TUI ecosystem with Chroma for highlighting | — Pending |
| Find & replace = preview + confirm + undo | Data safety for destructive multi-file operations | — Pending |
| Keyboard + mouse interaction | Matches "right click to search" intent; Bubble Tea supports mouse events | — Pending |
| Multiple named workspaces in global config dir | Lets users switch between project contexts; auto-saved | — Pending |
| Preview pane with inline editing | More than a viewer — quick edits without leaving the tool | — Pending |
| Built-in themes + custom theme files (TOML/JSON) | Miami 1984 default plus extensibility without recompiling | — Pending |

## Evolution

This document evolves at phase transitions and milestone boundaries.

**After each phase transition** (via `/gsd-transition`):
1. Requirements invalidated? → Move to Out of Scope with reason
2. Requirements validated? → Move to Validated with phase reference
3. New requirements emerged? → Add to Active
4. Decisions to log? → Add to Key Decisions
5. "What This Is" still accurate? → Update if drifted

**After each milestone** (via `/gsd:complete-milestone`):
1. Full review of all sections
2. Core Value check — still the right priority?
3. Audit Out of Scope — reasons still valid?
4. Update Context with current state

---
*Last updated: 2026-06-24 after Phase 4 (workspace-persistence) completion*
