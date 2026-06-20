# Project Research Summary

**Project:** tui-search
**Domain:** Go TUI — multi-pane terminal search/replace utility (VS Code-style, ripgrep-backed)
**Researched:** 2026-06-19
**Confidence:** HIGH

## Executive Summary

tui-search is a multi-pane terminal UI built on Go and the charm.land v2 ecosystem (Bubble Tea, Lip Gloss, Bubbles, Glamour, Chroma) that surfaces VS Code-style search-and-replace entirely in the terminal. The product's core value rests on two capabilities that must be rock-solid before anything else ships: (1) streaming ripgrep JSON output into an incrementally-updating results tree, and (2) a safe multi-file replace pipeline that previews diffs, confirms before writing, and provides batch undo via file snapshots. Everything else — inline editing, theming, named workspaces, mouse polish — layers on top of those two primitives. The reference architecture is charmbracelet/crush: a "smart root model, dumb components" tree-of-models with a hard boundary between the TUI layer (Bubble Tea) and pure-Go service packages (search, replace, theme, workspace).

The recommended approach is to build strict bottom-up: scaffold foundation (config, XDG paths, 3-pane shell, focus state machine) first, wire the theme/Styles factory before any component accumulates hardcoded colors, then prove the streaming search end-to-end, then add the preview pane, then persistence, and finally tackle the replace engine as a single indivisible phase (diff + atomic write + snapshot undo). Inline editing and custom theme files are post-validation enhancements. Bubble Tea v2 is mandatory for greenfield — v1 is the legacy branch, the mouse and key APIs changed incompatibly in v2, and mixing versions causes compile failures.

The central risk cluster is the replace engine. ripgrep does NOT write files (its `-r` flag rewrites stdout only), so the app owns atomic writes, encoding preservation, TOCTOU guards, and undo snapshot management entirely. Each of these has a failure mode that silently destroys user data. The research is explicit: treat replace + confirm + undo as one phase that cannot ship without all three complete, use `google/renameio/v2` for every file write, splice raw bytes rather than reconstructing from ripgrep's UTF-8 output, verify preview==apply equivalence before release, and add an mtime/hash guard between preview and apply. A secondary risk is performance: unbounded result buffering OOMs on broad queries, and Chroma highlighting large files inside `View()` freezes the event loop. Both require architectural decisions (virtualized list cap, viewport-only lazy highlighting in a `tea.Cmd`) that are expensive to retrofit.

## Key Findings

### Recommended Stack

The charm.land v2 ecosystem is the only viable choice for this greenfield project. All four core libraries (Bubble Tea v2.0.7, Lip Gloss v2.0.0, Bubbles v2.1.0, Glamour v2) reached GA in 2026, use the `charm.land/*` vanity import paths, and must be upgraded together — Bubbles v2 hard-requires Bubble Tea v2 and Lip Gloss v2. Mixing v1 and v2 charm libs will not compile. ripgrep is deliberately a runtime dependency (not reimplemented in Go); invoke it via `os/exec` with `--json` and stream NDJSON line-by-line via `bufio.Scanner`.

**Core technologies:**
- **Go 1.22+:** Language/toolchain — single static binary distribution; local env is 1.22.2, satisfies v2 minimums
- **Bubble Tea v2 (`charm.land/bubbletea/v2` v2.0.7):** TUI event loop — Cursed Renderer (flicker-free), richer mouse/keyboard APIs; v1 is legacy; never for greenfield
- **Lip Gloss v2 (`charm.land/lipgloss/v2` v2.0.0):** Styling and layout — canvas/compositor for multi-pane positioning; semantic `Theme -> Styles` factory pattern
- **Bubbles v2 (`charm.land/bubbles/v2` v2.1.0):** Prebuilt components — `textinput` (search bar), `viewport` (preview scroll), `list` (results), `textarea` (inline editor)
- **Chroma v2 (`github.com/alecthomas/chroma/v2`):** Syntax highlighting — pure-Go, ANSI formatter for preview pane; already a Glamour transitive dep
- **ripgrep (`rg`, external binary):** Search engine — regex, glob include/exclude, .gitignore; use `--json` streaming; never plain-text output parsing
- **`aymanbagabas/go-udiff`:** Diff computation — zero-dep port of gopls Myers diff; produces structured edits and unified-diff text for replace preview
- **`google/renameio/v2`:** Atomic file writes — write-temp-then-rename; mandatory for replace and undo; no-op on Windows (acceptable for Linux/macOS first target)
- **`pelletier/go-toml/v2`:** TOML for workspace and theme files — 2-5x faster than BurntSushi, actively maintained
- **`adrg/xdg`:** Config directory resolution — XDG-correct on Linux/macOS; handles non-standard `XDG_CONFIG_HOME`

