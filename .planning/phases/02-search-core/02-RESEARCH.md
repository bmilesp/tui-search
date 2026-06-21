# Phase 2: Search Core - Research

**Researched:** 2026-06-21
**Domain:** Streaming subprocess (ripgrep `--json`) → Bubble Tea v2 incremental UI; byte/rune/cell offset arithmetic; virtualized grouped results; keyboard navigation
**Confidence:** HIGH (rg JSON semantics empirically confirmed on local rg 14.1.0 + official docs; charm.land v2 APIs read from local module cache)

## Summary

Phase 2 turns the Phase 1 shell into a working search panel. The data path is: search-bar fields (query + include/exclude globs + case/word/regex toggles) → build a `[]string` argv with a `--` separator → `exec.CommandContext` running `rg --json` → stream NDJSON lines over a channel into the Bubble Tea v2 update loop → render a virtualized, grouped-by-file results tree with inline match highlighting → keyboard navigation to a specific match. The entire phase lives inside the locked Phase 1 contract (theme.Styles, 30/70 layout, focus = border color) and the approved 02-UI-SPEC (P2-D01..D19).

Every one of the five CRITICAL research questions carried in STATE.md is now answered with a concrete, citable result. The headline facts: **rg submatch `start`/`end` are byte offsets into `lines.text` (or the base64-decoded `lines.bytes` for non-UTF8 lines)** — verified empirically and in the official `grep-printer` docs. Highlighting therefore requires a **byte-offset → rune-index → terminal-cell** conversion, and `lipgloss.StyleRunes` (which takes **rune indices**) plus `ansi.StringWidth`/`displaywidth` (cell widths) are the right tools — already in the dependency graph. **rg exit codes are 0=matches, 1=no-matches, 2=error**; exit 1 is the normal "No matches" state (P2-D13), exit 2 (bad regex / IO) surfaces stderr's first line in the results body. **`-M/--max-columns` has no effect under `--json`**, so the app — not rg — must defend against minified/long lines (large `bufio.Scanner` buffer + cell-truncate at render).

A key design correction: **Bubbles `list` is paginator-based (page-flipping) with built-in title/filter/status chrome — it is a poor fit for a continuous-scroll grouped tree.** The simplest, most controllable implementation is a custom virtualized renderer over the already-imported `viewport` (or pure Lip Gloss slicing of a flattened row model) with the app owning the cursor, scroll offset, and the 2,000-row cap. This keeps the height math deterministic (Phase 1 discipline) and avoids fighting the `list` widget's pagination and chrome.

**Primary recommendation:** Build a thin vertical slice — `internal/search` service (argv builder + NDJSON streamer + epoch-tagged cancellation) wired through a flattened-row results model rendered by the app's own virtualized viewport — then layer toggles, globs, counts, and the truncation banner. Convert rg byte offsets to rune indices once per displayed line and paint with `lipgloss.StyleRunes`. Do NOT use Bubbles `list`; do NOT implement glob matching in Go.

## User Constraints (from CLAUDE.md + UI-SPEC; no CONTEXT.md exists)

> `/gsd:discuss-phase` was skipped for Phase 2. There is no CONTEXT.md. The binding constraints are CLAUDE.md (tech stack) and the APPROVED 02-UI-SPEC.md (P2-D01..D19). Treat both with the authority of locked decisions.

### Locked Decisions (CLAUDE.md)
- **Search = shell out to `rg --json` and parse JSON Lines.** Do NOT use a Go regex/walk engine.
- **Globs pass straight to ripgrep** via `-g`/`--iglob` (include) and `-g '!pat'` (exclude). Do NOT implement glob matching in Go. `bmatcuk/doublestar` is optional client-side validation only — NOT matching.
- **Build command args as `[]string` with a `--` separator** (pattern and paths after `--` so a query/path starting with `-` is never parsed as a flag).
- **Run via `os/exec.CommandContext`** so a query/toggle/glob change cancels the in-flight search. Read `cmd.StdoutPipe()` with a `bufio.Scanner` (raised buffer). Stream into the model via a `tea.Cmd` + channel loop.
- **Use byte offsets from `submatches`** to highlight the hit — not naive string search.
- **charm.land v2 stack only**, vanity import paths, all charm libs on the same v2 generation. No v1, no v1/v2 mixing.

### Claude's Discretion (resolved in UI-SPEC as P2-D01..D19, VS Code-aligned)
- Result cap 2,000 (P2-D03); grouped-by-file tree (P2-D04); match highlight = lavender+bold+underline (P2-D05); accent semantics lavender=focus/selection/match, cyan=active-toggle/spinner (P2-D06/D08/D09); selected row = lavender fg, no bg (P2-D07); Enter submits (P2-D10); error/empty/truncation copy (P2-D11/D12/D13); sub-focus model (P2-D15); toggle keys space + Alt+C/W/R (P2-D16); nav ↑↓/kj/PgUp/PgDn/Home/End (P2-D17); space/←→ expand-collapse (P2-D18); `q` literal inside text fields (P2-D19).

### Deferred Ideas (OUT OF SCOPE)
- Search-as-you-type live debounced results (**SRCH-10, v2** — explicit-Enter only this phase).
- Preview pane content (Phase 3) — this phase only records/emits the selected match.
- Mouse (Phase 6); folder add/remove (Phase 4); replace (Phase 5).
- Windows support (Linux/macOS first).

## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| SRCH-01 | Query → matches across all workspace folders | argv builder (§Code Examples); paths arg = workspace folders (Phase 4 supplies the list; this phase uses CWD/seam) |
| SRCH-02 | Results stream incrementally; UI responsive (spinner) | NDJSON channel + tea.Cmd loop (Pattern 2); spinner.Tick on each batch (Pattern 5) |
| SRCH-03 | Toggle case-sensitive | flag map: on→`-s`, off→`-i` or smart-case `-S` (§Flag Mapping) |
| SRCH-04 | Toggle whole-word | `-w` when on |
| SRCH-05 | Toggle regex | off→`-F` (fixed-strings); on→default (regex); regex errors → exit 2 → results-body error (P2-D13) |
| SRCH-06 | Live match + file counts | count from `match`/`end`/`summary` messages; bold counters in header |
| SRCH-07 | Navigate results, jump to a match | flattened-row model + cursor; Enter on a match row emits selection |
| SRCH-08 | Space-delimited include globs | split on spaces → repeated `-g 'pat'` |
| SRCH-09 | Space-delimited exclude globs (file+folder) | split → repeated `-g '!pat'` |
| UI-01 | Entire phase keyboard-driven | sub-focus FSM in search bar; results nav keymap; no mouse |

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| Match finding, regex, glob, gitignore | External process (ripgrep) | — | rg is the single source of truth (CLAUDE.md); never reimplemented in Go |
| Argv construction + flag mapping | Search service (`internal/search`) | — | Pure function of query+toggles+globs; table-testable; no UI |
| NDJSON streaming + cancellation + epoch | Search service (tea.Cmd-producing) | Bubble Tea runtime | Service owns the channel/goroutine; runtime owns scheduling |
| Byte→rune→cell offset conversion | Search service / render helper | Lip Gloss `StyleRunes` | Conversion is pure data logic; painting is styling |
| Result aggregation, cap, grouping | Results model (app/panes) | — | App owns the flattened-row model, cursor, scroll, cap |
| Virtualized rendering | Results pane (custom viewport/slice) | Lip Gloss | App slices visible rows; Lip Gloss styles them |
| Keyboard routing (sub-focus, nav) | Root AppModel Update | keymap | Phase 1 FSM extended; single keymap source of truth |
| Spinner animation | Results/count header | Bubbles `spinner` | Standard widget; cyan per P2-D08 |

## Standard Stack

### Core (all already in go.mod — verified)
| Library | Version (verified) | Purpose | Why Standard |
|---------|--------------------|---------|--------------|
| ripgrep (`rg`) | 14.1.0 on PATH | Search engine | `[VERIFIED: rg --version]`; guaranteed present post Phase 1 preflight gate |
| `charm.land/bubbletea/v2` | v2.0.7 | Runtime, KeyPressMsg, tea.Cmd/Batch/Tick | `[VERIFIED: go.mod]` |
| `charm.land/bubbles/v2` | v2.1.0 | `textinput` (fields), `spinner`, `key`, `help` | `[VERIFIED: go.mod + module cache]` |
| `charm.land/lipgloss/v2` | **v2.0.4** (CLAUDE.md says v2.0.0 — actual is v2.0.4) | Styling, `JoinVertical/Horizontal`, `StyleRunes`, `Width` | `[VERIFIED: go.mod]` |
| `os/exec` + `bufio` + `encoding/json` (stdlib) | go 1.25 | Subprocess, line scan, NDJSON decode | `[VERIFIED]` stdlib; no new dep needed |

### Supporting (available transitively — verified in cache)
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| `github.com/charmbracelet/x/ansi` | v0.11.7 (indirect) | `ansi.StringWidth`, `ansi.Truncate`/`TruncateWc`, `Cut` | Cell-width math + safe long-line truncation at render |
| `github.com/clipperhouse/displaywidth` | v0.11.0 (indirect) | Grapheme/cell width, `TruncateString` | Alternative cell-width source (used by ansi internally) |
| `github.com/mattn/go-runewidth` / `rivo/uniseg` | indirect | Rune/grapheme width primitives | Low-level; prefer `ansi.StringWidth` |
| Bubbles `viewport` | v2.1.0 | Scroll container for results body | Already used by preview shell; reuse for results virtualization OR hand-slice |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Custom virtualized results (viewport/slice) | Bubbles `list` | **list is paginator-based (page-flip, not continuous scroll), ships title/filter/status chrome, and its `Item`/`ItemDelegate` model fights a grouped tree. Avoid for this UI.** `[VERIFIED: list.go in cache — Paginator field, SetShowTitle/Filter/StatusBar, page-based CursorUp/Down]` |
| `encoding/json` per line | `json.Decoder.Token()` streaming | Per-line `json.Unmarshal` into a typed struct is simpler and sufficient (each NDJSON line is one complete object) |
| smart-case `-S` (case off) | hard `-i` (case off) | UI-SPEC toggle is binary case-sensitive on/off → map off to `-i` for predictability; smart-case is a possible refinement (note it) |
| `doublestar` glob preview | none | Optional; rg validates globs itself. Omit for MVP unless live glob preview is wanted |

**No new packages need installing.** Everything required is already in go.mod (direct) or the module graph (indirect, promote to direct if imported).

## Package Legitimacy Audit

> No new external packages are introduced in Phase 2. All libraries are already pinned in go.mod with a committed go.sum (Phase 1 supply-chain integrity). slopcheck/registry audit is **not applicable** — Go module integrity is governed by go.sum + proxy.golang.org, not a registry name-resolution gate.

| Package | Registry | Source Repo | Disposition |
|---------|----------|-------------|-------------|
| (none new) | — | — | N/A — reuse pinned go.mod deps only |

**Packages removed:** none. **Flagged:** none. If a plan promotes an indirect dep (`x/ansi`, `displaywidth`) to direct, that is a `go mod tidy` change against already-trusted go.sum entries — no new trust decision.

