# Pitfalls Research

**Domain:** Go + Bubble Tea TUI search/replace tool shelling out to ripgrep (streaming subprocess, multi-file destructive replace, Chroma highlighting, inline editing, theming, persistence)
**Researched:** 2026-06-19
**Confidence:** HIGH (Bubble Tea concurrency model, ripgrep JSON schema, atomic-write patterns, and BT v2 breaking changes all verified against official docs/source; some UX/theming items are MEDIUM)

---

## Critical Pitfalls

### Pitfall 1: Blocking the Bubble Tea event loop with synchronous ripgrep / file I/O

**What goes wrong:**
The UI freezes — keystrokes, scroll, and resize stop responding — while ripgrep runs or while a large file is read for the preview pane. On a big monorepo a search can take seconds; reading a multi-MB file synchronously stalls the whole TUI.

**Why it happens:**
Bubble Tea's `Update()` runs on a single-threaded event loop that processes one `Msg` at a time in strict serial order. Developers naturally call `exec.Command(...).Output()` or `os.ReadFile()` directly inside `Update()` because that's where the keypress arrives. Any blocking call there blocks every other message.

**How to avoid:**
- ALL I/O (ripgrep exec, file reads, file writes, Chroma highlighting, config save) must run inside a `tea.Cmd` (a function returning a `Msg`), never inline in `Update()`. Each `Cmd` runs in its own goroutine; only the returned `Msg` re-enters the loop.
- Keep `Update()` and `View()` pure and fast (microseconds). No syscalls, no regex compilation, no highlighting in `View()`.
- For streaming ripgrep output, do not use `.Output()` (which waits for completion). Stream `stdout` line-by-line and deliver incremental `Msg` batches (see Pitfall 2).
- Give every subprocess a `context.Context` with cancellation so a new search cancels the in-flight one.

**Warning signs:**
- The UI hitches when typing a query or opening a large file.
- Spinner doesn't animate during search (a sure sign the loop is blocked).
- `Update()` contains `exec.`, `os.Read`, `os.Write`, `regexp.Compile`, or Chroma calls.

**Phase to address:** Foundation / search-core phase (the streaming subprocess command is the architectural spine — get it right first).

---

### Pitfall 2: Mis-parsing `rg --json` and unbounded memory on huge result sets

**What goes wrong:**
Results are dropped, mis-positioned, or the process OOMs. Two distinct failure modes:
1. **Schema mistakes:** treating submatch `start`/`end` as file-absolute offsets, or assuming all text is UTF-8.
2. **Memory blowup:** buffering every match into a slice before rendering. A regex like `.` or a broad query across a large repo yields hundreds of thousands of matches; holding them all (plus highlighted strings) exhausts RAM.

**Why it happens:**
The `rg --json` schema is subtle and easy to misread. Verified facts:
- Output is a stream of newline-delimited JSON objects with `type`: `begin`, `match`, `context`, `end`, `summary`.
- In a `match` message, `absolute_offset` is the byte offset of the START OF `lines` from the beginning of the file. But each submatch's `start`/`end` are byte offsets **into the `lines` field**, NOT absolute file offsets. To get an absolute position you must add. Conflating these corrupts replace targeting.
- Paths and line content are NOT guaranteed UTF-8. ripgrep emits each data element as either `{"text": "..."}` (valid UTF-8) or `{"bytes": "<base64>"}` (invalid UTF-8). Code that only reads `.text` will silently skip binary-ish or non-UTF-8 lines and paths.
- Submatch offsets are byte offsets into `lines` AFTER base64 decoding when `bytes` is used.

**How to avoid:**
- Parse each JSON line as it streams (`bufio.Scanner` with an increased buffer, or `json.Decoder` over the pipe). Handle a `type` you don't recognize gracefully (forward-compat).
- Model BOTH `text` and `bytes` variants for every data element (path, lines, submatch.match). Decode base64 for `bytes`.
- Treat all offsets as **byte** offsets, not rune offsets. Never index Go strings by rune count when mapping back to file bytes.
- Cap in-memory results: stream into a virtualized list, render only the visible window, and stop/paginate after N matches (e.g., 10k) with a "results truncated — refine your query" banner. Consider passing ripgrep a `--max-count` per file or a global cap.
- Raise `bufio.Scanner`'s max token size — a single very long matched line can exceed the default 64KB and throw `bufio.Scanner: token too long`.