### Expected Features

Research cross-referenced VS Code, grug-far.nvim, serpl, telescope.nvim, and repgrep to establish the complete feature landscape. The dependency graph is decisive: the rg JSON streaming spine is the prerequisite for everything; replace + undo is the safety-critical cluster that must ship as a unit; inline editing is the deepest leaf and ships after the read-only flow is proven.

**Must have (table stakes — v1 launch):**
- ripgrep JSON streaming + results grouped by file (collapsible tree) — spine; nothing works without it
- Regex toggle, smart-case/case toggle, whole-word toggle — the standard three-toggle bar users expect
- Space-delimited include/exclude glob fields (VS Code style) — the signature interaction
- .gitignore respect with override toggle — noise-free defaults
- Keyboard results navigation + match/file count summary
- Syntax-highlighted preview pane (Chroma) — context for every match
- Replace with live diff preview + per-match/per-file toggle + confirm + batch undo — ship as one unit
- Add/remove folders + auto-saved single workspace
- Miami-1984 default theme — ships at launch, not later
- Mouse: click-to-focus + scroll

**Should have (competitive differentiators — v1.x after validation):**
- Inline editing in preview pane — biggest single differentiator over telescope/serpl; build after preview is solid
- Preserve-case replace — fills the gap telescope.nvim explicitly cannot close
- Multiple named workspaces + switcher
- Search/query history recall
- Runtime theme switching + additional built-in themes

**Defer (v2+):**
- Custom theme files (TOML/JSON) — ship built-in themes first, open the format once stable
- ast-grep structural search backend — only if users demand syntax-aware replace
- Multiline/context-line UI controls

### Architecture Approach

Follow the charmbracelet/crush pattern: one root `AppModel` owns layout, window-size fan-out, global keymap, focus state machine, theme distribution, and dialog stack. Child panes are independent `tea.Model`s receiving delegated `Update`/`View` calls. A hard boundary separates `internal/tui/` (all Bubble Tea code) from pure-Go service packages (`internal/search/`, `internal/replace/`, `internal/theme/`, `internal/workspace/`, `internal/config/`). Services expose plain functions and channels; the TUI layer wraps them in `tea.Cmd`s. All cross-component messages are typed and centralized in `msgs.go`. Built-in themes ship via `//go:embed themes/` for single-binary distribution.

**Major components:**
1. **Root AppModel** — priority dispatcher: dialogs first, then global shortcuts, then focused pane; owns Styles injection and WindowSizeMsg fan-out
2. **Search Bar** — 3x `bubbles/textinput` (query, include globs, exclude globs) with sub-focus; emits `runSearchMsg`
3. **Results List** — `bubbles/list` with custom delegate (or custom viewport-backed list for performance); file-grouped collapsible match tree; driven by incremental `searchEventMsg` stream
4. **Preview Pane** — `bubbles/viewport` (read-only) + `bubbles/textarea` (edit mode) + Chroma highlighting; lazy/viewport-only highlighting in a `tea.Cmd`
5. **Dialog/Overlay Stack** — modal flows: replace diff/confirm, theme picker, workspace manager, help; top of stack captures all input
6. **search service** — builds `rg --json` args, execs subprocess, streams NDJSON; re-issuing-read-command pattern drains one event per loop tick
7. **replace service** — computes diffs (go-udiff), applies atomic writes (renameio), manages undo journal (original byte snapshots); strictly no tea import
8. **theme service** — `Theme` struct with semantic color roles; `Styles(theme) Styles` factory; invalidates Chroma/Glamour caches on switch
9. **workspace/config services** — XDG paths, debounced autosave, named workspace TOML files

### Critical Pitfalls

1. **Blocking the Bubble Tea event loop** — any synchronous rg exec, file read, Chroma highlight, or config write in `Update()` or `View()` freezes the entire UI. Mitigation: ALL I/O runs in `tea.Cmd`s; `Update()` and `View()` contain zero syscalls. The architectural spine; establish this discipline in Phase 1.

