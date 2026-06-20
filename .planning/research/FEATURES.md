# Feature Research

**Domain:** Terminal (TUI) file/code text-search and multi-file find & replace utility, modeled on VS Code's Search panel
**Researched:** 2026-06-19
**Confidence:** HIGH (VS Code, ripgrep, grug-far.nvim, serpl, telescope.nvim all directly examined; behaviors cross-verified)

## Feature Landscape

### Table Stakes (Users Expect These)

These are the features that define "a search/replace tool." Missing any of these makes tui-search feel like a toy compared to VS Code, telescope, grug-far, or serpl. Users penalize their absence and give no credit for their presence.

| Feature | Why Expected | Complexity | Notes |
|---------|--------------|------------|-------|
| Plain text + regex search toggle | ripgrep treats pattern as regex by default; every reference tool offers a regex on/off toggle | LOW | Pass/strip `--fixed-strings`. Regex on = raw ripgrep regex (Rust regex engine). |
| Case-sensitivity toggle (+ smart-case default) | ripgrep `-i`/`-S`; VS Code "Aa" toggle. Smart-case is the sane default | LOW | Default smart-case (`-S`); explicit toggle for forced case-sensitive/insensitive. |
| Whole-word toggle | ripgrep `-w`; VS Code "ab\|" toggle. Standard third toggle in the trio | LOW | Maps to `--word-regexp`. |
| Files-to-include field (space-delimited globs) | This is THE VS Code interaction users expect; explicitly in PROJECT scope | MEDIUM | Split on spaces, prefix `**` like VS Code, emit one `-g <glob>` per token. |
| Files-to-exclude field (space-delimited globs) | Same; pairs with include. VS Code style | MEDIUM | Emit `-g !<glob>` per token. Folder names and filenames both supported. |
| Respect .gitignore (toggleable) | ripgrep default; users expect noise-free results, but also expect to override it | LOW | Default on. Toggle adds `--no-ignore`/`-uu` to search hidden/ignored. |
| Streaming / incremental results | ripgrep streams; on large repos results must feel instant (a hard constraint in PROJECT) | HIGH | Read rg `--json` stdout incrementally; render as matches arrive. Core perf path. |
| Match count + file count summary | "X results in Y files" — every tool shows this; signals query is working | LOW | Count from streamed JSON. |
| Results grouped by file (collapsible tree) | VS Code collapsible tree; telescope/serpl group by file. Primary navigation surface | MEDIUM | File header rows + match rows; expand/collapse per file. |
| Keyboard navigation of results | Core TUI expectation: next/prev match, next/prev file, jump | LOW | j/k + n/N + g/G style; arrow keys too. |
| Jump to match in preview / open | Enter on a result focuses that match in the preview pane | LOW | Depends on preview pane. |
| Syntax-highlighted preview of match context | VS Code, telescope, serpl all show highlighted context; Chroma provides this | MEDIUM | Chroma lexer by file extension; render context window around match. |
| Replace field with live diff preview | grug-far auto-diffs; VS Code previews inline; serpl previews. Non-negotiable per PROJECT safety rule | HIGH | Compute replacement, show before/after. Never apply without showing diff. |
| Confirm-before-apply for multi-file replace | PROJECT hard constraint: "must never destroy data silently" | MEDIUM | Explicit confirmation step before writing any file. |
| Replace all in batch | Apply confirmed replacements across all selected matches | MEDIUM | Write files; record batch for undo. |
| Undo last replace batch | PROJECT mandates undo. grug-far relies on buffer undo; we have no buffer, so we own this | HIGH | Snapshot changed files (or reverse-diff) before write; restore on undo. |
| Per-match / per-file toggle (exclude from replace) | grug-far "delete result line to exclude"; VS Code dismiss match/file. Users refuse all-or-nothing | MEDIUM | Checkbox/toggle on each match + each file group. |
| Add / remove folders in workspace | Multi-folder workspace is core to PROJECT; VS Code multi-root | LOW | List of root paths passed as rg search paths. |
| Auto-save workspace state | PROJECT requirement; VS Code restores search/history across restarts | MEDIUM | Persist folders, globs, theme, query history to config dir on change. |
| Search/query history | VS Code saves and restores find/replace history per workspace | LOW | Ring buffer per workspace; up/down to recall. |
| Mouse support (click focus, scroll) | PROJECT requirement; Bubble Tea supports mouse events | MEDIUM | Click to focus pane/result, wheel to scroll. Degrade gracefully if terminal lacks it. |

### Differentiators (Competitive Advantage)

