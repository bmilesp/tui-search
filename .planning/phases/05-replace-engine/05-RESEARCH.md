# Phase 5: Replace Engine - Research

**Researched:** 2026-06-25
**Domain:** Safe multi-file find & replace in a Go/Bubble Tea TUI — byte-splice replacement derivation, diff preview, atomic write with metadata preservation, TOCTOU guard, in-memory snapshot undo.
**Confidence:** HIGH (stack is pinned and all packages already present; the load-bearing technical questions were verified empirically against the live `rg`/`go-udiff`/`renameio`/`regexp` in this environment).

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions

- **D-01:** Replacement string lives in a **replace input field under the existing search bar** (VS Code style), toggled open with a key. Extends `internal/panes/searchbar.go` (not a separate prompt).
- **D-02:** Diff preview **recomputes live as the user types**, **debounced ~250ms** (mirror the existing keystroke/search/autosave debounce). No explicit "preview" keypress.
- **D-03:** A single **replace-all key** gathers all toggled-in matches and opens the **mandatory confirm dialog** (RPL-05) before any write. One commit point — not per-file apply. Confirm dialog reuses the Phase 4 modal overlay pattern.
- **D-04:** Regex toggle ON → **capture-group substitution** (`$1`, `${name}`). Regex OFF → **literal** replacement (literal `$` stays `$`).
- **D-05:** When the search pattern uses a feature the **Go replace engine cannot compile**, **replace is blocked with a clear message** while **search still works**. Never silently produce a match set differing from the preview.
- **D-06:** Match spans **and** the expanded replacement are **computed once in Go against the file bytes**, and that **same computed result drives both the diff preview and the on-disk write** — guaranteeing **preview == apply**. Do NOT mix ripgrep-reported offsets with Go-expanded replacements.
- **D-07:** Diff lives **inline in the results list**. Each matching line: **full line, unchanged code muted/dimmed**, matched span as **found-text immediately followed by replacement-text with NO space**; highlight colors (old=red, new=green, themed) distinguish them.
- **D-08:** Each file group is **collapsible**; files **expanded by default**.
- **D-09:** **Exclude is a separate affordance from collapse.** User can exclude an **individual match** or a **whole file**; excluded lines stay **visible but struck/dimmed**. Default: **all matches included (opt-out)**.
- **D-10:** During replace mode the **right-hand preview pane shows the selected file in context**, centered on the match with the replacement highlighted (reuse Phase 3 preview/viewport + center-on-match).
- **D-11:** **TOCTOU guard** — capture each file's identity (content hash and/or mtime+size) at search/match time; re-check at apply time. If changed on disk, **skip only that file**, apply the rest, **clearly report which were skipped**.
- **D-12:** **Undo store = in-memory snapshot** (`path → original bytes`); undo restores via the same atomic write path. Session-scoped (lost on quit) — durable journal is RPL-09 (v2).
- **D-13:** **Undo window** — single level (last applied batch). Stays available through navigation and new searches; **replaced when the next batch is applied**; cleared on quit.
- **D-14:** **Binary / non-UTF8 files** in the match set are **skipped with a notice** and auto-excluded. For text files replaced, **encoding and line endings are preserved** (detect per-file EOL LF/CRLF and encoding, round-trip them).

### Claude's Discretion

- Exact debounce interval for live diff (D-02) and the `renameio/v2` atomic-write plumbing.
- Keybindings: open/close replace field, replace-all trigger, exclude match/file, collapse/expand — all themed via injected `Styles` (no raw colors, Phase 1 SC-5).
- Exact theme roles for old (red) / new (green) highlight + muted-context color — derived from active Miami-1984 theme, never hardcoded.
- TOCTOU identity mechanism (content hash vs mtime+size vs both) (D-11).
- Confirm-dialog content/wording — reuse Phase 4 modal overlay.
- Status/notice surface for skipped files — reuse existing `statusMsg`/status-line surface from Phase 4.
- How the diff is computed structurally — `aymanbagabas/go-udiff` is available; the inline per-line render (D-07) may not need full unified-diff output since match spans are already known from D-06. Planner/researcher decide whether go-udiff is used for the render or only the match-span splice is needed. **(This research recommends a specific split — see Architecture Patterns.)**

### Deferred Ideas (OUT OF SCOPE)

- **RPL-08** preserve-case replace (v2).
- **RPL-09** durable on-disk undo journal that survives restarts (v2). This phase's undo is in-memory, session-scoped.
- **PRV-03** inline editing of the previewed file (Phase 6).
- **UI-02** mouse click/scroll (Phase 6).
- Multi-level undo / redo — only the single last batch is undoable (RPL-06).
- Per-file or re-confirm-on-conflict apply — not pursued; TOCTOU is skip-and-report (D-11), apply is a single replace-all commit (D-03).
</user_constraints>

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| RPL-01 | Find & replace within a single file | Same byte-splice engine as multi-file, scoped to one path. `regexp` re-run + `udiff.ApplyBytes`. |
| RPL-02 | Find & replace across multiple files | Per-file independent splice + per-file atomic write; batch is the unit of confirm/undo. |
| RPL-03 | Diff preview of all pending replacements before applying | `[]udiff.Edit` per file → inline render (D-07) + confirm-modal counts. Preview is derived from the **same** edits that will be written (D-06). |
| RPL-04 | Toggle individual matches/files in/out of batch | Per-match `included bool` on the match row; per-file toggle flips all its matches. Excluded matches are dropped from the `[]Edit` set before apply. |
| RPL-05 | Must confirm before any write | Replace-all key → Phase 4 modal overlay capture (`modalOpen`/`handleModalKey`) → apply `tea.Cmd` only on Enter. |
| RPL-06 | Undo last applied batch, restore original contents | In-memory `path → []byte` snapshot taken immediately before write; undo re-writes snapshots through the same atomic path. |
| RPL-07 | Atomic writes preserving encoding + line endings | `renameio.WriteFile(..., WithExistingPermissions())` per file; per-file EOL/encoding detected and round-tripped; binary skipped (D-14). |
</phase_requirements>

## Summary