2. **Data loss in multi-file replace** — ripgrep does NOT write files (`-r` rewrites stdout only); in-place truncate-and-write corrupts on crash; reconstructing from ripgrep's UTF-8 `lines` mangles CRLF and non-UTF-8 encodings. Mitigation: splice raw bytes via absolute byte offsets, use `renameio/v2` for every write, snapshot original bytes before applying, add mtime/hash TOCTOU guard. Treat diff + atomic apply + undo as one indivisible deliverable.

3. **Wrong rg `--json` offsets** — submatch `start`/`end` are byte offsets into the `lines` field (not file-absolute); must add `absolute_offset` for file position; all offsets are bytes not runes; `bytes` (base64) variant must be handled alongside `text`. Mitigation: typed JSON structs for both variants, offset unit tests, preview==apply equivalence test.

4. **Bubble Tea v1/v2 API split** — mouse and key APIs changed incompatibly; most tutorials predate v2. Mitigation: pin v2 in go.mod on day 1, verify every copied example, centralize mouse/key handling in one module.

5. **Unbounded result buffering and eager Chroma in `View()`** — buffering all matches OOMs on broad queries; highlighting large files in `View()` freezes the loop. Mitigation: virtualized list with cap (10k matches + truncation banner), viewport-only lazy Chroma in a `tea.Cmd`, cache highlighted ranges per file.

## Implications for Roadmap

Based on research dependency chains and pitfall-to-phase mappings, seven phases are recommended. The architecture research's build order and the features dependency graph converge on the same sequencing.

### Phase 1: Foundation
**Rationale:** The root event loop discipline, XDG config paths, and the Theme -> Styles factory must exist before any pane accumulates hardcoded colors — retrofitting costs multiply with each new component. Bubble Tea v2 version selection and import path pinning are day-1 decisions.
**Delivers:** Runnable 3-pane shell with focus switching, window resize, ripgrep presence check with friendly error, Miami-1984 `Theme -> Styles` factory wired through all panes
**Addresses:** App skeleton, theme identity at launch, ripgrep discovery
**Avoids:** Bubble Tea v1/v2 API split (pin v2 now); hardcoded colors anti-pattern (wire Styles before panes exist); blocking event loop (establish tea.Cmd discipline from the start)

### Phase 2: Search Core
**Rationale:** The rg JSON streaming spine is the prerequisite for every downstream feature. Proving the streaming `tea.Cmd` pattern end-to-end defines the message vocabulary the rest of the app depends on.
**Delivers:** Functional search — query input + toggle bar (regex/case/word) + include/exclude glob fields, streaming rg `--json` results into a grouped collapsible tree, keyboard navigation, match/file counts, .gitignore toggle, virtualized list with match cap and truncation banner
**Addresses:** All P1 search features
**Avoids:** Blocking event loop in search; rg JSON schema mistakes and OOM; arg injection (use `[]string`, `--` separator); graceful ripgrep-missing handling
**Research flag:** Needs deeper research — rg `--json` offset arithmetic (byte vs rune, text vs bytes variants), streaming cancellation with context, coalescing under high match volume

### Phase 3: Preview Pane
**Rationale:** Depends on search (selection drives what to preview) and the Styles layer (syntax highlight colors must follow the active theme). Must be solid before inline editing is attempted.
**Delivers:** Syntax-highlighted file preview (Chroma, viewport-only, lazy in tea.Cmd) for the selected result; scroll; match highlight in context
**Addresses:** Syntax-highlighted preview (P1)
**Avoids:** Chroma in `View()` performance trap; match highlight color collision with syntax colors; Lip Gloss ANSI/width rendering issues (use `lipgloss.Width`, ansi-aware truncate)

### Phase 4: Workspace Persistence
**Rationale:** Depends on data structures from Phase 2 (search state, folders, globs) and Phase 1 (theme). Must be proven before replace introduces undo state — persistence bugs are simpler to isolate now.
**Delivers:** Add/remove folders, auto-saved single workspace (folders + globs + active theme + query history) via debounced atomic writes to XDG config dir, query history recall (ring buffer)
**Addresses:** Add/remove folders + auto-save + history (P1 features)
**Avoids:** Config corruption on auto-save (debounce + atomic write + schema validation); hardcoded `~/.config` paths

