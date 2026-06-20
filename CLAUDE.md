<!-- GSD:project-start source:PROJECT.md -->
## Project

**tui-search**

A terminal UI (TUI) file and code text-search utility modeled on VS Code's search panel. Users add one or more folders to a workspace, search text/code across them with space-delimited include/exclude glob filters, and run find & replace within a single file or across many files with a safe preview/confirm/undo flow. It features a syntax-highlighted preview pane with inline editing, a Miami-1984 (synthwave/outrun) default color theme with switchable built-in and custom themes, and workspaces that save automatically. Built for developers who live in the terminal and want fast, scriptable, VS Code-style search without leaving it.

**Core Value:** Fast, accurate text/code search across multiple folders with safe multi-file find & replace — entirely in the terminal.

### Constraints

- **Tech stack:** Go + Bubble Tea / Lip Gloss / Bubbles / Glamour / Chroma (charm.land ecosystem) — user's chosen stack.
- **Dependency:** Requires `ripgrep` installed and on PATH — accepted tradeoff for speed and correctness.
- **Platform:** Terminal-based; target Linux/macOS first. Mouse support depends on terminal capabilities.
- **Safety:** Multi-file replace must never destroy data silently — preview, confirm, and undo are mandatory, not optional.
- **Performance:** Search results must stream/feel instant on large codebases (leverage ripgrep streaming).
<!-- GSD:project-end -->

<!-- GSD:stack-start source:research/STACK.md -->
## Technology Stack