The entire phase rests on **one safety invariant (D-06): the bytes shown in the preview and the bytes written to disk must come from the same computation.** Research confirms the cleanest way to guarantee this with the pinned stack is to model every replacement as a `udiff.Edit{Start, End int, New string}` (byte offsets into the original file bytes), and to drive **both** the diff render **and** the on-disk write from that single `[]Edit` slice via `udiff.ApplyBytes`. The match spans come from re-running the search pattern in Go against the file bytes; the `New` field is the Go-expanded replacement.

A decisive empirical finding shapes the architecture: **`rg --json -r REPLACEMENT` does NOT put the replacement into the JSON output.** The `-r` flag only affects ripgrep's human/plain text formatter — the JSON `submatches` are byte-identical with and without `-r`, and with a capture-group pattern they report only the **whole-match span**, never the capture-group boundaries or the expanded result. Therefore ripgrep cannot be used to compute replacements for the preview; it can only be used (as today) to *locate* candidate files/lines. The replacement expansion **must** happen in Go using `regexp.Regexp.Expand` + `FindAllSubmatchIndex`. This validates D-06 exactly and is the single most important constraint for the planner.

The second finding narrows D-05: ripgrep 14.1's **default** engine is the Rust `regex` crate, which — like Go's RE2 — rejects lookahead/backreferences. So for the default engine, "a pattern rg accepts but Go cannot compile" is rare. The real divergence surface is (a) ripgrep invoked with `--pcre2`/`-P` (not used by this project's search args today), and (b) subtle syntax/escape differences. The robust D-05 implementation is simply: **try to `regexp.Compile` the pattern in Go; if it errors, block replace with the D-05 message and leave search working.** No attempt to emulate Rust regex semantics is needed.

**Primary recommendation:** Build a pure `internal/replace` package whose core is `DeriveEdits(fileBytes []byte, opts) ([]udiff.Edit, error)` using `regexp` + `Expand`. Render the inline diff (D-07) directly from the original line bytes + the per-line edit spans (no unified diff needed for the inline render). Use `udiff.ToUnified`/`udiff.Edit.String()` only if a fuller diff view is ever wanted (it is not required this phase). Apply with `udiff.ApplyBytes(orig, edits)` then `renameio.WriteFile(path, result, mode, renameio.WithExistingPermissions())`. Snapshot original bytes into a `map[string][]byte` immediately before the write loop. TOCTOU-guard with content hash (recommended over mtime — see Pitfalls).

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| Locate candidate files/lines | Search engine (`rg --json`, existing) | — | ripgrep already streams matches; replace operates on the existing match set (CONTEXT code_context). Do NOT re-walk in Go. |
| Compile/validate replace pattern (D-05) | Pure logic (`internal/replace`) | App (surface block msg) | Go `regexp.Compile` is the authority for replace-ability; block at the engine, message at the app. |
| Derive match spans + expanded replacement (D-06) | Pure logic (`internal/replace`) | — | Must be Go-side (rg JSON lacks replacements/capture spans). Pure → table-testable, mirrors `search.BuildArgs`/`HighlightLine` discipline. |
| Compute diff edits (`[]udiff.Edit`) | Pure logic (`internal/replace`) | — | One edit set feeds preview AND apply (D-06 preview==apply). |
| Inline diff render (D-07) | Pane (`internal/panes/results.go`) | Theme (`Styles`) | Results pane already owns grouped rows; diff render reuses its row model + injected styles. |
| Confirm dialog (D-03/RPL-05) | App (`internal/app`) | Pane (modal view) | Capture FSM lives in app (`handleModalKey`); reuses Phase 4 folders-modal precedent. |
| Atomic write + metadata preserve (RPL-07) | Pure-ish I/O (`internal/replace` apply fn) | — | `renameio` + EOL/encoding round-trip; runs inside a `tea.Cmd`, never in `Update`. |
| TOCTOU re-check (D-11) | I/O (`internal/replace` apply fn) | App (report skipped) | Identity captured at search time, re-checked at apply time inside the apply Cmd. |
| Undo snapshot + restore (D-12) | App state (`map[string][]byte`) | `internal/replace` (restore writer) | Snapshot is session state owned by the root model; restore reuses the atomic write path. |
| Status notices (skipped/blocked/applied) | App (`statusMsg`) | Theme (`ModalError`/`AccentCyan`) | Reuse the Phase 4 status-line surface verbatim. |

## Standard Stack

### Core

| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| `github.com/aymanbagabas/go-udiff` | v0.4.1 (already in go.mod, indirect → promote to direct) | `Edit{Start,End,New}` byte-splice model; `ApplyBytes(src, edits)`; optional `ToUnified`/`Lines` | CLAUDE.md-pinned. `Edit` is *exactly* the byte-splice primitive D-06 needs; `ApplyBytes` is the preview==apply apply primitive. [VERIFIED: `go doc` in this session] |
| `github.com/google/renameio/v2` | v2.0.2 (already direct dep, Phase 4) | Atomic temp-then-rename write; `WithExistingPermissions()` preserves mode (RPL-07) | CLAUDE.md-pinned; Phase 4 already established the atomic-write path in `internal/workspace/store.go`. `WithExistingPermissions` verified present. [VERIFIED: `go doc` in this session] |
| `regexp` (stdlib) | Go 1.25 | `Compile`, `FindAllSubmatchIndex`, `Expand` — D-04 capture-group substitution, D-05 compile-gate, D-06 Go-side span derivation | Go RE2; `Expand` implements `$1`/`${name}` with `$$` as literal-`$` escape — the exact VS Code-style replace semantics D-04 specifies. [VERIFIED: `go doc regexp.Regexp.Expand`] |
| `crypto/sha256` (stdlib) | Go 1.25 | TOCTOU content-hash identity (D-11) | Hashing the bytes already read at search/apply time is cheaper and more correct than mtime (see Pitfall 4). |
| `rg --json` (existing) | ripgrep 14.1.0 | **Locating** candidate files/lines only (NOT computing replacements) | Reuses the Phase 2 match stream; the match set is the replace input (CONTEXT). [VERIFIED: `rg --version`] |

### Supporting

| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| `charm.land/bubbles/v2/textinput` | v2.1.0 (in use) | The replace input field (D-01) | Mirror the existing searchbar query/include/exclude fields exactly. |
| `charm.land/lipgloss/v2` | v2.0.4 (in use) | Inline diff span styling (D-07), strikethrough for excluded (D-09), confirm-modal `Place` | Reuse `StyleRunes`/per-span splice already used in `search.HighlightLine`. |
| `unicode/utf8`, `bytes` (stdlib) | — | Binary/non-UTF8 detection (D-14), EOL detection | Reuse the Phase 3 precedent: `!utf8.Valid(b) || bytes.IndexByte(b,0)>=0` → skip (see `internal/preview/load.go:112`). |

### Alternatives Considered

| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Go `regexp.Expand` for replacement | `rg --json -r` replacement in JSON | **Not possible** — rg JSON omits replacements entirely (verified). Hard blocker; do not attempt. |
| `udiff.Edit` byte-splice | Hand-rolled string concatenation per match | go-udiff's `Edit`+`ApplyBytes` already handles overlapping/sorted-edit correctness; hand-rolling reintroduces off-by-one and overlap bugs (CLAUDE.md "don't hand-roll"). |
| `udiff.ApplyBytes` to produce final bytes | Splice spans manually in the apply path | Using `ApplyBytes` for BOTH a dry-run (preview content) and the real write is the literal mechanism that makes preview==apply provable. |
| content-hash TOCTOU | mtime+size only | mtime has 1s granularity on some FS and can be identical after a same-second edit; size misses same-length edits. Hash is exact. mtime+size is an acceptable *fast pre-filter* before hashing. |
| in-memory `map[string][]byte` undo | temp backup files | D-12 locks in-memory for this phase; temp files are the RPL-09 (v2) stepping stone, out of scope. |

**Installation:** No new modules. `go-udiff` is already an indirect dependency (v0.4.1); importing it directly in `internal/replace` promotes it to a direct require on the next `go mod tidy`. `renameio/v2` is already direct.

```bash
# Nothing to install. After adding the import:
GO111MODULE=on GOTOOLCHAIN=auto go mod tidy   # promotes go-udiff to direct
```

**Version verification:** [VERIFIED: `go list -m` in this session] — `go-udiff v0.4.1`, `renameio/v2 v2.0.2`, `ripgrep 14.1.0`, Go toolchain `go 1.25.0` (per go.mod). Note: `go mod tidy` may strip a require with no importer — Phase 3 hit this exact issue (STATE.md 03-00); add the import in the same task that runs tidy, or `go get` it explicitly first.

## Package Legitimacy Audit

> All packages this phase uses are **already vetted dependencies** in the committed `go.sum` (added and legitimacy-audited in Phases 1–4). No new third-party package is introduced. slopcheck targets npm/PyPI/crates, not Go modules; the relevant Go-ecosystem gate (already passed in prior phases) is "present in committed go.sum + CLAUDE.md-pinned + sourced from official charm.land/known-maintainer repos."

| Package | Registry | Age | Source Repo | Disposition |
|---------|----------|-----|-------------|-------------|
| `github.com/aymanbagabas/go-udiff` | Go modules (proxy) | mature (v0.4.1) | github.com/aymanbagabas/go-udiff (gopls Myers diff fork) | Approved — already in go.sum, CLAUDE.md-pinned |
| `github.com/google/renameio/v2` | Go modules | mature (Google-maintained) | github.com/google/renameio | Approved — already direct dep since Phase 4 |
| `regexp`, `crypto/sha256`, `unicode/utf8`, `bytes` | Go stdlib | — | golang.org | Approved — stdlib |

**Packages removed due to slopcheck [SLOP] verdict:** none
**Packages flagged as suspicious [SUS]:** none

## Architecture Patterns

### System Architecture Diagram

```
                    ┌──────────────────────────────────────────────────────────┐
 replace field      │  searchbar pane (D-01): query + replace textinput,        │
 keystroke ─────────▶  regex toggle. Emits (query, replacement, regexOn).        │
                    └───────────────────────────┬──────────────────────────────┘
                                                │ debounced 250ms (D-02), epoch-guarded
                                                ▼
                    ┌──────────────────────────────────────────────────────────┐
   existing rg      │  app: DeriveBatch tea.Cmd  (OFF Update loop)              │
   match set  ──────▶  for each file in match set:                              │
   (paths)          │    read bytes ── binary? ─yes─▶ skip + D-14 notice         │
                    │      │ no                                                  │
                    │      ▼                                                     │
                    │   internal/replace.DeriveEdits(bytes, pattern, repl, opts) │
                    │      ├─ Compile fails (D-05) ─▶ block replace, search OK    │
                    │      ├─ regexp.FindAllSubmatchIndex → match spans          │
                    │      └─ Expand($1/${name} or literal) → []udiff.Edit       │
                    └───────────────────────────┬──────────────────────────────┘
                                                │ ReplaceBatchMsg{ perFile []FileEdits }
                                                ▼
        ┌───────────────────────────┬───────────────────────────────┐
        ▼                           ▼                                ▼
 ┌──────────────┐        ┌────────────────────┐         ┌────────────────────────┐
 │ results pane │        │ preview pane (D-10) │         │ undo/TOCTOU identity:  │
 │ INLINE diff  │        │ selected file in    │         │ hash captured per file │
 │ (D-07/08/09) │        │ context, repl hi-lit│         │ at derive time         │
 │ per-match    │        └────────────────────┘         └────────────────────────┘
 │ include flag │
 └──────┬───────┘
        │ replace-all key (D-03)
        ▼
 ┌──────────────────────────────────────────────────────────────────────────────┐
 │  CONFIRM MODAL (RPL-05): "Replace N matches in M files?" + skipped/binary list │
 │  captures all keys except ctrl+c/esc (Phase 4 modal precedent)                 │
 └───────────────────────────┬──────────────────────────────────────────────────┘
                             │ Enter
                             ▼
 ┌──────────────────────────────────────────────────────────────────────────────┐
 │  ApplyBatch tea.Cmd (OFF Update loop):                                         │
 │   for each included file:                                                      │
 │     re-read bytes → hash → CHANGED since derive? ─yes─▶ skip + report (D-11)   │
 │       │ no                                                                     │
 │       ├─ snapshot orig bytes → undoStore[path] (D-12)                          │
 │       ├─ result = udiff.ApplyBytes(orig, edits)   ← SAME edits as preview (D-06)│
 │       └─ renameio.WriteFile(path, result, mode, WithExistingPermissions())     │
 │  → ReplaceDoneMsg{ ok, skippedTOCTOU, skippedBinary, errors }                  │
 └───────────────────────────┬──────────────────────────────────────────────────┘
                             ▼
                    statusMsg: "replaced N in M · u to undo"
                             │  u (D-13)
                             ▼
                    UndoBatch tea.Cmd: rewrite undoStore snapshots atomically
```

### Recommended Project Structure

```
internal/
├── replace/                 # NEW — pure replace engine (mirrors internal/search)
│   ├── derive.go            # DeriveEdits: regexp compile-gate (D-05), span find,
│   │                        #   Expand (D-04 literal vs capture), []udiff.Edit (D-06)
│   ├── derive_test.go       # table tests: literal/$1/${name}/$$/no-match/RE2-reject
│   ├── apply.go             # ApplyFile: TOCTOU hash recheck (D-11), ApplyBytes,
│   │                        #   EOL/encoding preserve (D-14), renameio atomic (RPL-07)
│   ├── apply_test.go        # CRLF roundtrip, perms preserve, TOCTOU skip, atomicity
│   ├── identity.go          # content-hash (sha256) identity for TOCTOU (D-11)
│   └── message.go           # ReplaceBatchMsg / ReplaceDoneMsg / FileEdits typed contract
├── panes/
│   ├── searchbar.go         # EXTEND — add replace textinput + Replacement()/ReplaceOpen()
│   └── results.go           # EXTEND — inline diff render (D-07), per-match include flag
│                            #   (D-09), reuse collapse (D-08 already exists)
└── app/
    └── app.go               # WIRE — replace-mode state, derive Cmd (debounced), confirm
                             #   modal, apply Cmd, undo store + Cmd, status notices
```

### Pattern 1: Edits-as-single-source-of-truth (D-06 preview==apply)

**What:** Derive a `[]udiff.Edit` once per file; use it for the inline render, the confirm-modal counts, AND the write. The write is literally `udiff.ApplyBytes(orig, edits)`.

**When to use:** Always — this is the load-bearing safety pattern of the phase.

```go
// Source: github.com/aymanbagabas/go-udiff (verified go doc this session)
//   type Edit struct{ Start, End int; New string }  // byte offsets into orig
//   func ApplyBytes(src []byte, edits []Edit) ([]byte, error)

// derive.go — ONE function produces the edits that drive BOTH preview and apply.
func DeriveEdits(orig []byte, re *regexp.Regexp, repl []byte, literal bool) ([]udiff.Edit, error) {
    var edits []udiff.Edit
    for _, loc := range re.FindAllSubmatchIndex(orig, -1) {
        start, end := loc[0], loc[1] // whole-match byte span
        var newText []byte
        if literal {
            newText = repl // literal: no $ expansion (D-04 "$ stays $")
        } else {
            // Expand implements $1 / ${name}; $$ is a literal $ (D-04). loc must
            // come from FindAllSubmatchIndex so capture indices resolve.
            newText = re.Expand(nil, repl, orig, loc)
        }
        edits = append(edits, udiff.Edit{Start: start, End: end, New: string(newText)})
    }
    return edits, nil
}

// apply.go — preview and apply call the SAME ApplyBytes with the SAME edits.
result, err := udiff.ApplyBytes(orig, edits) // identical bytes in preview dry-run and write
```

**Critical:** In literal mode (regex OFF) you still build a `*regexp.Regexp` to find spans (use `regexp.QuoteMeta(query)` so the query is matched literally) BUT you must NOT call `Expand` — pass the replacement bytes verbatim so a literal `$` is preserved (D-04). Conversely in regex mode use `Expand` and document that `$$` is the literal-`$` escape.

### Pattern 2: Inline per-line diff WITHOUT a unified diff (D-07)

**What:** The inline render does not need `udiff.ToUnified`. You already have, per match line: the original line bytes and the match span(s) within that line. Render = muted full line, with `[old-span styled DiffOld][new-span styled DiffNew]` spliced adjacent at the match offset (zero gap, D-07).

**When to use:** For the results-list inline diff (D-07). This mirrors the existing `search.HighlightLine` byte→rune→cell splice in `internal/search/highlight.go` — reuse that machinery, painting old in `DiffOld` and inserting the new text in `DiffNew` immediately after.

```go
// Conceptual: reuse the byte→rune→cell discipline from search.HighlightLine.
// For a line with match span [s,e):
//   muted(line[:s]) + diffOld(line[s:e]) + diffNew(replacementForThisMatch) + muted(line[e:])
// Multiple matches on one line: walk left-to-right, emit muted gap, old, new per span.
```

go-udiff IS still worth using for the **apply** (`ApplyBytes`) because it correctly handles sorting and non-overlapping edit application; just don't reach for `ToUnified` for the inline render.

### Pattern 3: TOCTOU via content hash captured at derive time (D-11)

**What:** When `DeriveEdits` reads a file's bytes, also compute `sha256.Sum256(orig)` and store `path → hash`. At apply time, re-read the file, re-hash, and compare. Mismatch → skip that file, never write, report it.

```go
// identity.go
func Hash(b []byte) [32]byte { return sha256.Sum256(b) }

// apply.go (inside the apply Cmd, per file):
cur, err := os.ReadFile(path)
if err != nil { /* skip + report unreadable */ }
if Hash(cur) != derivedHash[path] {
    skippedTOCTOU = append(skippedTOCTOU, path) // D-11: changed on disk, skip
    continue
}
```

**Important:** the edits were computed against the bytes read at derive time. Even if you re-read and re-derive at apply, the safe contract is: hash-match → the orig bytes are unchanged → the derive-time edits still apply cleanly → `ApplyBytes(cur, edits)` produces the previewed result. Hash equality is what makes that re-use sound.

### Anti-Patterns to Avoid

- **Using `rg --json -r` and reading the replacement from JSON:** the replacement is NOT in the JSON (verified). The submatch span with a capture-group pattern is the *whole match*, not the group — you cannot reconstruct `$1` from it.
- **Mixing rg byte offsets with Go-expanded replacements (D-06 violation):** rg offsets are into `lines.text` (the single line, with rg's own UTF-8/base64 handling), not into the whole-file bytes you write. Deriving spans in Go against the file bytes keeps offsets and replacement in one coordinate system.
- **Writing with `os.WriteFile`/direct overwrite:** violates atomicity (CLAUDE.md). Use `renameio.WriteFile`.
- **Forgetting `WithExistingPermissions()`:** plain `renameio.WriteFile(path, data, 0o644)` would reset the file mode to 0644, silently changing permissions on e.g. an executable script — a metadata-preservation failure (RPL-07).
- **Running derive/apply I/O in `Update`:** all reads/writes must be in `tea.Cmd`s (established discipline, Phases 2–4). Snapshotting bytes happens *inside* the apply Cmd, not in the Update body.
- **Inserting a space/arrow between old and new spans:** D-07 / UI-SPEC explicitly mandate zero gap.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Apply N replacements to file bytes | Manual offset bookkeeping + string concat | `udiff.ApplyBytes(orig, edits)` | Handles edit sorting + non-overlap correctly; one call drives preview==apply. |
| Capture-group `$1`/`${name}` substitution | String scan for `$` + index parsing | `regexp.Regexp.Expand` | Stdlib handles `$$`, `${name}`, named groups, longest-name rule (`$1x`). |
| Atomic crash-safe write | temp file + `os.Rename` by hand | `renameio.WriteFile` | Same-FS temp, fsync, atomic rename, perms option — Phase 4 already uses it. |
| File-changed-since-read detection | mtime comparison | `sha256` content hash | mtime granularity/clock issues miss same-second & same-size edits (Pitfall 4). |
| Binary/non-UTF8 detection | custom heuristics | `!utf8.Valid(b) || bytes.IndexByte(b,0)>=0` | Exactly the Phase 3 precedent (`internal/preview/load.go:112`); consistent behavior across panes. |
| Regex-feature divergence detection (D-05) | Parse/compare Rust vs RE2 grammars | `regexp.Compile(pattern)` error | If Go can't compile it, replace is blocked — no semantic emulation needed. |

**Key insight:** Every "hard" part of this phase already has a stdlib or pinned-dep primitive. The phase's difficulty is not algorithmic — it is *discipline*: keeping one coordinate system (whole-file bytes), one edit set (preview==apply), and one write path (atomic + perms).

## Runtime State Inventory

> This is a greenfield feature on an existing codebase, not a rename/migration. Most categories are N/A, but the **session-scoped undo store** and **TOCTOU identity capture** are new runtime state worth enumerating so the planner treats them as first-class model state, not incidental locals.

| Category | Items Found | Action Required |
|----------|-------------|------------------|
| Stored data | **None on disk** — D-12 undo is in-memory only; D-13 cleared on quit. No new files, no config schema change. (Workspace TOML schema is untouched — replacement text is transient, not persisted; the existing `LastSearch` does NOT gain a replace field this phase.) | Code only — add `undoStore map[string][]byte` to the root model. |
| Live service config | None — no external services. | None. |
| OS-registered state | None. | None. |
| Secrets/env vars | None. | None. |
| Build artifacts | New `internal/replace` package → `go mod tidy` promotes `go-udiff` to a direct require; commit updated `go.mod`/`go.sum`. Phase 3's tidy-strips-unimported-require gotcha applies (STATE.md 03-00). | Add import + tidy in the same task; commit go.sum. |

**New in-memory model state (the planner should name explicitly):**
- `replaceOpen bool`, `replacement string` (or the textinput owns it) — D-01.
- `replaceEpoch int` — stale-drop guard for debounced derive (D-02), mirrors `searchEpoch`/`previewEpoch`.
- per-match `included bool` and per-file derived edits/hash — D-09/D-11.
- `undoStore map[string][]byte` + `hasUndo bool` — D-12/D-13.

## Common Pitfalls

### Pitfall 1: Assuming `rg --json -r` gives you the replacement
**What goes wrong:** You design the engine around parsing rg's replaced output, then discover the JSON has no replacement field — late rework.
**Why it happens:** ripgrep's `-r` is documented as a replace flag; it's natural to assume `--json` honors it. It does not — `-r` only affects the text/plain formatters.
**How to avoid:** Treat rg purely as a locator (as the project already does). Expand replacements in Go (Pattern 1). **Verified empirically this session** — JSON submatches are byte-identical with/without `-r`.
**Warning signs:** Any plan task that says "read the replacement from the rg match" is wrong.

### Pitfall 2: rg byte offsets vs whole-file byte offsets (coordinate mismatch)
**What goes wrong:** Using rg's `submatch.start/end` (offsets into `lines.text` for that single line) as edit offsets into the whole-file bytes → edits land at wrong positions, corrupting files.
**Why it happens:** Two different coordinate systems. rg gives per-line offsets (and may base64-decode non-UTF8 lines, shifting everything). The write operates on whole-file bytes.
**How to avoid:** Derive spans in Go via `FindAllSubmatchIndex(orig)` against the whole file (or convert per-line rg offsets to absolute using `absolute_offset` — but re-deriving in Go is simpler and is what D-06 mandates). `absolute_offset` IS present in the JSON (verified) if you ever need the line's file offset, but prefer the Go re-derive.
**Warning signs:** Replacements appearing a few bytes off, or wrong on lines containing multibyte runes/tabs.

### Pitfall 3: Whole-file regex vs line-oriented search (match-count divergence)
**What goes wrong:** `regexp.FindAllSubmatchIndex(wholeFileBytes)` can produce a different match set than ripgrep's line-oriented search — e.g. a pattern with `.` matching across a newline (Go `.` excludes `\n` by default, same as rg, so this is usually safe), or anchors `^`/`$` behaving per-file vs per-line.
**Why it happens:** rg searches line-by-line; a naive whole-file Go regex treats the file as one string.
**How to avoid:** Two robust options: (a) derive **per line** in Go — iterate the file's lines, run the regex on each line's bytes, accumulate absolute offsets (matches rg's line semantics exactly, and `^`/`$` behave per-line); or (b) compile the Go regex with `(?m)` multiline flag. **Recommend option (a)** — derive per line — because it keeps Go's match set aligned with rg's line-oriented results (the D-05/D-06 consistency requirement) and makes the inline per-line render trivial (you already have the line + its in-line spans).
**Warning signs:** Replace preview shows more/fewer matches than the search count header.

### Pitfall 4: mtime-based TOCTOU misses real edits
**What goes wrong:** A file edited within the same second (or restored to the same size) passes an mtime/size check and gets overwritten with stale edits — silent data loss, violating the core constraint.
**Why it happens:** mtime resolution is coarse on some filesystems; size is unchanged for same-length edits.
**How to avoid:** Use `sha256` content hash captured at derive time, re-checked at apply (Pattern 3). Optionally use mtime+size as a cheap *pre-filter* (skip re-hashing unchanged files) but the **authoritative** check is the hash.
**Warning signs:** Undo restores "original" bytes that differ from what the user saw because the file was concurrently edited and the apply didn't notice.

### Pitfall 5: EOL/encoding not round-tripped (RPL-07)
**What goes wrong:** A CRLF (Windows) file gets rewritten with LF, or a file's trailing-newline state changes, producing a noisy whole-file diff and a "silent" line-ending change.
**Why it happens:** Reading bytes, splitting on `\n`, rejoining drops `\r`. The Phase 3 preview path already normalizes `\r\n`→`\n` for *display* (`plainLines`), but the **replace path must NOT normalize** — it operates on raw bytes.
**How to avoid:** Operate the entire derive→apply path on **raw `[]byte`**, never on display-normalized lines. `udiff.ApplyBytes` splices into raw bytes, preserving every `\r`, every BOM, every trailing-newline state outside the edited spans. Detect EOL only to (a) decide nothing needs changing — the edits only touch match spans, so EOL is preserved automatically as long as you never re-join lines yourself. **Encoding note:** the match set is already filtered to UTF-8 text (D-14 skips binary/non-UTF8); for UTF-8 with a BOM, raw-byte splicing preserves the BOM untouched. Non-UTF-8 *encodings* (e.g. latin-1) that happen to be valid byte sequences are out of scope this phase (D-14 only guarantees binary-skip + LF/CRLF preserve; document this limit).
**Warning signs:** `git diff` after replace shows every line changed (CRLF↔LF) instead of only the replaced spans.

### Pitfall 6: Stale debounced derive clobbering fresh edits
**What goes wrong:** User types fast; a slow derive Cmd from an earlier keystroke returns after a newer one, repainting the diff with stale replacement text.
**Why it happens:** Async `tea.Cmd` results arrive out of order.
**How to avoid:** Epoch-guard exactly like `searchEpoch`/`previewEpoch`/`saveToken` (Phases 2–4). Bump `replaceEpoch` on each debounced derive arm; drop any `ReplaceBatchMsg` whose epoch ≠ current. This is an established pattern in `app.go` — reuse it.
**Warning signs:** Diff flickers to an old replacement after stopping typing.

### Pitfall 7: Overlapping edits / multiple matches per line
**What goes wrong:** Two matches whose spans touch or overlap produce edits that `ApplyBytes` applies in the wrong order or rejects.
**Why it happens:** `FindAllSubmatchIndex` returns non-overlapping matches (Go regex guarantees this), so overlap is unlikely — but adjacency and per-line multi-match rendering still need care.
**How to avoid:** `FindAllSubmatchIndex` already yields non-overlapping, left-to-right spans. Feed them to go-udiff in order; `udiff.SortEdits` is available if you ever merge sources. For the inline render, walk spans left-to-right emitting muted-gap/old/new.
**Warning signs:** `ApplyBytes` returns an error or garbled output on lines with multiple matches.

## Code Examples

### Compile-gate for D-05 (block replace, keep search working)

```go
// derive.go — the ONLY divergence check needed (verified: rg default engine and
// Go RE2 both reject lookahead; the real gate is "can Go compile it?").
func CompilePattern(query string, regexOn, caseSensitive bool) (*regexp.Regexp, error) {
    pat := query
    if !regexOn {
        pat = regexp.QuoteMeta(query) // literal mode: match query verbatim
    }
    if !caseSensitive {
        pat = "(?i)" + pat
    }
    return regexp.Compile(pat) // err != nil → D-05 block; caller leaves search intact
}
```

### Atomic write preserving permissions (RPL-07)

```go
// Source: github.com/google/renameio/v2 (verified go doc this session)
// WithExistingPermissions() copies the mode of the file being replaced.
func writeAtomic(path string, data []byte) error {
    return renameio.WriteFile(path, data, 0o644, renameio.WithExistingPermissions())
    // 0o644 is the fallback used only if the target doesn't already exist.
}
```

### Confirm-modal capture (reuse Phase 4 precedent)

```go
// app.go — mirror handleModalKey (internal/app/app.go:522). The confirm modal
// captures all keys except ctrl+c (quit) and esc (cancel); Enter triggers apply.
// modalOpen/handleModalKey already exist for the folders modal — add a modal-kind
// discriminator or a second bool (replaceConfirmOpen) and route before pane-cycle.
```

### Binary/non-UTF8 skip (reuse Phase 3 precedent)

```go
// Source: internal/preview/load.go:112 (existing project code)
if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
    skippedBinary = append(skippedBinary, path) // D-14 auto-exclude + notice
    continue
}
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Parse rg's `-r` replaced *text* output | rg locates; Go expands replacement via `regexp.Expand` | n/a (rg JSON never carried replacements) | Forces the Go-side derive that D-06 already mandates — no downside. |
| `hexops/gotextdiff` | `aymanbagabas/go-udiff` (active fork, exported `Edit`/`ApplyBytes`) | CLAUDE.md decision | Both export gopls Myers diff; go-udiff is maintained and already in go.sum. |
| ripgrep default = PCRE-like | ripgrep default = Rust `regex` crate (RE2-class, no lookahead/backrefs) | ripgrep 13+/14 | D-05 divergence is narrow: Go RE2 and rg default reject the same advanced features. PCRE only via `-P`/`--pcre2` (not used by this project). |

**Deprecated/outdated:**
- The CONTEXT/blocker note framing D-05 as "ripgrep accepts patterns Go RE2 cannot compile" is **mostly a non-issue for the default engine** — verified that rg's default engine *also* rejects lookahead. The practical D-05 implementation is a plain `regexp.Compile` error check. Keep the user-facing message (D-05 copy) but the engineering is trivial.

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|-------|---------|---------------|
| A1 | Deriving matches **per line** in Go (Pitfall 3 option a) reproduces ripgrep's line-oriented match set exactly for the patterns this tool supports. | Pitfall 3 | If a user's regex relies on multiline behavior, Go per-line derive could differ from rg. Mitigation: the D-05 compile-gate + showing the recomputed count; multiline regex is an edge case. Planner should add a test asserting Go-derive count == rg count for representative patterns. |
| A2 | D-14's "preserve encoding" scope is limited to **UTF-8 (incl. BOM) + LF/CRLF round-trip**; non-UTF-8 single-byte encodings (latin-1 etc.) are out of scope (they pass `utf8.Valid` only if coincidentally valid; otherwise skipped as binary). | Pitfall 5 | If users expect latin-1 files preserved, they'd be skipped as binary. This matches D-14's binary-skip intent; flag for user confirmation if latin-1 support is desired (likely RPL-08-adjacent / v2). |
| A3 | `WithExistingPermissions()` is the correct renameio option for RPL-07 permission preservation. | Code Examples | [VERIFIED present via go doc] — low risk. If it doesn't copy mode as expected, fall back to `os.Stat` the original mode and pass `WithStaticPermissions(mode)`. |
| A4 | Replacement text is **not** persisted to the workspace TOML this phase (transient session state). | Runtime State Inventory | CONTEXT does not request replace-history persistence; PERS-02 mentions "recent search/replace history" but that's already marked complete under Phase 4's `LastSearch` (search-only). If replace history persistence is wanted, it's a separate decision — flag to planner. |

## Open Questions (RESOLVED)

1. **Per-line vs whole-file `(?m)` derive (A1).**
   - What we know: Go regex `FindAllSubmatchIndex` on whole-file bytes works but `^`/`$` semantics differ from rg's line-oriented search unless `(?m)` is set or you derive per line.
   - What's unclear: which exact patterns (if any) the tool's users will write that expose the difference.
   - Recommendation: derive **per line** (Pitfall 3 option a). It guarantees line-semantics parity with rg and makes the D-07 inline render fall out naturally. Add a Wave-0 test asserting Go-derive match count equals the rg summary count for a fixture set.
   - **RESOLVED:** Plan 05-01 Task 2 mandates per-line derive in `internal/replace/derive.go`; the A1 parity test is the Wave-0 RED gate (`go test ./internal/replace/ -run Parity`).

2. **Confirm-modal reuse mechanism.**
   - What we know: Phase 4's `modalOpen`/`handleModalKey` is a single folders modal.
   - What's unclear: whether to generalize into a modal-kind enum or add a parallel `replaceConfirmOpen` bool.
   - Recommendation: add a small modal-kind discriminator so both modals share the capture-routing precedent without duplicating the FSM. Planner's call; either satisfies the UI-SPEC "reuse verbatim" intent.
   - **RESOLVED:** Plan 05-03 Task 3 adopts the modal-kind discriminator (generalizes `modalOpen` rather than adding a parallel bool).

3. **Replacement persistence (A4).**
   - Recommendation: do NOT persist replacement text this phase unless the planner finds a requirement; keep undo/replacement purely in-memory (D-12/D-13).
   - **RESOLVED:** Plan 05-04 Task 2 keeps the undo snapshot store and replacement text purely in-memory (`map[string][]byte` root-model state); nothing is written to the workspace TOML (D-12/D-13).

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|------------|------------|-----------|---------|----------|
| ripgrep (`rg`) | Locating match set (existing) | ✓ | 14.1.0 | none needed — already a hard project dep with a preflight gate (Phase 1 UI-03). |
| Go toolchain | Build/test | ✓ | go1.25.0 (go.mod); env requires `GO111MODULE=on GOTOOLCHAIN=auto` prefix (MEMORY.md) | none. |
| `go-udiff` v0.4.1 | Edits/ApplyBytes | ✓ | in go.sum (indirect) | none — promote to direct. |
| `renameio/v2` v2.0.2 | Atomic write | ✓ | direct dep (Phase 4) | none. |

**Missing dependencies with no fallback:** none.
**Missing dependencies with fallback:** none.

## Validation Architecture

### Test Framework
| Property | Value |
|----------|-------|
| Framework | Go stdlib `testing` + `charmbracelet/x/exp/teatest/v2` (app-level integration) |
| Config file | none — standard `go test` |
| Quick run command | `GO111MODULE=on GOTOOLCHAIN=auto go test ./internal/replace/...` |
| Full suite command | `GO111MODULE=on GOTOOLCHAIN=auto go test ./...` |

### Phase Requirements → Test Map
| Req ID | Behavior | Test Type | Automated Command | File Exists? |
|--------|----------|-----------|-------------------|-------------|
| RPL-01/02 | Derive edits for one/many files; literal & regex | unit | `go test ./internal/replace -run TestDeriveEdits` | ❌ Wave 0 |
| RPL-03 | preview==apply: `ApplyBytes(orig, edits)` equals previewed bytes | unit | `go test ./internal/replace -run TestPreviewEqualsApply` | ❌ Wave 0 |
| RPL-04 | excluded match/file dropped from edit set | unit | `go test ./internal/panes -run TestExclude` | ❌ Wave 0 |
| RPL-05 | no write until confirm; confirm→apply Cmd | integration | `go test ./internal/app -run TestConfirmGate` | ❌ Wave 0 |
| RPL-06 | undo restores exact original bytes | unit | `go test ./internal/replace -run TestUndoRestore` | ❌ Wave 0 |
| RPL-07 | atomic write; CRLF/perms preserved | unit | `go test ./internal/replace -run TestApplyMetadata` | ❌ Wave 0 |
| D-05 | uncompilable pattern blocks replace, search OK | unit | `go test ./internal/replace -run TestCompileGate` | ❌ Wave 0 |
| D-11 | file changed on disk since derive is skipped | unit | `go test ./internal/replace -run TestTOCTOUSkip` | ❌ Wave 0 |
| D-14 | binary/non-UTF8 auto-excluded; CRLF roundtrip | unit | `go test ./internal/replace -run TestBinarySkip` | ❌ Wave 0 |
| D-04 | `$1`/`${name}` expand in regex mode; `$` literal off | unit | `go test ./internal/replace -run TestCaptureGroups` | ❌ Wave 0 |

### Sampling Rate
- **Per task commit:** `go test ./internal/replace/...` (the pure engine — fast, deterministic).
- **Per wave merge:** `go test ./...`
- **Phase gate:** Full suite green before `/gsd:verify-work`.

### Wave 0 Gaps
- [ ] `internal/replace/derive_test.go` — RPL-01/02, D-04, D-05 (literal, capture-group, `$$` escape, compile-gate, no-match).
- [ ] `internal/replace/apply_test.go` — RPL-03 (preview==apply), RPL-07 (atomic + CRLF + perms via `WithExistingPermissions`), D-11 (TOCTOU hash mismatch skip), D-14 (binary skip).
- [ ] `internal/replace/undo_test.go` (or in apply_test) — RPL-06 exact-bytes restore.
- [ ] `internal/replace/message.go` — typed `ReplaceBatchMsg`/`ReplaceDoneMsg`/`FileEdits` contract stub (mirrors `internal/search/message.go`).
- [ ] App-level teatest: confirm-gate (no write before Enter) + status-notice assertions (RPL-05).
- [ ] Parity test (A1): Go per-line derive count == rg summary count for a fixture set.

## Security Domain

> `security_enforcement` not set in config → enabled. This phase's defining property *is* a security/safety concern: never destroy user data silently.

### Applicable ASVS Categories

| ASVS Category | Applies | Standard Control |
|---------------|---------|-----------------|
| V5 Input Validation | yes | D-05 compile-gate (`regexp.Compile` error blocks replace); query/replacement are user-controlled regex/text — never `exec`'d into a shell (rg args are passed as argv slices via `os/exec`, not a shell string — existing Phase 2 discipline). |
| V6 Cryptography | yes (integrity, not secrecy) | `sha256` for TOCTOU file-identity (D-11) — integrity check that on-disk bytes are unchanged before overwrite. Not a secrecy use; no key management. |
| V12 File Resources | yes | Atomic write (`renameio`, RPL-07) — no partial/0-byte files on crash. Binary/non-UTF8 auto-skip (D-14) prevents corrupting non-text files. Permission preservation prevents privilege/mode drift. |
| V2 Authn / V3 Session / V4 Access Control | no | Single-user local terminal tool; no auth surface. |

### Known Threat Patterns for Go-TUI file-mutation

| Pattern | STRIDE | Standard Mitigation |
|---------|--------|---------------------|
| TOCTOU: file edited between preview and apply | Tampering | sha256 re-check at apply, skip-and-report (D-11). |
| Silent data loss on crash mid-write | Denial / Repudiation | `renameio` atomic temp-then-rename (RPL-07); in-memory undo snapshot before write (D-12). |
| Permission/mode drift on rewrite | Tampering | `renameio.WithExistingPermissions()` (RPL-07). |
| Terminal-escape injection from file bytes into the diff render | Tampering (display) | The inline diff renders the *original* line bytes — reuse the Phase 3 `stripControls` discipline for any untrusted bytes painted to the screen (the search-results path already paints match lines; ensure the diff render path applies the same control-stripping as `internal/search`/`internal/preview`). |
| Regex catastrophic backtracking (ReDoS) | Denial | Go RE2 is linear-time by construction — no backtracking. Choosing Go `regexp` (not PCRE) for derive inherently avoids ReDoS. A point in favor of the Go-side derive. |
| Corrupting a binary mistaken for text | Tampering | `utf8.Valid && no NUL` gate (D-14), auto-skip. |

## Sources

### Primary (HIGH confidence)
- `go doc github.com/aymanbagabas/go-udiff` (this session) — `Edit{Start,End,New}`, `ApplyBytes`, `ToUnified`, `Lines`, `SortEdits`.
- `go doc github.com/google/renameio/v2` (this session) — `WriteFile`, `WithExistingPermissions`, atomic-rename caveat.
- `go doc regexp.Regexp.Expand` (this session) — `$1`/`${name}` semantics, `$$` literal escape, longest-name rule.
- Empirical `rg --json` / `rg --json -r` output inspection (this session, ripgrep 14.1.0) — replacement NOT in JSON; capture-group submatch reports whole-match span; `absolute_offset` present; default engine rejects lookahead.
- `go list -m` (this session) — verified versions: go-udiff v0.4.1, renameio/v2 v2.0.2.
- Existing project code: `internal/search/{args,highlight,message}.go`, `internal/panes/{searchbar,results}.go`, `internal/preview/load.go`, `internal/workspace/store.go`, `internal/app/app.go` — read this session for integration seams.

### Secondary (MEDIUM confidence)
- CLAUDE.md replace stack & "Find & replace" / "What NOT to Use" sections (project-authoritative).
- 05-CONTEXT.md (D-01…D-14) and 05-UI-SPEC.md (interaction/color/copy contract).

### Tertiary (LOW confidence)
- None — all load-bearing claims were verified empirically or via `go doc` in this session.

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH — every package already in go.sum; APIs verified via `go doc`.
- Architecture (D-06 preview==apply via shared `[]udiff.Edit`): HIGH — verified the exact primitives (`ApplyBytes`, `Expand`) exist and compose; the rg-JSON-omits-replacement finding makes the Go-side derive mandatory, not optional.
- Pitfalls: HIGH for rg-JSON/coordinate/TOCTOU/EOL (verified or grounded in existing code); MEDIUM for the per-line-vs-whole-file derive parity (A1 — recommend a Wave-0 parity test).
- Security: HIGH — maps directly to the project's governing constraint and existing precedents.

**Research date:** 2026-06-25
**Valid until:** 2026-07-25 (stable — pinned deps, no fast-moving surface; the rg/go-udiff/renameio/regexp behaviors verified are API-stable).