### Phase 5: Replace Engine
**Rationale:** The highest-risk phase. Must not start until search (Phase 2) and preview (Phase 3) are solid. Replace + diff preview + confirm + undo are one indivisible deliverable — shipping apply without undo violates the data-safety constraint.
**Delivers:** Replace field with live diff preview (go-udiff in confirm dialog), per-match/per-file toggle, confirm-before-apply, atomic multi-file write (renameio), batch undo via original-byte snapshots, TOCTOU mtime/hash guard, preview==apply equivalence verified
**Addresses:** All replace features (P1)
**Avoids:** Pitfalls 3, 4, 5, 6, 7 — ripgrep-doesnt-edit-files, partial write corruption, encoding/CRLF churn, TOCTOU data loss, incorrect undo. This phase is where the majority of data-loss risk lives.
**Research flag:** Needs deeper phase research — atomic multi-file batch semantics, byte-splice strategy, capture-group preview==apply equivalence across Rust regex vs Go RE2, TOCTOU guard design, undo snapshot storage (in-memory vs on-disk scope)

### Phase 6: Inline Editing + Mouse Polish
**Rationale:** Inline editing is the deepest leaf — depends on preview pane, replace service write-back, and undo for safety. Mouse polish is deferred until all panes are functional and the interaction surface is clear.
**Delivers:** Inline editing in preview pane (Bubbles `textarea` -> atomic write-back -> match cache invalidation), mouse click-to-focus + scroll, cross-terminal mouse verification
**Addresses:** Inline editing (P2 feature); mouse support polish (P1 baseline delivered in Phase 1/2)
**Avoids:** Inline edit then apply without re-sync (invalidate offsets on edit); mouse terminal quirks; text-selection tradeoff documented for users

### Phase 7: Theming Extensions + Named Workspaces
**Rationale:** Runtime theme switching and named workspaces build on the proven theme service (Phase 1) and persistence layer (Phase 4). Preserve-case replace layers onto the proven replace engine (Phase 5). These are enhancements once the core product is validated.
**Delivers:** Runtime theme switching, additional built-in themes, multiple named workspaces with switcher, preserve-case replace
**Addresses:** P2 features
**Avoids:** Theme contrast failures; match highlight illegibility; workspace switcher bugs on unproven persistence layer

### Phase Ordering Rationale

- **Foundation before everything:** The `Theme -> Styles` factory and tea.Cmd event loop discipline must exist before any pane accumulates hardcoded colors or blocking calls — both are exponentially more expensive to retrofit.
- **Search before preview:** Results list selection drives what the preview pane loads; the search message vocabulary is the shared internal API.
- **Persistence before replace:** Workspace state management is simpler to validate without an undo journal; establish persistence correctness before the replace engine adds its own state layer.
- **Replace as one indivisible unit:** Diff, atomic write, and snapshot undo share byte-offset data structures and safety invariants. An intermediate state where the app can write files but not undo is a data-loss window the product explicitly cannot have.
- **Inline editing last among core features:** It has the most dependencies (preview pane, replace write-back, offset invalidation) and the highest integration surface area. Validating read-only and replace flows first reduces integration risk.

### Research Flags

Phases needing deeper research during planning:
- **Phase 2 (Search Core):** rg `--json` NDJSON parsing with both `text`/`bytes` variants, byte-offset arithmetic, streaming cancellation, result coalescing under high match volume — well-documented but edge cases are numerous and failure modes (OOM, wrong replace targets) are severe
- **Phase 5 (Replace Engine):** Atomic multi-file batch semantics, byte-splice vs reconstruction strategy, capture-group preview==apply equivalence (Rust regex vs Go RE2 dialects), TOCTOU guard implementation, undo snapshot storage design — highest-risk phase in the project

Phases with standard patterns (skip research-phase):
- **Phase 1 (Foundation):** Bubble Tea v2 scaffold, Lip Gloss Styles factory, XDG config paths — well-documented with charmbracelet/crush as a public reference implementation
- **Phase 3 (Preview Pane):** Bubbles `viewport` + Chroma integration is a standard pattern; viewport-only lazy highlighting is a known best practice
- **Phase 4 (Workspace Persistence):** TOML/JSON encode-decode with go-toml/v2 and atomic writes via renameio is straightforward
- **Phase 7 (Theming + Named Workspaces):** Builds entirely on patterns proven in earlier phases

## Confidence Assessment