These align with the Core Value ("safe multi-file find & replace entirely in the terminal") and the explicit identity choices in PROJECT. They are where tui-search wins against the field.

| Feature | Value Proposition | Complexity | Notes |
|---------|-------------------|------------|-------|
| Inline editing in the preview pane | More than a viewer — quick fixes without leaving the tool. telescope/serpl are read-only previews; grug-far edits a buffer not the file in-place | HIGH | A focused mini-editor (Bubbles textarea + viewport) writing back to the real file. Biggest single differentiator and biggest risk. |
| Miami-1984 synthwave default theme | Strong, memorable identity; nothing else in this space has a deliberate aesthetic | LOW | Lip Gloss palette: hot pink, cyan, purple, sunset gradients on dark. |
| Runtime theme switching | Change look without restart; few TUIs do this live | MEDIUM | Re-render with swapped Lip Gloss style set; Chroma style follows theme. |
| Custom themes via TOML/JSON files | Extensibility without recompiling; serpl allows config but not full theming | MEDIUM | Theme schema → Lip Gloss styles + Chroma style name. Validate on load. |
| Multiple named, switchable workspaces | Switch project contexts instantly; VS Code ties search to one window/folder set | MEDIUM | Named workspace files in global config dir; picker to switch. |
| Preserve-case replace | VS Code "AB" toggle; telescope+quickfix notably CANNOT do this (a known pain point). A real gap to fill | MEDIUM | Match capitalization style of each original (lower/UPPER/Title) when substituting. |
| Self-contained single Go binary | One download (plus ripgrep); no plugin host, no Neovim, no editor required | LOW | Distribution advantage over grug-far/telescope (need Neovim) and serpl/VS Code. |
| Unified search + replace + edit in one screen | grug-far is replace-focused; telescope is find-focused; VS Code needs the full editor. One cohesive TUI surface | HIGH | Layout/state-machine work; the product's reason to exist. |

### Anti-Features (Commonly Requested, Often Problematic)

Documented to prevent scope creep. Several are already in PROJECT "Out of Scope" and reinforced here with the alternative.

| Feature | Why Requested | Why Problematic | Alternative |
|---------|---------------|-----------------|-------------|
| Persistent search index / database | "Make it even faster" | ripgrep is already fast; an index adds staleness, invalidation, disk, and huge complexity. PROJECT explicitly excludes it | Lean on ripgrep streaming; optimize render path instead. |
| Full editor / LSP / refactoring | "Since I can edit, why not autocomplete/rename-symbol?" | Becomes a second VS Code; unbounded scope; dilutes search-first identity | Inline edit stays a quick-fix affordance; refer users to their editor for real work. |
| AST-grep / structural search (v1) | serpl and grug-far offer it; "syntax-aware accuracy" | Second engine, second mental model, second result shape, second set of bugs. Doubles the replace-safety surface | Ship ripgrep-only v1; consider ast-grep as a later pluggable backend if validated. |
| Remote / SSH / cloud filesystem search | "Search my server too" | Auth, latency, streaming-over-network, partial failure handling. PROJECT excludes it | Local filesystem only for v1; users can run it over SSH themselves. |
| Real-time collaborative editing | "Pair on a refactor" | Single-user terminal tool; CRDT/sync complexity is absurd here. PROJECT excludes it | Out of scope, permanently. |
| Auto-apply replace without confirmation | "Power users want speed" | Directly violates the data-safety constraint; one bad regex destroys a repo | Always preview + confirm. Offer a fast keybind to confirm, never to skip preview. |
| Search-as-you-type on every keystroke (unthrottled) | "Feels live like telescope" | Spawns rg per keystroke on huge repos → thrash, flicker, wasted CPU | Debounce input (~150-250ms) or require explicit Enter for the first search; live-refine after. |
| Git operations (stage, commit, blame) | "I'm already editing files" | Not a git client; PROJECT excludes beyond honoring .gitignore | Honor .gitignore only; leave git to git. |
| Unlimited result rendering | "Show me everything" | Rendering 100k matches blocks the UI | Cap rendered results with a "showing N of M" affordance; let globs narrow. |

## Feature Dependencies