**Warning signs:**
- Replace lands on the wrong column / wrong character.
- Non-ASCII files show missing lines or garbled paths.
- Memory climbs linearly with match count; OOM on broad queries.
- `bufio.Scanner: token too long` errors on minified/long-line files.

**Phase to address:** Search-core phase (JSON parsing + virtualized result list together).

---

### Pitfall 3: ripgrep does NOT edit files — the replace engine is entirely yours

**What goes wrong:**
Developers assume `rg -r 'new' pattern` rewrites files. It does not. **`-r/--replace` only rewrites stdout; it never touches files.** A tool built on the assumption that ripgrep "does the replace" will preview correctly but apply nothing — or worse, the team bolts on a naive byte-splice that doesn't match ripgrep's replacement semantics, so preview and applied result diverge.

**Why it happens:**
ripgrep's author made a deliberate design choice: no ripgrep flag modifies files. The `--json` output WILL include a `replacement` field in each submatch when `-r` is given, which is useful for preview — but writing bytes to disk is the application's job.

**How to avoid:**
- Architect replace as: (a) run `rg --json -r <replacement>` to get matches + ripgrep-computed `replacement` text for the preview, then (b) apply edits yourself with an atomic write (Pitfall 4).
- To guarantee preview == applied, derive the applied bytes from the SAME data you previewed: use ripgrep's `replacement` field per submatch and its byte offsets, OR re-run the exact same regex with Go's `regexp` and confirm identical results. Do not preview with ripgrep semantics and apply with different (e.g., Go `regexp.ReplaceAll`) semantics — capture-group and Unicode rules differ.
- Decide and document the regex dialect. ripgrep uses Rust's `regex` crate (default) or PCRE2 (`-P`). Go's `regexp` is RE2. These differ (lookahead, backreferences). Pick ONE engine for both preview and apply. Simplest correct choice: let ripgrep compute replacements (it's already your search engine) and apply ripgrep's `replacement` bytes.

**Warning signs:**
- "Apply" reports success but files are unchanged.
- Diff preview text differs from what's on disk after apply.
- Capture-group replacements (`$1`) behave differently in preview vs apply.

**Phase to address:** Replace-engine phase (foundational architectural decision — gate the phase on a preview==apply equivalence test).

---

### Pitfall 4: Data loss in multi-file replace (partial writes, crash mid-batch, lost permissions)

**What goes wrong:**
A crash, panic, or kill mid-write leaves a file half-written (0-length or truncated). Writing in place (`O_TRUNC` then write) is the classic corruptor. Permissions/ownership get reset to 0644/current user, breaking executables and shared files. A multi-file batch that fails on file #50 of 100 leaves the repo in a mixed, inconsistent state with no clean rollback point.

**Why it happens:**
The "obvious" implementation opens the file for truncate-write and streams new content. Any interruption corrupts it. Developers also forget that `os.Create`/temp files default to 0600 and don't carry the original file's mode/ownership.

**How to avoid:**
- **Atomic write per file:** write to a temp file IN THE SAME DIRECTORY as the target (cross-filesystem rename is not atomic), `fsync` the temp file, then `os.Rename` over the original. On POSIX, rename is atomic; the fsync prevents a 0-length file after a crash.
- Use a vetted library rather than hand-rolling: `github.com/google/renameio` (handles fsync + same-dir temp) or `github.com/natefinch/atomic`.
- **Preserve metadata:** `os.Stat` the original first and `Chmod` the temp file to the original mode before rename; preserve ownership where possible.
- **Batch safety:** treat a multi-file replace as a transaction. Stage all writes, and if any fails, either roll back already-written files (from undo snapshots, Pitfall 6) or stop-and-report with a clear list of what was/wasn't applied. Never leave the user guessing.
- Skip/flag symlinks (don't follow into unexpected targets) and skip files that aren't regular files.

**Warning signs:**
- Files with mode 0644 after replace that were previously 0755.
- 0-length files after an interrupted run.
- No code path that handles "file 50 of 100 failed."

**Phase to address:** Replace-engine phase (atomic write + transactional batch are part of the same deliverable as the diff/apply flow).

---

### Pitfall 5: Encoding and line-ending corruption on write

**What goes wrong:**
A file that was Windows CRLF gets rewritten with LF (or mixed), producing a diff that touches every line in git. A UTF-16 or Latin-1 file gets mangled because it was decoded as UTF-8. A file with a BOM loses (or gains) the BOM. A file with no trailing newline gains one.

**Why it happens:**
ripgrep transparently handles many encodings on the SEARCH side (and reports text as UTF-8 in JSON), but the APPLY side reads/writes raw bytes. If you only splice the matched submatch bytes into the original raw file bytes (rather than re-encoding the whole file), you preserve encoding/line-endings for free — but if you reconstruct the file from ripgrep's UTF-8 `lines`, you corrupt non-UTF-8 files and normalize line endings.

**How to avoid:**
- **Splice, don't reconstruct.** Apply replacements as byte-level edits against the ORIGINAL file bytes using absolute byte offsets (absolute_offset + submatch start/end). This preserves CRLF/LF, BOM, encoding, and trailing-newline state automatically.
- If you must decode, detect encoding/BOM and re-encode identically on write. Detect and preserve the dominant line ending; don't normalize.
- Refuse (or clearly warn) on binary files — ripgrep skips them by default, but a user-typed glob could include one.

**Warning signs:**
- git diff shows whole-file changes (line-ending churn) after a one-word replace.
- Non-UTF-8 files become mojibake after replace.
- BOM appears/disappears; trailing newline added.

**Phase to address:** Replace-engine phase (byte-splice strategy is the safe default; bake it in from the start).

---

### Pitfall 6: TOCTOU — file changed on disk between preview and apply

**What goes wrong:**
User previews matches, gets distracted, edits the file in another editor (or a build regenerates it), then clicks Apply. The stored byte offsets now point at the wrong location and the replace corrupts the file or silently applies to the wrong text. Same risk if the user inline-edits the file in the preview pane and then applies a batch computed before the edit.

**Why it happens:**
Preview and apply are separated in time. Offsets/match data are a snapshot; the filesystem is mutable. This is a classic time-of-check-to-time-of-use bug, and it's a silent data-loss vector here.

**How to avoid:**
- Capture a fingerprint at preview time: file size + mtime, or a content hash of the affected region (or whole file). At apply time, re-stat/re-hash and ABORT that file's replace if it changed, reporting it to the user.
- Safest: re-run the search at apply time and only apply to matches that still exist with identical surrounding context; treat divergence as "skip + warn."
- Invalidate cached match offsets whenever the user inline-edits a file in the preview pane.

**Warning signs:**
- Replace works in calm testing but corrupts when files change concurrently.
- No mtime/hash check between preview and apply.
- Inline edits and batch replace share stale offset state.

**Phase to address:** Replace-engine phase; reinforce in inline-editing phase (shared offset invalidation).

---

### Pitfall 7: Undo that isn't actually correct or reversible

**What goes wrong:**
"Undo last replace batch" restores the wrong content: it re-applies a reverse regex (which can't reliably invert a replacement), or it only restores files that still exist, or it clobbers changes the user made AFTER the replace. Undo also commonly forgets line-endings/encoding (re-introducing Pitfall 5) or loses file permissions.

**Why it happens:**
Teams implement undo as "swap old<->new strings" rather than restoring exact prior bytes. Regex replacement is not generally invertible (many inputs map to the same output; `$1` capture loses information).

**How to avoid:**
- Undo = restore the EXACT pre-edit bytes. Before applying, snapshot the original file bytes (or a reverse-patch) of every file in the batch to an undo store (temp dir or config dir). Undo writes those bytes back via the same atomic-write path.
- Snapshot metadata (mode) too; restore it.
- On undo, apply the same TOCTOU guard (Pitfall 6): if the file changed since the replace, warn before overwriting the user's newer edits.
- Scope undo to "last batch" explicitly and define behavior for files deleted/moved since.
- Decide undo persistence: in-memory only (lost on quit) vs. on-disk (survives restart) — document it; users will expect undo to work for the session at minimum.

**Warning signs:**
- Undo reconstructs content via regex rather than restoring bytes.
- Undo silently overwrites post-replace edits.
- Undo loses permissions or line endings.

**Phase to address:** Replace-engine phase (undo snapshot is created at apply time — same deliverable).

---

### Pitfall 8: Bubble Tea v1 vs v2 API split (mouse + key API churn)

**What goes wrong:**
The project is built against tutorials/examples for Bubble Tea v1, but **v2.0.0 shipped 2026-02-23** with the first breaking changes in the framework's history. Mouse and key handling — both core to this tool — changed shape. Building on the wrong version (or mixing examples) causes rework and subtly broken mouse/key handling.

**Why it happens:**
Most blog posts and StackOverflow answers predate v2. The APIs central to this app changed:
- `tea.KeyMsg` → `tea.KeyPressMsg` (renamed fields); paste is now `tea.PasteMsg`/`PasteStartMsg`/`PasteEndMsg` instead of a `KeyMsg` paste flag.
- Mouse: `tea.MouseMsg` struct (with `X,Y,Button,Action`) became an interface; messages split into `tea.MouseClickMsg`, `tea.MouseReleaseMsg`, `tea.MouseWheelMsg`, `tea.MouseMotionMsg`. You match on the type and call `msg.Mouse()` for coordinates.
- `View()` returns a `tea.View` struct, not a `string`.
- Import path moved to vanity domain `charm.land/bubbletea/v2`.

**How to avoid:**
- **Decide v1 vs v2 up front and pin it in go.mod.** Recommendation: target v2 for a greenfield project (it's stable, faster, better mouse fidelity) and follow `UPGRADE_GUIDE_V2.md`. Confirm Bubbles/Lip Gloss/Glamour versions are v2-compatible before committing.
- Verify every example you copy against your chosen major version; don't mix.
- Centralize key and mouse handling so an API shift touches one module.

**Warning signs:**
- Compile errors referencing `KeyMsg`/`MouseMsg` fields that don't exist.
- Mouse clicks/scroll not registering after a dependency bump.
- Mixed import paths (`charmbracelet/bubbletea` and `charm.land/bubbletea/v2`).

**Phase to address:** Foundation phase (version selection is a day-1 decision; getting it wrong is expensive later).

---

## Technical Debt Patterns

| Shortcut | Immediate Benefit | Long-term Cost | When Acceptable |
|----------|-------------------|----------------|-----------------|
| Buffer all `rg` results into a slice before rendering | Simple to code | OOM / freeze on broad queries; can't show streaming | Never for the real search path; OK in a throwaway spike |
| Reconstruct files from ripgrep's UTF-8 `lines` on apply | Easy diff/apply | Corrupts encoding + line endings (Pitfall 5) | Never — splice raw bytes instead |
| In-place truncate-and-write on apply | One fewer file | Corruption on crash; data loss | Never — use atomic temp+rename |
| Regex-based undo (reverse substitution) | No snapshot storage | Incorrect/irreversible undo | Never — snapshot original bytes |
| Highlight (Chroma) the whole file eagerly in `View()` | Always-pretty preview | Blocks loop; slow on large files | Never in `View()`; do it in a Cmd, viewport-only |
| Only parse `.text` in rg JSON (ignore `bytes`) | Less code | Drops non-UTF-8 lines/paths silently | Only if you hard-restrict to UTF-8 and warn |
| Skip mtime/hash check between preview and apply | Faster apply | Silent corruption on concurrent edits | Never for multi-file destructive ops |
| Save config on every keystroke | "Always saved" | Config corruption races (see below) | Never — debounce + atomic write |

---

## Integration Gotchas

| Integration | Common Mistake | Correct Approach |
|-------------|----------------|------------------|
| ripgrep subprocess | Using `.Output()` (waits for full run) | Stream `stdout` via pipe + `bufio`/`json.Decoder`, deliver incremental Msgs |
| ripgrep `-r` replace | Assuming it edits files | It only rewrites stdout; YOU apply edits. Use its `replacement` field for preview |
| ripgrep JSON offsets | Treating submatch start/end as file-absolute | submatch offsets are into `lines`; add `absolute_offset` for file position; all BYTE offsets |
| ripgrep data elements | Reading only `text` | Handle `text` AND base64 `bytes` for path, lines, match |
| ripgrep capture syntax | Expecting Go/PCRE `$1` semantics | rg uses `$1`/`${name}`; `${1}a` needed to separate from following text; `$$` for literal `$` |
| ripgrep glob includes | Passing space-delimited VS Code globs verbatim | Split on space and emit one `-g`/`--glob` per pattern; exclude = `!pattern` |
| ripgrep not installed | Crash/blank screen at first search | Detect `rg` on PATH at startup; show install instructions; offer version check |
| ripgrep version drift | Assuming JSON schema/flags identical across versions | Pin a minimum version; `--json` stable but verify; degrade gracefully on old rg |
| Chroma lexer detection | Re-running slow auto-detect per render | Detect lexer once per file (by extension/content), cache it |
| Config file | Trusting hand-edited custom theme TOML/JSON | Validate + fall back to default theme on parse error; never crash on bad theme |

---

## Performance Traps

| Trap | Symptoms | Prevention | When It Breaks |
|------|----------|------------|----------------|
| Eager Chroma highlight of entire file | Lag opening big files; loop stall | Highlight only the viewport window (visible lines) in a Cmd; cache by line range | Files > ~5k lines or minified single-line files |
| Re-highlighting on every scroll tick | Janky scrolling | Cache highlighted lines; only highlight newly-visible ranges; debounce | Any fast scroll on a large file |
| Unbounded result list in memory | Memory climbs; OOM on `.`/broad regex | Virtualize list; cap matches (e.g., 10k) with truncation banner; `--max-count` | Broad query on large repo |
| `bufio.Scanner` default 64KB token limit | "token too long" on long lines | Increase buffer or use `json.Decoder` | Minified JS/CSS, lock files |
| Recompiling regex / rebuilding styles in `View()` | UI feels sluggish everywhere | Precompute styles once; keep `View()` pure | Always, subtly |
| Full re-render of large styled output each frame | High CPU, fan spins | Render only changed regions; rely on viewport component | Large preview + frequent updates |
| Not cancelling the previous search | Stale results, wasted CPU, races | `context` cancellation; supersede in-flight search on new query | Fast typing / incremental search |
| Highlighting before search results are even visible | Wasted work | Lazy-highlight on focus/open, not on match arrival | Many-result searches |

---

## Security Mistakes

| Mistake | Risk | Prevention |
|---------|------|------------|
| Building `rg` args by string concatenation | Shell/arg injection via query or glob | Use `exec.Command` with an explicit `[]string` args slice (no shell); never `sh -c` |
| Passing user query as a flag without `--` | A query starting with `-` is parsed as a flag | Insert `--` before positional args; pass query via stdin or after `--` |
| Following symlinks on replace | Writing outside intended dirs; escaping workspace | Don't follow symlinks when applying; resolve and confine to workspace roots |
| Trusting custom theme files | Malformed/huge files crash or hang parse | Validate schema, size-limit, sandbox parse, fall back to default on error |
| Writing undo snapshots to world-readable temp | Leaking file contents | Restrict snapshot dir perms (0700); store under user config/cache dir |
| Replacing files outside workspace via crafted glob | Editing unintended files | Confine apply targets to configured workspace folders; reject paths outside |

---

## UX Pitfalls

| Pitfall | User Impact | Better Approach |
|---------|-------------|-----------------|
| No streaming feedback during search | Feels frozen/broken on big repos | Stream matches in as they arrive; live count + spinner |
| Destructive apply without clear count | User nukes more than expected | Show "N matches in M files" + per-file preview before confirm; require explicit confirm |
| Theme with poor contrast (Miami-1984 neon on dark) | Hot pink/cyan on dark can fail WCAG contrast; unreadable | Test contrast ratios; ensure selection/match highlight remains legible; offer accessible fallback |
| Match highlight color collides with syntax colors | Can't see what matched | Use a distinct, theme-aware match highlight (e.g., reverse/underline) that survives over syntax colors |
| Mouse mode disables native terminal text selection | Users can't copy text with the mouse | Document it; provide a copy keybinding or a toggle to disable mouse capture |
| Inline-edit then apply without re-sync | Confusing/corrupting (Pitfall 6) | Invalidate match cache on edit; re-search or warn |
| No "ripgrep missing" guidance | Blank/cryptic failure | Friendly startup check with OS-specific install hint |
| Globs that don't match VS Code behavior | Users' muscle memory fails | Map space-delimited include/exclude to `-g`/`!` faithfully; document differences |
| Lost scroll position / focus after results refresh | Disorienting | Preserve selection and scroll offset across incremental updates where sane |

---

## Lip Gloss / rendering specific gotchas

| Gotcha | What breaks | Prevention |
|--------|-------------|------------|
| Measuring string length with `len()` or rune count for layout | Wide chars (CJK, emoji) and ANSI codes break box/column widths; misaligned UI | Use ANSI- and width-aware helpers (`lipgloss.Width`, `charmbracelet/x/ansi` `StringWidth`, `Truncate`, `Wrap`) that count display cells and respect graphemes |
| Truncating mid-grapheme or mid-ANSI sequence | Garbled output, broken color bleed | Use ansi-aware `Truncate`/`Cut` that won't split escape codes; truncate on grapheme boundaries |
| CJK "ambiguous width" / zero-width joiner emoji | Cell-count disagreement with the terminal → drift | Be aware terminals disagree on ambiguous-width; test in target terminals; keep critical layout to known-width chars |
| Tabs in previewed source | Inconsistent column rendering across terminals | Lip Gloss converts tabs to spaces at render; ensure your preview path normalizes tabs consistently |
| Color bleed when slicing styled strings | Trailing styles leak into next region | Reset styles per cell/line; let Lip Gloss render whole styled blocks rather than concatenating raw ANSI |

---

## "Looks Done But Isn't" Checklist

- [ ] **Search:** Works on a 5-file test dir — but did you test a 100k-match broad query (`.`) for memory/streaming? Verify the truncation banner and that the UI stays responsive.
- [ ] **rg JSON parsing:** Handles UTF-8 files — but did you test a non-UTF-8 / Latin-1 / file with a path containing invalid UTF-8 (`bytes` branch)? And a minified file with a >64KB line?
- [ ] **Replace preview:** Looks right — but does the APPLIED file byte-for-byte match the preview, including capture groups? Add a preview==apply equivalence test.
- [ ] **Multi-file apply:** Succeeds happy-path — but what happens if file #50 fails mid-batch? Is there rollback or a clear partial-failure report?
- [ ] **Atomic write:** Writes the file — but does it survive a kill mid-write (no 0-length file), and does it preserve mode 0755 and line endings (CRLF)?
- [ ] **TOCTOU:** Apply works — but did you test editing the file externally between preview and apply? It must detect and skip/warn.
- [ ] **Undo:** Restores content — but does it restore EXACT original bytes (encoding + line endings + perms), and refuse to clobber newer edits?
- [ ] **Mouse:** Clicks focus panes — but tested across terminals (alacritty, kitty, iTerm2, Windows Terminal) and confirmed scroll wheel works and text-selection tradeoff is documented?
- [ ] **Highlighting:** Pretty on small files — but tested a 10k-line file and a single-line minified file without freezing the loop?
- [ ] **Theme:** Miami-1984 looks cool — but is match-highlight legible over every syntax color, and does a broken custom theme fall back instead of crashing?
- [ ] **Config auto-save:** Saves — but tested rapid changes / concurrent workspaces don't corrupt the file (atomic write + debounce)?
- [ ] **ripgrep missing:** App starts — but with `rg` not on PATH, do you get a friendly message instead of a silent blank search?

---

## Recovery Strategies

| Pitfall | Recovery Cost | Recovery Steps |
|---------|---------------|----------------|
| Blocking event loop | MEDIUM | Move offending call into a `tea.Cmd`; thread a cancellation context. Localized refactor if I/O was centralized |
| Buffered/OOM results | MEDIUM | Add streaming + virtualized list + match cap retroactively; may require result-model rework |
| rg JSON offset bug | LOW-MEDIUM | Fix offset math (lines-relative vs absolute, byte vs rune); add equivalence tests |
| Non-atomic write corrupted files | HIGH (data already lost) | Restore from git/undo snapshots if available; switch to renameio; add post-mortem tests |
| Encoding/line-ending churn | LOW (if caught pre-release) | Switch to byte-splice strategy; revert normalized files via VCS |
| TOCTOU corruption | HIGH (silent data loss) | Add mtime/hash guard; restore from backups; this is why undo snapshots matter |
| Wrong Bubble Tea major version | MEDIUM | Follow UPGRADE_GUIDE_V2; centralized key/mouse handling limits blast radius |
| Config corruption | LOW | Atomic write + schema validation + backup-on-write; restore last good config |

---

## Pitfall-to-Phase Mapping

| Pitfall | Prevention Phase | Verification |
|---------|------------------|--------------|
| Blocking event loop (1) | Foundation | Spinner animates + UI responds during a multi-second search |
| Bubble Tea v1/v2 choice (8) | Foundation | go.mod pins one major; all examples match; mouse+key work |
| ripgrep-not-installed handling | Foundation | Startup check shows install hint when `rg` absent |
| rg JSON parse + memory (2) | Search-core | Broad-query stress test: responsive, bounded memory, truncation banner; non-UTF-8 + long-line tests pass |
| Glob/arg construction + injection (security) | Search-core | Args via `[]string`; `--` separator; query starting with `-` is safe |
| ripgrep-doesn't-edit-files (3) | Replace-engine | Apply actually changes files; preview==apply equivalence test |
| Atomic write + batch transaction (4) | Replace-engine | Kill-mid-write test (no 0-length); perms preserved; partial-failure handled |
| Encoding/line-ending preservation (5) | Replace-engine | CRLF file + non-UTF-8 file: one-word replace = minimal git diff |
| TOCTOU preview/apply (6) | Replace-engine | External edit between preview and apply is detected/skipped |
| Correct undo (7) | Replace-engine | Undo restores exact bytes + perms + line endings; refuses to clobber newer edits |
| Chroma performance (perf) | Preview/highlight | 10k-line + minified file open without loop stall; viewport-only highlight |
| Lip Gloss width/ANSI/unicode | Preview/highlight + layout | CJK/emoji/ANSI content renders without layout drift; ansi-aware width/truncate used |
| Mouse cross-terminal quirks | Interaction phase | Click-focus + scroll verified on 3+ terminals; selection tradeoff documented |
| Theme contrast + match legibility (UX) | Theming phase | Contrast checked; match highlight legible over all syntax colors; bad theme falls back |
| Config corruption on auto-save | Persistence phase | Rapid-change + concurrent-workspace test: atomic write + debounce, no corruption |

---

## Sources

- Bubble Tea concurrency / event loop model — DeepWiki "Concurrency and Goroutines": https://deepwiki.com/charmbracelet/bubbletea/5.1-concurrency-and-goroutines (HIGH)
- Bubble Tea v2.0.0 release + breaking changes (mouse/key APIs, View struct, vanity import) — https://github.com/charmbracelet/bubbletea/releases/tag/v2.0.0 and UPGRADE_GUIDE_V2.md: https://github.com/charmbracelet/bubbletea/blob/main/UPGRADE_GUIDE_V2.md (HIGH)
- Bubble Tea mouse modes (WithMouseCellMotion, SGR vs X10, text-selection tradeoff) — pkg.go.dev tea + issue #162: https://github.com/charmbracelet/bubbletea/issues/162 (HIGH/MEDIUM)
- ripgrep JSON schema (begin/match/end/summary, absolute_offset, submatch offsets into `lines`, text vs base64 bytes) — grep-printer JSON docs: https://docs.rs/grep-printer/latest/grep_printer/struct.JSON.html (HIGH)
- ripgrep `-r` rewrites stdout only, never files — BurntSushi/ripgrep discussion #2568 and ripgrep FAQ: https://github.com/BurntSushi/ripgrep/discussions/2568 , https://ripgrep.dev/docs/faq/ (HIGH)
- ripgrep replacement/capture-group semantics (`$1`, `${name}`, `${1}a`, `$$`) — ripgrep User Guide replacements + issue #2201: https://iepathos.github.io/ripgrep/replacements/ , https://github.com/BurntSushi/ripgrep/issues/2201 (HIGH)
- Atomic file writes in Go (same-dir temp + fsync + rename; Windows non-atomic; perms default 0600) — google/renameio, natefinch/atomic, Stapelberg: https://pkg.go.dev/github.com/google/renameio , https://github.com/natefinch/atomic , https://michael.stapelberg.ch/posts/2017-01-28-golang_atomically_writing/ (HIGH)
- Lip Gloss / ansi width + grapheme truncation — charmbracelet/x/ansi pkg docs + lipgloss README: https://pkg.go.dev/github.com/charmbracelet/x/ansi , https://github.com/charmbracelet/lipgloss (HIGH/MEDIUM)
- Chroma tokenization performance (lexer detect slow, cache lexer) — go-gitea highlight.go + chroma repo: https://github.com/go-gitea/gitea/blob/main/modules/highlight/highlight.go , https://github.com/alecthomas/chroma (MEDIUM)
- East Asian / ambiguous width (terminal disagreement) — UAX #11: http://www.unicode.org/reports/tr11/tr11-13.html ; kitty CJK ambiguous-width issue #6560 (MEDIUM)

---
*Pitfalls research for: Go + Bubble Tea TUI search/replace tool (ripgrep-backed)*
*Researched: 2026-06-19*