## TL;DR Decisions
- **Build on Bubble Tea v2** (`charm.land/bubbletea/v2` v2.0.7) + Lip Gloss v2 + Bubbles v2 + Glamour v2. v2 is stable (GA Feb 2026, patched through June 2026), the ecosystem has fully moved, and it is the only version that gets new fixes. Do NOT start a greenfield project on v1.
- **Use the `charm.land/*` vanity import paths** for v2, not `github.com/charmbracelet/*`. (Glamour is a partial exception — see notes.)
- **Search = shell out to `rg --json`** and parse JSON Lines. Do not use a Go regex/walk engine; ripgrep is the entire reason this tool is fast and gitignore-correct.
- **Glob include/exclude = pass straight to ripgrep** via `-g`/`--glob` and `--iglob`. Do NOT implement glob matching in Go. Optionally use `bmatcuk/doublestar/v4` only for client-side validation/preview, not matching.
- **Diff = `aymanbagabas/go-udiff`** (maintained, zero-dep, exported gopls diff algorithm). Render the diff yourself with Lip Gloss.
- **Undo = your own backup-snapshot strategy**, not a library. Snapshot original file bytes before a replace batch; restore on undo. Use `google/renameio/v2` for atomic writes.
- **Config/themes = `pelletier/go-toml/v2`** for TOML + stdlib `encoding/json` for JSON. Resolve config dir with `adrg/xdg`.
- **Inline editing = Bubbles v2 `textarea`** component.
## Recommended Stack
### Core Technologies
| Technology | Version | Purpose | Why Recommended |
|------------|---------|---------|-----------------|
| Go | 1.24+ (1.22 works) | Language/toolchain | charm.land v2 modules target modern Go; single static binary distribution. (Local env is 1.22.2 — bump go.mod to 1.24 if available, but 1.22 satisfies v2 minimums.) |
| Bubble Tea | `charm.land/bubbletea/v2` v2.0.7 | TUI runtime (Model-View-Update event loop, input, mouse) | Dominant Go TUI framework (40k+ stars, 18k+ apps). v2 GA Feb 2026; "Cursed Renderer" is orders-of-magnitude faster than v1, adds synchronized output (flicker-free), richer keyboard input, native mouse. Battle-tested in Charm's Crush before release. |
| Lip Gloss | `charm.land/lipgloss/v2` v2.0.0 (GA Jun 2026) | Styling, color, layout (borders, panes, joins) | The styling primitive the rest of the ecosystem expects. v2 adds a canvas/compositor for absolute-positioned layouts — useful for the multi-pane (results + preview) layout. Required by Bubbles v2 / Glamour v2. |
| Bubbles | `charm.land/bubbles/v2` v2.1.0 | Prebuilt components: `textinput`, `viewport`, `list`, `textarea`, `key`, `help`, `spinner` | Saves you from rebuilding the search box, results list, scrollable preview, and inline editor. v2.1.0 adds dynamic textarea height. textarea = inline editing; viewport = preview scroll; list = results; textinput = query + include/exclude fields. |
| Glamour | `charm.land/glamour/v2` (v2.0.0, GA ~mid-2026) | Markdown rendering in preview pane | Renders `.md` files attractively in the preview pane with themeable styles. Internally uses Chroma v2 for fenced code blocks, so it composes with your syntax-highlighting choice. |
| Chroma | `github.com/alecthomas/chroma/v2` (latest v2) | Syntax highlighting of code in the preview pane | De-facto pure-Go syntax highlighter (Pygments-derived lexers/styles). Use the ANSI/terminal formatter to colorize non-markdown source files in the preview. Glamour already depends on it, so no new transitive cost. |
| ripgrep (`rg`) | external binary, runtime dependency | Search engine (regex, glob include/exclude, .gitignore) | Project's deliberate core dependency. Use `rg --json` — the same machine-readable JSON Lines format VS Code consumes. Nothing in Go matches its speed/correctness. |
### Supporting Libraries
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| `pelletier/go-toml/v2` | v2.x (latest) | TOML encode/decode for workspaces + theme files | Default for all TOML I/O. 2–5x faster than BurntSushi; actively maintained; `encoding/json`-like API; strict mode catches typos in user theme files. |
| `encoding/json` | stdlib | JSON theme/workspace files | Spec requires both TOML and JSON theme files. JSON needs no dependency; use stdlib directly. |
| `adrg/xdg` | v0.5.x (latest) | Resolve global config dir cross-platform | XDG-correct config/data paths on Linux/macOS, Known Folders on Windows. More spec-correct than `os.UserConfigDir` (handles non-absolute env vars per XDG). Workspaces + themes live under `xdg.ConfigHome/tui-search/`. |
| `aymanbagabas/go-udiff` | v0.2.x (latest) | Compute edits + unified diff for replace preview | Maintained, zero-dependency port of gopls' internal Myers diff with exported symbols. Gives you both structured edits (for an inline side-by-side render) and unified-diff text. |
| `google/renameio/v2` | v2.x | Atomic file writes for replace + undo | Write-temp-then-rename so a crash mid-replace never leaves a half-written/0-byte file. Critical for the "never destroy data silently" constraint. Note: no-op/unsupported on Windows (acceptable — Linux/macOS first). |
| `lrstanley/bubblezone/v2` | v2.x | Mouse-click hit-testing of UI zones | Use ONLY if Bubble Tea v2 / Lip Gloss v2 native mouse handling proves insufficient for click-to-focus on specific results. Maps click coords to component zones. Caveat: may conflict with the Lip Gloss v2 canvas/compositor — prototype before committing. |
| `bmatcuk/doublestar/v4` | v4.x | Optional client-side glob validation/preview | Only if you want to validate/preview include/exclude patterns before handing them to ripgrep. NOT for actual matching — ripgrep does that. Often omittable. |
### Development Tools
| Tool | Purpose | Notes |
|------|---------|-------|
| `golangci-lint` | Linting | Standard for charm projects; the bubbletea-app-template ships a config. |
| GoReleaser | Cross-platform binary builds/releases | Single-binary distribution per project constraint; template includes a config. |
| `charmbracelet/bubbletea-app-template` | Project scaffold | Starting structure with Bubble Tea + Bubbles + Lip Gloss + CI/GoReleaser/lint wired up. Verify it tracks v2 before copying. |
| `charmbracelet/vhs` | Record terminal demos/GIFs for docs | Optional; nice for README of a TUI tool. |
## Installation
# Core charm.land v2 stack (vanity paths)
# Syntax highlighting
# Supporting libraries
# Optional (only if needed — see notes)
# External runtime dependency (NOT go-installable) — must be on PATH:
#   ripgrep (rg)
## Key Implementation Notes
### Invoking and streaming ripgrep (`rg --json`)
- Run `rg --json <pattern> <globs> <paths>` via `os/exec.CommandContext` (use a context so the search can be cancelled when the query changes — debounce keystrokes).
- Read `cmd.StdoutPipe()` with a `bufio.Scanner` (raise the buffer; long lines exist) and decode each line as one JSON object. Five message types: `begin`, `match`, `context`, `end`, `summary`.
- Each `match` carries `path`, `lines.text` (or `lines.bytes` for non-UTF8), `line_number`, and `submatches` (byte offsets) — use offsets to highlight the hit, not naive string search.
- Stream results into the Bubble Tea model via a `tea.Cmd` that emits messages as lines arrive (use a channel + `tea.Cmd` loop) so the list fills incrementally — this is what makes it "feel instant."
- Pass include globs as repeated `-g 'pattern'` and excludes as `-g '!pattern'` (VS Code maps exclude to negated globs). ripgrep honors `.gitignore` by default; expose a flag to disable.
### Find & replace (preview + confirm + undo)
- Get matches via `rg --json`. For preview, compute the replacement per file in memory, run `go-udiff` against original vs. modified content, and render the unified/edit output with Lip Gloss colors (green add / red remove).
- On confirm: for each file, write via `renameio/v2` (atomic). Before writing, snapshot original bytes (your own undo store — a slice/map of `path -> original bytes`, or temp backup files in the config dir keyed by batch ID).
- Undo = restore snapshots for the last batch via the same atomic write path. No library does this for you; it's app logic. Keep one batch of undo per spec ("undo of the last replace batch").
### Config dir & persistence
- `cfgDir, _ := xdg.ConfigFile("tui-search/")` (or `xdg.ConfigHome`) → store `workspaces/*.toml`, `themes/*.toml|*.json`, and a top-level `config.toml`.
- Workspace auto-save: marshal workspace struct with `go-toml/v2` on relevant state changes (debounced), atomic-write with `renameio/v2`.
- Theme loader: detect extension; `.toml` → go-toml/v2, `.json` → encoding/json. Use strict decoding so malformed user themes report clear errors instead of silently zeroing fields.
### Import path nuance (verify at scaffold time)
- v2 modules publish under the `charm.land/<lib>/v2` vanity path; this is what Charm documents for v2. The underlying repo remains `github.com/charmbracelet/<lib>`. Match whatever the chosen versions' `go.mod` declares — if `go get charm.land/...` resolves cleanly, prefer it. Glamour's v2 has at times been published as `github.com/charmbracelet/glamour/v2`; pin whichever path `go get` resolves and keep all four charm libs on the same v2 generation.
## Alternatives Considered
| Recommended | Alternative | When to Use Alternative |
|-------------|-------------|-------------------------|
| Bubble Tea v2 | Bubble Tea v1 (`github.com/charmbracelet/bubbletea`) | Only if maintaining an existing v1 codebase. Never for greenfield — v1 is now the legacy branch. |
| `rg --json` shell-out | Go-native search (`go-enry`, manual `filepath.WalkDir` + regexp) | Only if you must drop the ripgrep runtime dependency. You lose speed, gitignore handling, and glob parity — contradicts the project's core value. Not recommended. |
| `aymanbagabas/go-udiff` | `hexops/gotextdiff` | Functionally similar (both export gopls' diff). gotextdiff is widely used but less actively maintained; go-udiff is the fresher fork. Either works; prefer go-udiff. |
| `aymanbagabas/go-udiff` | `sergi/go-diff` | Use go-diff only for char-level diff-match-patch visualizations; it does NOT produce unified diffs, so it's wrong for line-oriented replace preview. |
| `pelletier/go-toml/v2` | `BurntSushi/toml` | Only if a transitive dep forces it. BurntSushi is effectively unmaintained and slower; not recommended for new code. |
| `adrg/xdg` | stdlib `os.UserConfigDir` | Acceptable if you want zero deps and only Linux/macOS. adrg/xdg is more spec-correct and cross-platform; small dependency, worth it. |
| Bubbles `textarea` | `gdamore/tcell` + custom editor, or embedding a real editor | Only if you need full editor features (LSP, syntax-aware editing). Out of scope per PROJECT.md — `textarea` is the right fit for lightweight inline edits. |
| Lip Gloss native mouse / `bubblezone` | Hand-rolled coordinate math | Don't hand-roll; use native v2 mouse first, bubblezone as fallback. |
## What NOT to Use
| Avoid | Why | Use Instead |
|-------|-----|-------------|
| Bubble Tea/Lip Gloss/Bubbles **v1** | Legacy generation; no new features/perf; mixing v1+v2 in one binary causes type incompatibilities (`tea.Model`, `lipgloss.Style` differ across majors) | The matched v2 set (bubbletea v2.0.7 / lipgloss v2.0.0 / bubbles v2.1.0) |
| **Mixing v1 and v2** charm libs | Bubbles v2 requires Bubble Tea v2 + Lip Gloss v2; cross-major mixing won't compile/behave | Upgrade all charm libs to v2 together |
| `sergi/go-diff` for replace preview | No unified-diff output; it's char-level diff-match-patch, wrong granularity for file replace review | `aymanbagabas/go-udiff` |
| `BurntSushi/toml` | Unmaintained, ~2–5x slower marshal/unmarshal | `pelletier/go-toml/v2` |
| `hexops/gotextdiff` (default) | Maintenance has stalled | `aymanbagabas/go-udiff` (active fork of same code) |
| In-Go glob matching engine for search filtering | Duplicates and diverges from ripgrep's glob semantics (gitignore-style negation, `**`, case rules); double-filtering causes confusing result mismatches | Pass globs to `rg` via `-g`/`--iglob`; let ripgrep be the single source of truth |
| `ioutil.WriteFile` / direct overwrite for replace | A crash mid-write corrupts or zeroes user files — violates "never destroy data silently" | `google/renameio/v2` atomic write + pre-write snapshot |
| Parsing `rg` plain/colored text output | Brittle; breaks on filenames with colons, binary data, multiline | `rg --json` JSON Lines |
| Hardcoding `~/.config` paths | Breaks `XDG_CONFIG_HOME` overrides and macOS/Windows conventions | `adrg/xdg` |
## Stack Patterns by Variant
- `google/renameio/v2` is a no-op there — provide a fallback atomic-ish write (temp file + `os.Rename` with retry; Windows rename-over-existing has caveats) guarded by build tags.
- Confirm `rg.exe` discovery on PATH; ripgrep ships Windows binaries.
- adrg/xdg already handles Windows Known Folders.
- Add `lrstanley/bubblezone/v2`, but prototype against your Lip Gloss v2 layout first (canvas/compositor conflict caveat). If you use the Lip Gloss v2 canvas, prefer native mouse coordinate mapping.
- Drop `adrg/xdg` → `os.UserConfigDir`; drop `doublestar` entirely; keep go-udiff, renameio, go-toml — those carry real safety/correctness value.
## Version Compatibility
| Package A | Compatible With | Notes |
|-----------|-----------------|-------|
| `bubbletea/v2` v2.0.7 | `lipgloss/v2` v2.0.0, `bubbles/v2` v2.1.0 | Keep all charm libs on the same v2 generation; Bubbles v2 hard-requires Bubble Tea v2 + Lip Gloss v2. |
| `glamour/v2` | `lipgloss/v2`, `chroma/v2` | Glamour v2 depends on Lip Gloss v2 and Chroma v2 internally; align majors. |
| `bubblezone/v2` | `bubbletea/v2`, `lipgloss/v2` | Works with v2 but may conflict with Lip Gloss v2 canvas/compositor — verify before relying on it. |
| `renameio/v2` | Linux/macOS (POSIX) | Unsupported on Windows by design; needs temp file on same filesystem/mount as target. |
| ripgrep | any recent `rg` (13+) | `--json` and glob flags are stable across modern versions. |
## Sources
- pkg.go.dev `charm.land/bubbletea/v2` (versions) — v2.0.0 GA 2026-02-24, latest v2.0.7 2026-06-01 — HIGH
- GitHub charmbracelet/bubbletea releases + UPGRADE_GUIDE_V2 — v2 GA, vanity path migration, View() struct API — HIGH
- GitHub charmbracelet/bubbles releases — v2.1.0, textarea/viewport/list/textinput present — HIGH
- GitHub charmbracelet/lipgloss release v2.0.0 (Jun 2026) + Discussion #506 — canvas/compositor — HIGH
- GitHub charmbracelet/glamour go.mod + UPGRADE_GUIDE_V2 — depends on lipgloss/v2 + chroma/v2 — HIGH
- GitHub alecthomas/chroma (v2) README + quick.Highlight — pure-Go highlighter, ANSI formatter — HIGH
- ripgrep man page + BurntSushi/ripgrep discussions — `--json` message types (begin/match/context/end/summary), VS Code uses it — HIGH
- pelletier/go-toml v2 README + benchmarks vs BurntSushi — 2–5x faster, BurntSushi unmaintained — MEDIUM/HIGH
- adrg/xdg README + XDG Base Directory spec — cross-platform config dir, vs os.UserConfigDir — HIGH
- aymanbagabas/go-udiff README + hexops/gotextdiff README — exported gopls Myers diff, unified format — MEDIUM
- google/renameio README — atomic write semantics, Windows unsupported — HIGH
- lrstanley/bubblezone README — v2 support + Lip Gloss v2 canvas caveat — MEDIUM
- bmatcuk/doublestar/v4 pkg.go.dev — `**` globbing, drop-in filepath.Glob — HIGH
<!-- GSD:stack-end -->

<!-- GSD:conventions-start source:CONVENTIONS.md -->
## Conventions

Conventions not yet established. Will populate as patterns emerge during development.
<!-- GSD:conventions-end -->

<!-- GSD:architecture-start source:ARCHITECTURE.md -->
## Architecture

Architecture not yet mapped. Follow existing patterns found in the codebase.
<!-- GSD:architecture-end -->

<!-- GSD:skills-start source:skills/ -->
## Project Skills

No project skills found. Add skills to any of: `.claude/skills/`, `.agents/skills/`, `.cursor/skills/`, `.github/skills/`, or `.codex/skills/` with a `SKILL.md` index file.
<!-- GSD:skills-end -->

<!-- GSD:workflow-start source:GSD defaults -->
## GSD Workflow Enforcement

Before using Edit, Write, or other file-changing tools, start work through a GSD command so planning artifacts and execution context stay in sync.

Use these entry points:
- `/gsd-quick` for small fixes, doc updates, and ad-hoc tasks
- `/gsd-debug` for investigation and bug fixing
- `/gsd-execute-phase` for planned phase work

Do not make direct repo edits outside a GSD workflow unless the user explicitly asks to bypass it.
<!-- GSD:workflow-end -->



<!-- GSD:profile-start -->
## Developer Profile

> Profile not yet configured. Run `/gsd-profile-user` to generate your developer profile.
> This section is managed by `generate-claude-profile` -- do not edit manually.
<!-- GSD:profile-end -->