```
ripgrep subprocess (--json streaming)
    └──enables──> Search results (grouped tree)
                      └──requires──> Search options (regex/case/word toggles)
                      └──requires──> Include/exclude glob fields
                      └──enables──> Results navigation (keyboard/mouse)
                                        └──enables──> Syntax-highlighted preview (Chroma)
                                                          └──enables──> Inline editing in preview
                                        └──enables──> Replace + diff preview
                                                          └──requires──> Per-match/per-file toggle
                                                          └──requires──> Confirm-before-apply
                                                                            └──requires──> Undo (file snapshots)
                      └──enhances──> Preserve-case replace

Workspace model (folders + globs + state)
    └──requires──> Auto-save persistence (config dir)
    └──enables──> Multiple named workspaces
    └──enables──> Search/query history

Theme engine (Lip Gloss + Chroma styles)
    └──enables──> Miami-1984 default theme
    └──enables──> Runtime theme switching
    └──enables──> Custom theme files (TOML/JSON)
    └──feeds──> Syntax-highlighted preview (Chroma style follows active theme)
```

### Dependency Notes

- **Search tree requires the rg JSON stream:** Everything downstream (navigation, preview, replace) hangs off a clean, incrementally-parsed result model. Build this spine first.
- **Inline editing requires the preview pane, which requires Chroma highlighting:** Editing is the deepest leaf — it should be the last thing built, after preview is solid.
- **Undo requires confirm-before-apply, which requires the diff/replace model:** Don't build "apply" until snapshot/undo exists; the safety chain must be complete before any file is written. Treat replace + confirm + undo as one indivisible phase.
- **Preserve-case replace enhances (does not gate) basic replace:** Ship literal replace first; layer preserve-case on top.
- **Persistence underpins workspaces and history:** A working config-dir read/write/serialize layer must exist before named workspaces or history are meaningful.
- **Theme engine feeds the preview:** Chroma style selection is part of the theme schema, so design the theme schema with both UI (Lip Gloss) and code highlighting (Chroma) in mind from the start.
- **Conflict — live search vs large repos:** Search-as-you-type conflicts with the instant-feel constraint on big codebases; debounce resolves it. Decide the input model early (it shapes the event loop).

## MVP Definition

### Launch With (v1)

The smallest thing that delivers Core Value: safe multi-file find & replace across folders in the terminal.

- [ ] ripgrep JSON streaming + grouped results tree — the spine; nothing works without it
- [ ] Search options: regex toggle, smart-case/case toggle, whole-word toggle — table stakes trio
- [ ] Space-delimited include + exclude glob fields (VS Code style) — the signature interaction
- [ ] Respect .gitignore (with override toggle) — noise-free results
- [ ] Keyboard results navigation + match/file counts — usable result surface
- [ ] Syntax-highlighted preview pane (Chroma) — context for every match
- [ ] Replace with live diff preview + per-match/per-file toggle + confirm + undo — the safety-critical core; ship as one unit
- [ ] Add/remove folders + single auto-saved workspace — multi-folder is core value
- [ ] Miami-1984 default theme — the identity ships at launch, not later
- [ ] Mouse support: click-to-focus + scroll — PROJECT requirement, basic level

### Add After Validation (v1.x)

Add once the core loop is proven safe and pleasant.