## Critical Question Resolutions (the 5 STATE.md blockers)

### Q1 — rg offset arithmetic: byte vs rune, text vs bytes, → terminal cells

**FACT (HIGH):** Submatch `start`/`end` are **byte offsets into `lines.text`** (or into the base64-decoded `lines.bytes` for non-UTF8 lines). `[VERIFIED: empirical — match "llo" in "héllo" returns start=3 (h=1B + é=2B), not rune index 2]` `[CITED: docs.rs/grep-printer JSON — "The offsets included in each submatch correspond to byte offsets into lines"]`

**FACT (HIGH):** The `lines` and `submatch.match` fields are an "Arbitrary Data" object: `{"text": "..."}` for valid UTF-8, `{"bytes": "<base64>"}` for invalid UTF-8. `[VERIFIED: empirical — Latin-1 file produced "lines":{"bytes":"Y2Fm6SBtYXRjaAo="} with submatch start/end still byte offsets]` `[CITED: grep-printer]`. `path` uses the same text/bytes encoding.

**Conversion pipeline (byte → rune → cell) — the load-bearing detail for P2-D05:**
1. Decode the line to a Go `string`: from `lines.text` directly, or `base64.StdEncoding.DecodeString(lines.bytes)` then `string(...)` (invalid UTF-8 bytes become U+FFFD on render — acceptable; flag the line as binary-ish).
2. rg gives `start`/`end` as **byte indices** into that string. Convert each to a **rune index**: count runes in `line[:start]` (e.g. `utf8.RuneCountInString(line[:start])`), same for `end`. Build the `[]int` rune-index range for the matched span.
3. Paint with **`lipgloss.StyleRunes(line, matchedRuneIndices, matchedStyle, normalStyle)`** — its `indices []int` parameter is **rune indices**, not bytes. `[VERIFIED: lipgloss styleruns.go signature `StyleRunes(str string, indices []int, matched, unmatched Style)`]`
4. **Cell width is a separate axis** used only for layout/truncation (not for picking the highlight span): tabs and wide runes (CJK, emoji) occupy >1 cell. Use `ansi.StringWidth(s)` to measure displayed cells and `ansi.TruncateWc(line, maxCells, "…")` to clip a long line to the pane width **before** styling, OR style then truncate with an ansi-aware cut (`ansi.Cut`/`TruncateWc` preserve SGR). `[VERIFIED: x/ansi exports StringWidth, Truncate, TruncateWc, Cut, CutWc]`

**Gotcha — tabs:** rg returns the literal `\t` in `lines.text`; the terminal renders it as a variable-width stop. Either expand tabs to spaces before measuring/styling (recommended — deterministic) or accept that cell columns won't match byte columns. Expanding tabs keeps cell math correct and the match span aligned.

**Recommendation:** Helper `highlightLine(line string, submatches []ByteRange, maxCells int) string` that (a) decodes, (b) optionally expands tabs, (c) cell-truncates to `maxCells`, (d) maps surviving byte ranges to rune indices, (e) `StyleRunes`. Table-test it with ASCII, accented (`héllo`), CJK/emoji, tab-prefixed, and truncation cases.

### Q2 — Streaming + cancellation (epoch tagging)

**Pattern (HIGH):** `[VERIFIED: bubbletea commands.go + community pattern]` The canonical Bubble Tea streaming idiom is "one channel, a read-command that returns one message and re-issues itself":
- A search-start `tea.Cmd` launches the goroutine: `cmd := exec.CommandContext(ctx, "rg", args...)`, `stdout, _ := cmd.StdoutPipe()`, `cmd.Start()`, then a goroutine `bufio.Scanner` loop decodes each line and sends a typed msg on a buffered channel; closes the channel on EOF/exit.
- A `waitForMatch(ch) tea.Cmd` does `return <-ch` (one read → one msg). `Update` handles that msg, then returns `waitForMatch(ch)` again to pull the next — this keeps the read off the main loop while the loop stays responsive.
- **Cancellation:** store the `context.CancelFunc` for the active search in the model. On any query/toggle/glob change or new Enter, call `cancel()` (kills rg via context) and start a fresh search with a new context.
- **Epoch/generation tagging (the stale-result guard):** increment a `searchEpoch int` on every new search; stamp every emitted msg with the epoch it belongs to. In `Update`, **drop any msg whose epoch != current** — this drains stale results from a cancelled run that were already in flight when cancel happened. Without this, late lines from the killed rg can contaminate the new result set. `[ASSUMED→recommended pattern; standard Bubble Tea practice]`

### Q3 — Coalescing under high match volume + the 2,000 cap

**Risk:** A broad query (e.g. `e` across a large tree) emits matches faster than the update loop can render, flooding the queue. **Mitigations (recommended):**
- **Batch in the goroutine:** accumulate matches into a slice and emit a `matchBatchMsg []Match` every N matches (e.g. 200) or every ~16ms (`time.Ticker`), whichever first — far fewer messages than one-per-match. `[ASSUMED→recommended]`
- **Hard cap = 2,000 (P2-D03, single named const).** Once the model holds 2,000, stop appending, set `truncated=true`, and `cancel()` the rg process (no reason to keep scanning). Render the truncation banner (P2-D12 copy). This is the OOM/freeze guard (SC-4).
- **Backpressure:** a bounded buffered channel (e.g. cap 1024) means the scanner goroutine blocks when the loop falls behind — natural backpressure, no unbounded memory. Combined with the 2,000 cap and cancel-on-cap, memory is strictly bounded.
- **Virtualization:** only the visible window of rows is painted regardless of how many are held (≤2,000), so render cost is O(viewport height), not O(matches).

