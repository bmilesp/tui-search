# tui-search

A terminal UI for fast text/code search and **safe multi-file find & replace**, modeled on VS Code's search panel — powered by [ripgrep](https://github.com/BurntSushi/ripgrep) and built with the [Charm](https://charm.sh) stack ([Bubble Tea](https://github.com/charmbracelet/bubbletea) v2, Lip Gloss, Bubbles, Chroma).

Add folders to a workspace, search across them with glob include/exclude filters, preview an inline diff of every pending replacement, confirm, apply atomically, and undo — all without leaving the terminal. A synthwave **Miami-1984** theme by default.

> **Safety first:** no replacement is ever written until you explicitly confirm. Writes are atomic (write-temp-then-rename), file permissions and line endings are preserved, files changed on disk since preview are skipped (TOCTOU guard), and the last batch is always undoable.

---

## Features

- **ripgrep-powered search** — regex, literal, case/whole-word toggles, `.gitignore`-aware, glob include/exclude.
- **Live, debounced search** — results stream in ~250ms after you stop typing; no Enter required.
- **Multi-folder workspace** with a **per-folder scope** selector — search one project folder at a time; the selection is remembered across sessions.
- **Find & replace** with an **inline `[old][new]` diff** rendered directly in the results list, capture-group substitution (`$1`, `${name}`), and per-match / per-file exclude.
- **Preview pane** — syntax-highlighted (Chroma) view of the selected file, centered on the match; while replacing it shows the **resulting** text with the replacements highlighted.
- **Safe apply** — mandatory confirm dialog, atomic writes ([renameio](https://github.com/google/renameio)), encoding/EOL/permission preservation, TOCTOU content-hash guard, binary/non-UTF8 auto-skip.
- **Single-level undo** — `Ctrl+Z` restores the exact original bytes of the last applied batch.
- **Mouse support** — click to focus a pane or select a result row, mouse-wheel scroll in the results and preview panes.
- **Workspace persistence** — folders, scope, query and replacement are saved automatically (and flushed on quit) and restored on launch.
- **Open in your editor** — `Ctrl+O` opens the selected file in your OS default app.

---

## Requirements

- **[ripgrep](https://github.com/BurntSushi/ripgrep)** (`rg`) on your `PATH` — the search engine. Install via your package manager (`apt install ripgrep`, `brew install ripgrep`, …).
- **Go 1.24+** to build from source.
- A terminal with truecolor support recommended (for the theme).

> Linux/macOS are the primary targets. Atomic writes use POSIX rename semantics.

---

## Install

```sh
git clone https://github.com/bmilesp/tui-search.git
cd tui-search
go build -o tui-search .
./tui-search
```

> If your shell uses a non-module Go setup, prefix Go commands with `GO111MODULE=on GOTOOLCHAIN=auto`.

---

## Usage

Launch `tui-search`, press `Ctrl+F` to add a workspace folder, then type a query. Results stream in live. Type a replacement to preview the diff, press `Ctrl+R` to review and apply, and `Ctrl+Z` to undo.

### Keybindings

| Key | Action |
|-----|--------|
| `Ctrl+F` | Open the **folders** modal (add / remove workspace folders) |
| `Tab` | Move between the **search inputs** (query → replace → include → exclude → toggles → scope) |
| `Shift+Tab` | Move focus between **panes** (search → results → preview) |
| `Enter` | In the query: **run search**. On a results row: **open it in the preview** |
| `Ctrl+R` | **Replace all** — opens the confirm dialog (requires a replacement) |
| `Ctrl+Z` | **Undo** the last applied replace batch |
| `Ctrl+O` | **Open** the selected file in the OS default app |
| `x` / `X` | Exclude the selected **match** / **file** from the replace batch |
| `[` / `]` | Resize the results/preview **split** |
| `space` | Cycle the focused **scope** selector / toggle |
| Mouse | Click to focus a pane or select a result; wheel scrolls results & preview |
| `Ctrl+C` | Quit (state is flushed and restored next launch) |

### Find & replace flow

1. Search for a term, then type a replacement — an inline `[old][new]` diff appears on each matching line. When replacing, matching is forced **case-sensitive** so the replacement targets exact case.
2. Optionally exclude individual matches (`x`) or whole files (`X`).
3. `Ctrl+R` opens the **Confirm Replace** dialog with match and file counts (and any skipped binary/changed-on-disk files).
4. Confirm to apply atomically. The search re-runs against the new text so you can verify the result.
5. `Ctrl+Z` restores the exact original bytes of that batch.

---

## How it works

- **Search** shells out to `rg --json` and parses the JSON Lines stream incrementally — ripgrep is the single source of truth for matching, globbing, and gitignore rules.
- **Replacement** is computed in Go (`regexp` + capture-group expansion) against the file bytes, and the **same** edit set drives both the diff preview and the on-disk write via [go-udiff](https://github.com/aymanbagabas/go-udiff)'s `ApplyBytes` — guaranteeing **preview == apply**.
- **Writes** go through `renameio` (write-temp-then-rename) with original permissions, after a `sha256` content-hash re-check (TOCTOU) and a binary/non-UTF8 skip.
- **Undo** snapshots each target file's original bytes in memory before writing and restores them through the same atomic path.

### Built with

Go · [Bubble Tea v2](https://github.com/charmbracelet/bubbletea) · [Lip Gloss](https://github.com/charmbracelet/lipgloss) · [Bubbles](https://github.com/charmbracelet/bubbles) · [Chroma](https://github.com/alecthomas/chroma) · [go-udiff](https://github.com/aymanbagabas/go-udiff) · [renameio](https://github.com/google/renameio) · [go-toml](https://github.com/pelletier/go-toml) · ripgrep

---

## License

[MIT](LICENSE) © 2026 bmilesp