- [ ] Inline editing in preview pane — high value, high risk; validate the read-only flow first
- [ ] Preserve-case replace — fills a real gap (telescope can't); layer onto working replace
- [ ] Multiple named workspaces + switcher — once single-workspace persistence is solid
- [ ] Search/query history recall — small, but wait until persistence is battle-tested
- [ ] Runtime theme switching + additional built-in themes — after theme engine proven with the default

### Future Consideration (v2+)

Defer until product-market fit; each adds a major axis of complexity.

- [ ] Custom theme files (TOML/JSON) — extensibility; ship built-ins first, open the format once stable
- [ ] ast-grep structural search backend — second engine; only if users demand syntax-aware replace
- [ ] Multiline / context-line controls in UI — power feature; exposes more rg surface
- [ ] Search-only-in-changed-files (VCS) toggle — nice VS Code parity, niche demand

### Sequencing rationale

Build the search spine, then the safe-replace core (the actual differentiator and the riskiest correctness work), then persistence/workspaces, then the experiential layers (inline edit, theming extensibility). Inline editing and undo are the two highest-complexity items — do not let either slip into an early phase before its dependencies are rock-solid.

## Feature Prioritization Matrix

| Feature | User Value | Implementation Cost | Priority |
|---------|------------|---------------------|----------|
| rg JSON streaming + results tree | HIGH | HIGH | P1 |
| regex/case/whole-word toggles | HIGH | LOW | P1 |
| include/exclude glob fields | HIGH | MEDIUM | P1 |
| .gitignore respect + override | MEDIUM | LOW | P1 |
| keyboard navigation + counts | HIGH | LOW | P1 |
| syntax-highlighted preview | HIGH | MEDIUM | P1 |
| replace + diff + confirm + undo | HIGH | HIGH | P1 |
| per-match/per-file toggle | HIGH | MEDIUM | P1 |
| add/remove folders + auto-save | HIGH | MEDIUM | P1 |
| Miami-1984 default theme | MEDIUM | LOW | P1 |
| mouse click-focus + scroll | MEDIUM | MEDIUM | P1 |
| inline editing in preview | HIGH | HIGH | P2 |
| preserve-case replace | MEDIUM | MEDIUM | P2 |
| multiple named workspaces | MEDIUM | MEDIUM | P2 |
| search/query history recall | MEDIUM | LOW | P2 |
| runtime theme switching | MEDIUM | MEDIUM | P2 |
| custom theme files (TOML/JSON) | LOW | MEDIUM | P3 |
| ast-grep backend | MEDIUM | HIGH | P3 |
| multiline/context-line UI controls | LOW | MEDIUM | P3 |
| search-in-changed-files (VCS) | LOW | MEDIUM | P3 |

## Competitor Feature Analysis

| Feature | VS Code Search | telescope.nvim (+quickfix) | grug-far.nvim / serpl | Our Approach |
|---------|----------------|----------------------------|-----------------------|--------------|
| Search engine | Built-in (ripgrep under hood) | ripgrep | ripgrep (serpl: + ast-grep) | ripgrep shell-out, JSON streaming |
| Include/exclude globs | Space-delimited fields, `**` prefix | via live-grep-args / extensions | files filter input | VS Code-style space-delimited fields (signature) |
| Case/word/regex toggles | Aa / ab\| / .* buttons | rg flags via args | flag config / mode toggles | First-class toggle bar |
| Results view | Collapsible tree per file | picker list → quickfix | buffer with foldable results | Collapsible grouped tree |
| Replace preview | Inline preview before apply | none (edit quickfix manually) | auto diff in buffer | Live diff, mandatory before apply |
| Per-match exclude | Dismiss match/file (no easy revert) | remove quickfix entry (awkward) | delete result line | Explicit per-match/per-file toggle (revertible) |
| Preserve case | Yes ("AB" toggle) | No (known limitation) | partial (serpl yes) | Yes — fill telescope's gap |
| Undo | Relies on editor buffer undo (flaky) | editor undo per file | "simple undo away" (buffer) | Own snapshot-based batch undo |
| Inline edit | Full editor | full editor | edits a results buffer | In-place quick edit of real file |
| Theming | Editor theme | colorscheme | colorscheme | Miami-1984 + switchable + custom files |
| Persistence | Per-workspace history restore | none | history add | Auto-saved named workspaces + history |
| Standalone | Needs VS Code | Needs Neovim | Needs Neovim / standalone (serpl) | Single Go binary + ripgrep |

## Sources

- VS Code Search docs — files to include/exclude, glob syntax, preserve case, history: https://code.visualstudio.com/docs/editing/codebasics and https://code.visualstudio.com/docs/editor/glob-patterns (HIGH)
- VS Code undo-replace and dismiss-match behavior (known limitations): https://github.com/microsoft/vscode/issues/20026, https://github.com/microsoft/vscode/issues/47783, https://github.com/microsoft/vscode/issues/81641 (MEDIUM)
- ripgrep GUIDE and manpage — regex default, smart-case, -w, -g globs, .gitignore, context, streaming: https://github.com/BurntSushi/ripgrep/blob/master/GUIDE.md, https://manpages.debian.org/testing/ripgrep/rg.1.en.html (HIGH)
- grug-far.nvim — diff preview, per-match exclude via line delete, confirm on empty replace, history, syntax highlighting, "recovery is simple undo away": https://github.com/MagicDuck/grug-far.nvim (HIGH)
- serpl — VS Code-like TUI, case/whole-word/regex/AST modes, preserve case, live preview, config files, cross-platform: https://terminaltrove.com/serpl/, https://lib.rs/crates/serpl (HIGH)
- telescope.nvim — live_grep, quickfix workflow, and its preserve-case / per-file-removal limitations: https://github.com/nvim-telescope/telescope.nvim, https://github.com/nvim-lua/wishlist/issues/18, https://jaketrent.com/post/find-replace-multiple-files-telescope/ (HIGH)
- repgrep / rgtui — additional ripgrep-TUI references confirming standard feature set: https://lib.rs/crates/repgrep, https://github.com/Stef16Robbe/rgtui (MEDIUM)

---
*Feature research for: terminal code/text search & find-replace utility*
*Researched: 2026-06-19*