### Q4 — Scanner buffer sizing + message types

**FACT (HIGH):** `bufio.Scanner` default max token is 64KB; **minified files produce single lines far larger** → `bufio.ErrTooLong`. Raise it: `sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)` (16MB ceiling — generous; tune). On a still-too-long line, treat as a soft error for that line (skip with a flag), don't crash. `[VERIFIED: stdlib bufio behavior; CLAUDE.md "raise the buffer; long lines exist"]`

**FACT (HIGH):** **`-M/--max-columns` has NO effect when `--json` is set** `[VERIFIED: rg --help — "the aforementioned flags ... -M/--max-columns ... have no effect when --json is set"]`. So rg will NOT pre-clip long lines for you; the scanner buffer + render-time cell truncation are mandatory.

**Five message types and fields to consume `[VERIFIED: empirical rg 14.1.0 + grep-printer docs]`:**
| `type` | Consume | Use |
|--------|---------|-----|
| `begin` | `data.path.text` (or `.bytes`) | New file group header; create group |
| `match` | `path`, `lines.text`/`.bytes`, `line_number`, `submatches[].{start,end,match}`, `absolute_offset` | Append a match row; offsets drive highlight; absolute_offset reserved for Phase 5 |
| `context` | `path`, `lines`, `line_number` | **Ignore this phase** (context lines = preview, Phase 3). Don't request `-A/-B/-C` |
| `end` | `data.path.text`, `data.stats.{matched_lines,matches}` | Close file group; per-file count |
| `summary` | `data.stats.{matches, ...}`, `elapsed_total` | Search done → stop spinner, finalize counts. **Always emitted, even on no-match (exit 1)** |

Decode each line with `json.Unmarshal` into a typed struct (a tagged union: read `type` first, then unmarshal `data` into the matching shape).

### Q5 — Flag mapping + regex error surfacing

**Flag mapping `[VERIFIED: rg --help]`:**
| Control | Off | On |
|---------|-----|-----|
| Case-sensitive (SRCH-03) | `-i` (ignore-case) | `-s` (case-sensitive). *(Smart-case `-S` is an option but UI is binary.)* |
| Whole-word (SRCH-04) | (nothing) | `-w` |
| Regex (SRCH-05) | `-F` (fixed-strings → literal) | (nothing → default regex) |
| Include glob (SRCH-08) | — | repeated `-g 'pat'` per space-split token |
| Exclude glob (SRCH-09) | — | repeated `-g '!pat'` per token |
| Always | `--json` (implies `--stats`); `--` before pattern + paths | |

Order: `rg --json [-i|-s] [-w] [-F] -g 'a' -g 'b' -g '!c' -- <pattern> <path...>`. Build as `[]string`; never `sh -c`; the `--` separator guarantees a `-`-leading query/path is treated literally.