| Area | Confidence | Notes |
|------|------------|-------|
| Stack | HIGH | charm.land v2 versions verified against pkg.go.dev and official repos; ripgrep `--json` schema verified against grep-printer docs; all supporting libs verified against official READMEs and pkg.go.dev |
| Features | HIGH | VS Code, grug-far.nvim, serpl, telescope.nvim, and ripgrep all directly examined; competitor feature matrix cross-verified across multiple sources |
| Architecture | HIGH | charmbracelet/crush is a public production reference of comparable complexity; tree-of-models pattern documented by Charm and leg100; data flows verified against Bubble Tea event loop model |
| Pitfalls | HIGH | Bubble Tea concurrency model, ripgrep JSON schema edge cases, atomic-write patterns, and BT v2 breaking changes all verified against official docs/source; UX/theming items are MEDIUM |

**Overall confidence:** HIGH

### Gaps to Address

- **bubblezone/v2 + Lip Gloss v2 canvas conflict:** `lrstanley/bubblezone/v2` may conflict with the Lip Gloss v2 canvas/compositor. Prototype native v2 mouse coordinate handling first; only pull in bubblezone if native mouse proves insufficient. Validate during Phase 1 and Phase 6.
- **Glamour v2 import path ambiguity:** Glamour's v2 has at times been published under both `charm.land/glamour/v2` and `github.com/charmbracelet/glamour/v2`. Verify which path `go get` resolves cleanly at scaffold time and pin it consistently with the rest of the charm.land stack.
- **Capture-group preview==apply dialect:** ripgrep uses Rust's `regex` crate; Go uses RE2. They differ on lookahead, backreferences, and capture-group edge cases. The safest resolution (use ripgrep's own `replacement` field from `--json -r` output for both preview and apply) needs explicit validation in Phase 5 planning.
- **Undo persistence scope:** PROJECT.md specifies "undo of the last replace batch" without specifying whether undo survives a session restart. Clarify expected scope during Phase 5 planning. In-memory is simpler; on-disk is safer for long refactors.
- **Windows support boundary:** `renameio/v2` is a no-op on Windows. Linux/macOS is the primary target per PROJECT.md. If Windows is ever added, a build-tagged fallback atomic write path is required. Not a v1 concern, but flag the dependency now.

## Sources

### Primary (HIGH confidence)
- pkg.go.dev `charm.land/bubbletea/v2` — v2 GA dates, versions, vanity import paths
- GitHub charmbracelet/bubbletea UPGRADE_GUIDE_V2.md — breaking changes (mouse/key APIs, View struct, import path)
- GitHub charmbracelet/bubbles releases — v2.1.0, textarea/viewport/list/textinput components
- GitHub charmbracelet/lipgloss release v2.0.0 + Discussion #506 — canvas/compositor for layout
- GitHub charmbracelet/glamour go.mod + UPGRADE_GUIDE_V2 — lipgloss/v2 + chroma/v2 transitive deps
- docs.rs/grep-printer JSON — rg `--json` schema (begin/match/end/summary, absolute_offset, submatch offsets into lines, text vs bytes variants)
- BurntSushi/ripgrep discussion #2568 + FAQ — `-r` rewrites stdout only, never files
- github.com/google/renameio pkg docs — atomic write semantics, Windows unsupported
- deepwiki.com/charmbracelet/crush 5.1 + 5.8 — root model architecture, Styles/Theme semantic roles, dialog stack
- charm.land/blog/commands-in-bubbletea — tea.Cmd async I/O model
- leg100.github.io building bubbletea programs — tree-of-models, streaming, goroutine rules
- VS Code Search docs (code.visualstudio.com) — glob syntax, preserve case, history, replace behavior
- grug-far.nvim GitHub — diff preview, per-match exclude via line delete, undo behavior, history
- serpl (terminaltrove + lib.rs) — VS Code-like TUI, preserve case, AST mode, config files

### Secondary (MEDIUM confidence)
- pelletier/go-toml v2 README + benchmarks — 2-5x faster than BurntSushi; BurntSushi unmaintained
- aymanbagabas/go-udiff README — exported gopls Myers diff; vs hexops/gotextdiff
- lrstanley/bubblezone README — v2 support + Lip Gloss v2 canvas caveat
- go-gitea highlight.go — Chroma lexer detection caching best practice
- telescope.nvim + wishlist issue #18 — preserve-case limitation confirmed; quickfix workflow
- repgrep / rgtui — additional ripgrep-TUI feature baseline
- packagemain.tech + sngeth.com Bubble Tea tutorials — composition and focus toggling patterns
- UAX #11 + kitty CJK ambiguous-width issue — East Asian width terminal disagreement

---
*Research completed: 2026-06-19*
*Ready for roadmap: yes*