**Exit-code / error surfacing `[VERIFIED: empirical]`:** rg exit **0**=matches found, **1**=no matches (summary still printed), **2**=error (bad regex, unreadable path, IO). Map per P2-D13:
- exit 1 → **No-results state** (`No matches.` + faint hint). NOT an error.
- exit 2 → **error state in the results body**: read `cmd.Stderr` (capture to a buffer), show first line as `Search failed: {stderr line}.` / `Invalid regex: {rg error}.` Never crash, never modal. `[VERIFIED: bad regex `(` → stderr "regex parse error: unclosed group", exit 2]`
- Capture stderr separately (`cmd.StderrPipe()` or a `bytes.Buffer`) so it never pollutes the NDJSON stdout stream.

## Architecture Patterns

### System Architecture Diagram

```
                       ┌─────────────────────────────────────────────┐
 keyboard ───────────► │  Root AppModel.Update (Phase 1 FSM extended) │
 (Enter/toggle/glob)   │  - sub-focus in search bar (P2-D15)          │
                       │  - results nav (P2-D17)                      │
                       │  - on submit/change: epoch++, cancel(), start│
                       └───────────────┬─────────────────────────────┘
                                       │ startSearchCmd(query,flags,globs,paths,epoch)
                                       ▼
        ┌──────────────────────────────────────────────────────────────┐
        │ internal/search service                                       │
        │  argv = buildArgs(...)  ──►  exec.CommandContext(ctx,"rg",..) │
        │  stdout pipe ─► bufio.Scanner(16MB) ─► json.Unmarshal per line│
        │  stderr pipe ─► bytes.Buffer (error surfacing)                │
        │  goroutine: batch matches (N or ~16ms) ─► buffered chan       │
        └───────────────┬──────────────────────────────────────────────┘
                        │ matchBatchMsg{epoch,[]Match} / beginMsg / endMsg
                        │ summaryMsg / errMsg   (each stamped with epoch)
                        ▼  (waitForMsg tea.Cmd: read one, re-issue)
        ┌──────────────────────────────────────────────────────────────┐
        │ Results model (flattened rows)                                │
        │  if msg.epoch != current → DROP (stale guard)                 │
        │  append until cap=2000 → then truncated=true, cancel()        │
        │  rows = [fileHeader, matchRow*, fileHeader, ...] (collapsible)│
        │  cursor + scrollOffset own navigation                         │
        └───────────────┬──────────────────────────────────────────────┘
                        ▼  View (virtualized: paint visible window only)
        ┌──────────────────────────────────────────────────────────────┐
        │ Left column render (JoinVertical):                            │
        │  search bar block │ count header (+spinner) │ list body │     │
        │  optional truncation banner                                   │
        │  match rows: highlightLine() → lipgloss.StyleRunes (lavender) │
        └──────────────────────────────────────────────────────────────┘
```

### Recommended Project Structure
```
internal/
├── search/
│   ├── args.go        # buildArgs(opts) []string — pure, table-tested (flag/glob mapping)
│   ├── stream.go      # exec.CommandContext + scanner + NDJSON decode + batching + chan
│   ├── message.go     # typed NDJSON structs (begin/match/end/summary) + tea.Msg types
│   ├── highlight.go   # byte→rune→cell conversion + StyleRunes painting
│   └── *_test.go      # table tests: args, decode, highlight (ASCII/accent/CJK/tab/trunc)
├── panes/
│   ├── searchbar.go   # EXTEND: sub-focus FSM, toggle bar, Focus()/Blur(), value getters
│   └── results.go     # REPLACE shell: flattened-row model, cursor/scroll, virtualized View,
│                      #   count header, spinner, truncation banner, expand/collapse
└── app/
    ├── app.go         # wire startSearch on Enter; route keys by focus; epoch/cancel state
    └── keys.go        # EXTEND keymap: toggles (Alt+C/W/R, space), nav (↑↓ kj PgUp/Dn Home/End)
```
(Promote `x/ansi` to a direct dep when `highlight.go` imports it; `go mod tidy`.)

### Pattern 1: Pure argv builder (table-testable)
**What:** A pure function `buildArgs(SearchOpts) []string` mapping query+toggles+globs+paths to rg flags with `--`.
**When:** Always — keeps flag logic out of the streamer and 100% unit-testable.
```go
// Source: derived from rg --help (verified) + CLAUDE.md
func buildArgs(o SearchOpts) []string {
    a := []string{"--json"}
    if o.CaseSensitive { a = append(a, "-s") } else { a = append(a, "-i") }
    if o.WholeWord     { a = append(a, "-w") }
    if !o.Regex        { a = append(a, "-F") } // fixed-strings when regex OFF
    for _, g := range o.Includes { a = append(a, "-g", g) }      // SRCH-08
    for _, g := range o.Excludes { a = append(a, "-g", "!"+g) }  // SRCH-09
    a = append(a, "--", o.Query)                                 // -- guards leading '-'
    a = append(a, o.Paths...)                                    // workspace folders
    return a
}
```

### Pattern 2: Stream NDJSON over a channel into Bubble Tea v2
**What:** Goroutine scans rg stdout, batches, sends epoch-stamped msgs; `waitForMsg` pulls one per Update tick.
**When:** The core of SRCH-02 responsiveness.
```go
// Source: bubbletea commands.go (verified) + canonical streaming idiom (WebSearch verified)
func startSearch(ctx context.Context, epoch int, args []string) tea.Cmd {
    return func() tea.Msg {
        ch := make(chan tea.Msg, 1024) // bounded → backpressure
        cmd := exec.CommandContext(ctx, "rg", args...)
        stdout, _ := cmd.StdoutPipe()
        var stderr bytes.Buffer; cmd.Stderr = &stderr
        _ = cmd.Start()
        go func() {
            defer close(ch)
            sc := bufio.NewScanner(stdout)
            sc.Buffer(make([]byte, 0, 64<<10), 16<<20) // 16MB for minified lines
            // ... decode each line, batch matches, send epoch-stamped msgs on ch ...
            werr := cmd.Wait() // inspect ExitCode: 1=no-match, 2=error(stderr)
            _ = werr
        }()
        return streamReadyMsg{epoch: epoch, ch: ch}
    }
}
// On streamReadyMsg: store ch, return waitForMsg(ch).
func waitForMsg(ch chan tea.Msg) tea.Cmd { return func() tea.Msg { return <-ch } }
// In Update: handle msg; if epoch matches, apply; then return waitForMsg(ch) again.
```

### Pattern 3: Epoch-tagged stale-result drop
**What:** Every search increments `model.epoch`; every emitted msg carries its epoch; Update drops mismatches.
**When:** On every query/toggle/glob change. Prevents a cancelled run's in-flight lines from corrupting new results.

### Pattern 4: Flattened-row virtualized results (NOT Bubbles list)
**What:** Model holds `[]Row` where a Row is either a FileHeader or a MatchRow; collapse hides a group's MatchRows. View paints only `rows[scrollOffset : scrollOffset+viewportHeight]`. Cursor moves over visible rows; auto-scroll keeps it in view.
**Why not list:** `[VERIFIED]` Bubbles `list` is paginator-based with title/filter/status chrome and an Item/delegate model that fights a grouped collapsible tree. A hand-rolled slice over the known viewport height is simpler, deterministic (Phase 1 height discipline), and gives full control of P2-D04/D07/D17/D18.

### Pattern 5: Spinner during streaming
```go
// Source: bubbles/spinner (verified API: New, Tick, Update, View, WithStyle)
sp := spinner.New(spinner.WithStyle(cyanStyle))
// Init/start: return sp.Tick. On spinner.TickMsg: sp, cmd = sp.Update(msg); keep ticking while in-flight.
// On summaryMsg/exit: stop issuing Tick → spinner disappears (P2-D08).
```

### Anti-Patterns to Avoid
- **Using Bubbles `list` for the grouped tree** — pagination + chrome fight the design (Pattern 4).
- **Naive `strings.Index` to highlight** — use submatch byte offsets (CLAUDE.md).
- **Rune-indexing rg offsets directly** — they're BYTES; convert first (Q1).
- **`sh -c "rg ..."`** — shell injection + glob mangling; use `[]string` argv (Pattern 1).
- **Treating exit 1 as an error** — it's "no matches" (P2-D13).
- **One tea.Msg per match** — floods the loop; batch (Q3).
- **Default 64KB scanner buffer** — `ErrTooLong` on minified files; raise to 16MB (Q4).
- **Mixing stderr into stdout** — corrupts NDJSON; capture stderr separately.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Glob matching / gitignore | Go glob engine | rg `-g`/`!` flags | rg is the single source of truth; double-filtering diverges (CLAUDE.md) |
| Regex search/walk | filepath.WalkDir + regexp | rg `--json` | Loses speed, gitignore, glob parity — defeats core value |
| Cell-width measurement | Manual rune→width tables | `ansi.StringWidth` / `displaywidth` | Wide runes, ZWJ emoji, combining marks — already solved & imported |
| ANSI-safe truncation | Manual byte slicing | `ansi.TruncateWc` / `ansi.Cut` | Plain slicing splits SGR escapes and multibyte runes |
| Span highlighting | Manual SGR insertion | `lipgloss.StyleRunes` | Handles rune indexing + style composition |
| Spinner animation | time.Ticker + frames | `bubbles/spinner` | Standard, themeable, FPS-managed |
| Process cancellation | Manual kill + pgid | `exec.CommandContext(ctx,...)` | ctx cancel kills the child cleanly |

**Key insight:** Phase 2's only genuinely novel logic is (1) the byte→rune→cell offset conversion and (2) the epoch-tagged streaming/cancel model. Everything else is wiring existing, trusted primitives.

## Runtime State Inventory

> Not a rename/refactor/migration phase — this is greenfield feature work on a clean shell. Section included for completeness; all categories verified empty.

| Category | Items Found | Action |
|----------|-------------|--------|
| Stored data | None — no persistence until Phase 4 | none |
| Live service config | None | none |
| OS-registered state | None | none |
| Secrets/env vars | None | none |
| Build artifacts | None — pure source additions; `go mod tidy` may promote `x/ansi` to direct | run `go mod tidy` |

## Common Pitfalls

### Pitfall 1: rune-vs-byte highlight misalignment
**What goes wrong:** Match highlight is shifted right of the real match on any line containing non-ASCII before the match.
**Why:** rg returns byte offsets; `StyleRunes` wants rune indices.
**Avoid:** Convert byte→rune index before painting (Q1). Test with `héllo`/CJK fixtures.
**Warning sign:** Highlight off-by-N where N = number of multibyte chars left of the match.

### Pitfall 2: scanner ErrTooLong on minified files
**What goes wrong:** Search silently stops mid-file (or errors) on a `.min.js`.
**Why:** Default 64KB token limit.
**Avoid:** `sc.Buffer(..., 16<<20)`; skip+flag any line still over the limit. `[VERIFIED rg won't help: -M ignored under --json]`
**Warning sign:** Results truncate at a specific large file; `scanner.Err()` is `bufio.ErrTooLong`.

### Pitfall 3: stale results from a cancelled search
**What goes wrong:** Switching queries fast shows a mix of old + new matches.
**Why:** rg lines already in the channel when `cancel()` fired still arrive.
**Avoid:** Epoch tag every msg; drop epoch mismatches (Pattern 3).
**Warning sign:** Counts jitter or exceed the visible rows after rapid retyping.

### Pitfall 4: UI freeze on a broad query
**What goes wrong:** Typing `e` Enter freezes the TUI.
**Why:** Unbounded matches + one-msg-per-match flood + no cap.
**Avoid:** Batch msgs, bounded channel (backpressure), 2,000 cap with cancel-on-cap (Q3, P2-D03).
**Warning sign:** Memory climbs; spinner stops animating (loop starved).

### Pitfall 5: stderr corrupting NDJSON
**What goes wrong:** A JSON decode error appears mid-stream on permission-denied paths.
**Why:** rg writes warnings/errors to stderr; if merged into stdout the scanner chokes.
**Avoid:** Separate stderr capture (`cmd.Stderr = &buf`); surface on exit 2 (P2-D13).

### Pitfall 6: double-counting the pane border (carried Phase 1)
**What goes wrong:** Results list overflows its pane by 1–2 rows; layout jumps.
**Why:** Forgetting the `borderThickness` subtraction on the new count-header/banner/list split.
**Avoid:** Extend `relayout()` deterministically: leftInnerHeight − searchBlock − 1(header) − [1 if truncated] → list viewport height. Keep it pure & table-tested (UI-SPEC P2-D02; layout.go discipline).

### Pitfall 7: `q` quitting while typing a query containing "q"
**What goes wrong:** Typing "query" quits the app.
**Why:** Global `q` binding (Phase 1).
**Avoid:** Route keys by focus — inside a focused textinput, pass `q` to the field; quit there is only Ctrl+C (P2-D19).

## Code Examples

### Decode one NDJSON line (tagged union)
```go
// Source: empirical rg 14.1.0 output + grep-printer docs (verified)
type rgLine struct {
    Type string          `json:"type"` // begin|match|end|summary|context
    Data json.RawMessage `json:"data"`
}
type rgData struct {
    Path struct{ Text string `json:"text"` } `json:"path"`
    Lines struct {
        Text  string `json:"text"`  // present for UTF-8
        Bytes string `json:"bytes"` // base64, present for non-UTF8
    } `json:"lines"`
    LineNumber int `json:"line_number"`
    Submatches []struct {
        Start int `json:"start"` // BYTE offset into Lines
        End   int `json:"end"`   // BYTE offset into Lines
        Match struct{ Text, Bytes string } `json:"match"`
    } `json:"submatches"`
}
```

### Byte-range → rune indices for StyleRunes
```go
// Source: lipgloss.StyleRunes (verified rune-index API) + Q1
func runeIndices(line string, startByte, endByte int) []int {
    start := utf8.RuneCountInString(line[:startByte])
    end   := utf8.RuneCountInString(line[:endByte])
    idx := make([]int, 0, end-start)
    for i := start; i < end; i++ { idx = append(idx, i) }
    return idx
}
// paint: lipgloss.StyleRunes(line, idx, matchStyle /*lavender+bold+underline*/, normalStyle)
```

### Detect rg exit semantics
```go
// Source: empirical (0=match,1=no-match,2=error) — verified
err := cmd.Wait()
code := 0
if ee, ok := err.(*exec.ExitError); ok { code = ee.ExitCode() }
switch code {
case 0, 1: // 1 = no matches → No-results state (NOT error)
default:   // 2 → error state, surface stderr first line (P2-D13)
}
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Parse rg colored/plain text | `rg --json` NDJSON | rg ≥ 0.8 | Robust offsets, no filename-colon breakage (CLAUDE.md) |
| Bubble Tea v1 `View() string` | v2 `View() tea.View` struct | v2 GA Feb 2026 | Phase 1 already on v2; alt-screen/mouse are View fields |
| Bubbles `list` for any list | custom viewport/slice for trees | n/a (design fit) | `list` is page-based + chrome-heavy; wrong for grouped tree |
| `lipgloss` v2.0.0 (CLAUDE.md) | **v2.0.4** (actual go.mod) | patch | No API break; just note the version drift |

**Deprecated/outdated:** Bubble Tea v1; `BurntSushi/toml`; in-Go glob/search engines (all per CLAUDE.md "What NOT to Use").

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|-------|---------|---------------|
| A1 | Batch threshold (~200 matches / 16ms) is a good default | Q3 | LOW — tunable constant; affects smoothness not correctness |
| A2 | Channel buffer 1024 / scanner 16MB are sufficient | Q4/Pattern 2 | LOW — tunable; backpressure + cap bound memory regardless |
| A3 | Case-OFF maps to `-i` (not smart-case `-S`) | Q5 | LOW — UI is binary; `-S` is a documented refinement |
| A4 | Workspace paths arg: this phase searches CWD via a seam (folder list is Phase 4) | argv/SRCH-01 | MEDIUM — confirm the planner wires a `Paths` seam now, populated by Phase 4. SRCH-01 says "all workspace folders"; with no persistence yet, default to CWD or a configurable folder list seam |
| A5 | Epoch-drop is the chosen stale-guard (vs. recreating the model) | Q2/Pattern 3 | LOW — standard, well-understood |
| A6 | Tabs expanded to spaces before cell math | Q1 | LOW — alternative is accepting cell≠byte columns; expansion is cleaner |

## Open Questions

1. **Search root for SRCH-01 before Phase 4 persistence exists.**
   - Known: SRCH-01 = "across all workspace folders"; Phase 4 owns the folder list/persistence.
   - Unclear: what paths to pass to rg this phase.
   - Recommendation: add a `Paths []string` seam on the search service defaulting to `["."]` (CWD); Phase 4 populates it. Confirm with planner — keeps the vertical slice runnable now.

2. **Smart-case vs hard ignore-case for the OFF state.**
   - Known: `-S` (smart-case) is many users' expectation; UI toggle is binary.
   - Recommendation: ship `-i` for OFF (predictable, matches the binary toggle); revisit smart-case as a later refinement.

3. **Tab rendering width.**
   - Recommendation: expand tabs to a fixed width (e.g. 4) before measuring/highlighting for deterministic cell math; document the choice.

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|------------|------------|-----------|---------|----------|
| ripgrep (`rg`) | All search (SRCH-*) | ✓ | 14.1.0 | none needed — Phase 1 preflight gate guarantees presence |
| Go toolchain | Build/test | ✓ (binary 1.22.2; go.mod 1.25.0 via GOTOOLCHAIN) | 1.22.2/1.25.x | GOTOOLCHAIN fetches go1.25.x as in Phase 1 |
| charm.land v2 + x/ansi + displaywidth | UI/highlight | ✓ | per go.mod/cache | none — all in module cache |

**Missing with no fallback:** none. **Missing with fallback:** none.

## Validation Architecture

> `workflow.nyquist_validation: true` — section included.

### Test Framework
| Property | Value |
|----------|-------|
| Framework | Go `testing` + `teatest/v2` (`github.com/charmbracelet/x/exp/teatest/v2`) |
| Config file | none — `go test` convention (Phase 1 established `app_test.go` w/ teatest/v2) |
| Quick run command | `go test ./internal/search/...` (pure units: args/decode/highlight) |
| Full suite command | `go test ./...` |

### Phase Requirements → Test Map
| Req ID | Behavior | Test Type | Automated Command | File Exists? |
|--------|----------|-----------|-------------------|-------------|
| SRCH-01 | argv builds correct rg args + `--` | unit | `go test ./internal/search -run TestBuildArgs` | ❌ Wave 0 |
| SRCH-02 | NDJSON streams incrementally; UI stays responsive | integration | `go test ./internal/app -run TestStreamingResults` (teatest) | ❌ Wave 0 |
| SRCH-03/04/05 | toggles change argv (`-s/-i`,`-w`,`-F`) | unit | `go test ./internal/search -run TestToggleFlags` | ❌ Wave 0 |
| SRCH-06 | counts derived from end/summary | unit | `go test ./internal/search -run TestDecode` | ❌ Wave 0 |
| SRCH-07/UI-01 | keyboard nav moves cursor, Enter selects | integration | `go test ./internal/app -run TestResultsNav` (teatest) | ❌ Wave 0 |
| SRCH-08/09 | include/exclude → `-g`/`-g '!'` | unit | `go test ./internal/search -run TestGlobs` | ❌ Wave 0 |
| P2-D05 | byte→rune highlight (accent/CJK/tab/trunc) | unit | `go test ./internal/search -run TestHighlight` | ❌ Wave 0 |
| P2-D03/SC-4 | 2000 cap + truncation banner, no OOM | unit/integration | `go test ./internal/app -run TestResultCap` | ❌ Wave 0 |
| P2-D13 | exit 1=no-match, exit 2=error surfaced | unit | `go test ./internal/search -run TestExitCodes` | ❌ Wave 0 |

### Sampling Rate
- **Per task commit:** `go test ./internal/search/...` (fast pure units) + `go vet ./...`
- **Per wave merge:** `go test ./...`
- **Phase gate:** full suite green before `/gsd:verify-work`

### Wave 0 Gaps
- [ ] `internal/search/args_test.go` — SRCH-01/03/04/05/08/09 (table-driven argv)
- [ ] `internal/search/message_test.go` — SRCH-06, decode all 5 msg types incl. bytes variant
- [ ] `internal/search/highlight_test.go` — P2-D05 byte→rune→cell (ASCII/héllo/CJK/tab/truncate)
- [ ] `internal/search/exit_test.go` — P2-D13 exit-code mapping
- [ ] `internal/app/*_test.go` — streaming, nav, cap (teatest/v2; extend existing harness)
- [ ] Test fixture tree under `testdata/` with known matches for integration
- No framework install needed — `testing` + `teatest/v2` already in go.mod.

## Security Domain

> `security_enforcement` not set to false → included. Threat surface is small (local subprocess, no network, no auth).

### Applicable ASVS Categories
| ASVS Category | Applies | Standard Control |
|---------------|---------|-----------------|
| V2 Authentication | no | local single-user TUI |
| V3 Session Mgmt | no | — |
| V4 Access Control | no | runs as the invoking user; rg honors FS perms |
| V5 Input Validation | yes | query/globs passed as `[]string` argv + `--` separator (no shell); never `sh -c` |
| V6 Cryptography | no | — |
| V12 Files/Resources | yes | rg restricted to workspace paths; respect `.gitignore`; bounded memory (cap + backpressure) |

### Known Threat Patterns for {Go subprocess + user input}
| Pattern | STRIDE | Standard Mitigation |
|---------|--------|---------------------|
| Command/flag injection via query or glob | Tampering/EoP | `exec.Command("rg", args...)` with `[]string`; `--` before pattern/paths; NEVER `sh -c` or string concat (CLAUDE.md) |
| Resource exhaustion (broad query, minified file) | DoS | 2,000 cap + cancel-on-cap; bounded channel backpressure; 16MB scanner ceiling (Q3/Q4) |
| Path traversal via include/exclude glob | Tampering | rg confines to the given search roots; globs filter within them; don't pass user input as a search ROOT without validation (Phase 4 owns folder add) |
| stderr/stdout confusion → parse errors | Tampering | separate stderr capture (Pitfall 5) |
| Zombie/leaked rg processes | DoS | `exec.CommandContext` cancel + always `cmd.Wait()` |

## Sources

### Primary (HIGH confidence)
- **Local rg 14.1.0 empirical output** — submatch byte offsets (multibyte `héllo`→start=3), `lines.bytes` base64 for non-UTF8, exit codes 0/1/2, `(`→stderr+exit2, `-M` ignored under `--json`.
- **docs.rs/grep-printer JSON** (`https://docs.rs/grep-printer/latest/grep_printer/struct.JSON.html`) — "offsets ... correspond to byte offsets into lines"; text/bytes(base64) Arbitrary Data encoding; message-type fields.
- **`rg --help`** (rg 14.1.0) — `-i/-s/-S/-w/-F/-g`; `-M/--max-columns` no effect under `--json`; `--json` implies `--stats`.
- **Local Go module cache** — `bubbles/v2@v2.1.0` (`list` Paginator/chrome, `spinner` API, `textinput` Focus/Blur), `lipgloss/v2@v2.0.4` (`StyleRunes` rune-index sig, `Width`), `bubbletea/v2@v2.0.7` (`Batch/Sequence/Tick/Every`), `x/ansi@v0.11.7` (`StringWidth/Truncate/TruncateWc/Cut`), `displaywidth@v0.11.0`.
- **go.mod / `go env GOMODCACHE`** — exact pinned versions; rg + go versions.

### Secondary (MEDIUM confidence)
- WebSearch (verified against bubbletea source): channel + `tea.Cmd` "read-one-re-issue" streaming idiom — https://github.com/charmbracelet/bubbletea/issues/25 ; https://deepwiki.com/charmbracelet/bubbletea/5.1-concurrency-and-goroutines

### Tertiary (LOW confidence)
- Batch-size/buffer-size constants (A1/A2) — engineering defaults, tune empirically.

## Metadata

**Confidence breakdown:**
- rg JSON semantics / offsets / exit codes: HIGH — empirical + official docs.
- Streaming/cancellation pattern: HIGH — bubbletea source + canonical idiom.
- Coalescing/cap constants: MEDIUM — sound design, tunable defaults.
- charm.land v2 APIs (list/spinner/textinput/StyleRunes/ansi): HIGH — read from local cache.
- Flag mapping: HIGH — `rg --help`.

**Research date:** 2026-06-21
**Valid until:** 2026-07-21 (stable; rg JSON format and charm v2 APIs are pinned/locked)
