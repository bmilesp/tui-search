# Phase 5: Replace Engine - Pattern Map

**Mapped:** 2026-06-25
**Files analyzed:** 11 (6 new in `internal/replace`, 5 extend/modify)
**Analogs found:** 11 / 11 (all roles have an in-repo analog; only the inline-diff
splice combines two analogs)

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match Quality |
|-------------------|------|-----------|----------------|---------------|
| `internal/replace/derive.go` (NEW) | service (pure logic) | transform | `internal/search/args.go` (pure-fn engine) + `internal/search/highlight.go` (byte-offset math) | role-match (pure engine) |
| `internal/replace/apply.go` (NEW) | service (I/O) | file-I/O / batch | `internal/workspace/store.go` (`renameio` atomic write seam) | exact (atomic write) |
| `internal/replace/identity.go` (NEW) | utility | transform | `internal/search/message.go` `firstLine`/pure helpers | role-match |
| `internal/replace/message.go` (NEW) | model (typed contract) | event-driven (tea.Msg) | `internal/search/message.go` + `internal/preview/message.go` | exact |
| `internal/replace/derive_test.go` / `apply_test.go` (NEW) | test | — | `internal/search/args_test.go`, `internal/workspace/store_test.go` | exact |
| `internal/panes/searchbar.go` (EXTEND) | component (pane) | request-response | its own existing field/sub-focus FSM | exact (self) |
| `internal/panes/results.go` (EXTEND) | component (pane) | CRUD (row toggle) + render | `renderRow`/`HighlightLine` splice already in-file | exact (self) |
| `internal/app/app.go` (WIRE) | controller (root model) | event-driven | its own `modalOpen`/`handleModalKey` + `scheduleSave`/epoch guards | exact (self) |
| `internal/theme/theme.go` (EXTEND) | config | — | `MatchBgDim`/`MatchBgActive` anchor additions | exact |
| `internal/theme/styles.go` (EXTEND) | config | — | `MatchVisible`/`MatchActive` style derivation | exact |
| confirm modal view (in `app.go` or new `panes/confirmmodal.go`) | component (modal) | request-response | `internal/panes/foldersmodal.go` | exact |

## Pattern Assignments

### `internal/replace/message.go` (model, typed tea.Msg contract)

**Analog:** `internal/search/message.go` (lines 1-32, 34-80) + `internal/preview/message.go` (lines 26-48)

Define the Wave-0 typed contract exactly the way `search` and `preview` do: a doc
comment stating fields are EXPORTED for cross-package `Update` type-switching, and
every async message carries an `Epoch int` for the stale-drop guard.

**Epoch-stamped message idiom** (`internal/preview/message.go:34-48`):
```go
type PreviewLoadedMsg struct {
	Epoch      int                // previewEpoch this load belongs to (stale-drop guard)
	Lines      []string
	LineNumber int
	Submatches []search.ByteRange
	Lexed      bool
	Notice     string
}
type PreviewErrMsg struct {
	Epoch int
}
```
Mirror this for `ReplaceBatchMsg{Epoch int; PerFile []FileEdits}` (debounced derive
result, RPL-03) and `ReplaceDoneMsg{OK int; SkippedTOCTOU, SkippedBinary, Errors []string}`
(apply result). `FileEdits` carries `Path string`, `Edits []udiff.Edit`, and the
derive-time `Hash [32]byte` (D-11). The `Epoch` exists so the app drops stale
debounced derives (Pitfall 6 / D-02).

**Why this analog:** `search.message.go` is the canonical "typed NDJSON/tea.Msg
contract" file; `preview.message.go` is its direct precedent for a non-rg engine
that reuses the same epoch discipline. The replace message file is a third instance
of the identical idiom.

---

### `internal/replace/derive.go` (service, pure transform — the D-06 core)

**Analog (structure/purity):** `internal/search/args.go` (lines 33-67 — `BuildArgs`
is PURE, returns a fresh slice, fully table-testable, "flag mapping lives ONLY here
so stream.go stays a thin process runner").

**Analog (byte-offset discipline):** `internal/search/highlight.go` (lines 31-87 —
the load-bearing byte→rune→cell conversion; the comment "rg reports submatch offsets
as BYTE offsets" is the same coordinate-system care `derive.go` needs, except
`derive.go` works in whole-file bytes, never rg's per-line offsets — see Pitfall 2
in RESEARCH).

**Imports pattern** (mirror `args.go` minimalism — stdlib + one pinned dep):
```go
import (
	"regexp"
	"github.com/aymanbagabas/go-udiff"
)
```

**Pure-function signature pattern** (`args.go:44` `func BuildArgs(o SearchOpts) []string`):
Model `DeriveEdits` as a pure function over file bytes (RESEARCH Pattern 1).

> **⚠ Per-line derive takes precedence (RESEARCH Pitfall 3 / A1).** The snippet below
> shows the whole-file `FindAllSubmatchIndex` form for brevity, but Plan 05-01 Task 2 is
> authoritative: iterate **per line** so `^`/`$` semantics match ripgrep's line-oriented
> search, translating each line-local match back to a whole-file byte offset (keep ONE
> whole-file coordinate system — never reuse rg's per-line offsets). The A1 Wave-0 parity
> test (Go-derive count == rg summary count) guards this. Read RESEARCH Pitfall 3 before
> implementing.

```go
// Illustrative ONLY — see per-line note above; offsets must be whole-file.
func DeriveEdits(orig []byte, re *regexp.Regexp, repl []byte, literal bool) ([]udiff.Edit, error) {
	var edits []udiff.Edit
	for _, loc := range re.FindAllSubmatchIndex(orig, -1) {
		start, end := loc[0], loc[1]
		var newText []byte
		if literal {
			newText = repl // D-04: literal $ stays $
		} else {
			newText = re.Expand(nil, repl, orig, loc) // D-04: $1 / ${name}
		}
		edits = append(edits, udiff.Edit{Start: start, End: end, New: string(newText)})
	}
	return edits, nil
}
```

**Compile-gate pattern (D-05)** — mirror `BuildArgs`'s toggle→flag mapping but as a
compile call (RESEARCH §Code Examples):
```go
func CompilePattern(query string, regexOn, caseSensitive bool) (*regexp.Regexp, error) {
	pat := query
	if !regexOn {
		pat = regexp.QuoteMeta(query) // literal mode
	}
	if !caseSensitive {
		pat = "(?i)" + pat
	}
	return regexp.Compile(pat) // err → D-05 block; caller leaves search intact
}
```
This is the structural twin of `args.go`'s toggle mapping (`o.Regex`→`-F`,
`o.CaseSensitive`→`-s/-i`) — same per-toggle branch shape, different sink.

**Per-line derive (Pitfall 3 / A1):** iterate the file's lines and accumulate
absolute offsets so Go's match set matches rg's line-oriented count. This mirrors
nothing existing directly; treat the per-line loop as new but keep offsets in the
whole-file coordinate system (the `highlight.go` lesson: never mix coordinate
systems).

---

### `internal/replace/apply.go` (service, file-I/O batch — RPL-07/D-11/D-12/D-14)

**Analog:** `internal/workspace/store.go` (lines 30-46 — `Save`: MkdirAll guard then
`renameio.WriteFile` atomic, "A plain (non-atomic) overwrite is deliberately NOT
used"). Also the injectable-seam idiom (`renameFn` at store.go:107) for testability.

**Imports pattern** (`store.go:3-12`):
```go
import (
	"crypto/sha256"
	"os"
	"github.com/aymanbagabas/go-udiff"
	"github.com/google/renameio/v2"
)
```

**Atomic-write pattern** (`store.go:45`) — extend with `WithExistingPermissions()`
(RESEARCH §Code Examples, RPL-07 perms preserve; the plain `store.go` call omits it
because a TOML config has no meaningful mode to preserve):
```go
func writeAtomic(path string, data []byte) error {
	return renameio.WriteFile(path, data, 0o644, renameio.WithExistingPermissions())
}
```

**Binary/non-UTF8 skip (D-14)** — reuse the Phase 3 precedent VERBATIM
(`internal/preview/load.go:112`):
```go
if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
	skippedBinary = append(skippedBinary, path) // D-14 auto-exclude + notice
	continue
}
```

**TOCTOU re-check (D-11)** — capture `sha256.Sum256(orig)` at derive time; re-read +
re-hash at apply (RESEARCH Pattern 3). Apply via the SAME edits as preview:
```go
cur, _ := os.ReadFile(path)
if sha256.Sum256(cur) != derivedHash[path] { skippedTOCTOU = append(...); continue }
result, err := udiff.ApplyBytes(cur, edits) // SAME edits as preview (D-06 preview==apply)
```

**Injectable seam for tests** — mirror `store.go:107` `var renameFn = os.Rename` (a
package-level `var` the test overrides) so `apply_test.go` exercises TOCTOU-skip and
write-error paths without a real racing edit, exactly as `store_test.go` does.

**EOL/encoding (Pitfall 5):** operate on raw `[]byte` end-to-end — `udiff.ApplyBytes`
splices into raw bytes so `\r\n`, BOM, trailing-newline state outside edited spans are
preserved automatically. Do NOT reuse `preview.plainLines` (it normalizes CRLF→LF for
display — wrong for the write path).

---

### `internal/replace/identity.go` (utility, transform — D-11)

**Analog:** `internal/search/message.go:204-210` (`firstLine`) — a tiny pure helper in
the engine package. Keep `Hash(b []byte) [32]byte { return sha256.Sum256(b) }` equally
small and table-tested.

---

### `internal/panes/searchbar.go` (component, EXTEND — D-01/D-04 read)

**Analog:** the searchbar's own existing field + sub-focus FSM (this file).

**Add a fourth textinput + sub-focus position.** Mirror the `include`/`exclude` field
treatment exactly:
- Add `replace textinput.Model` field (searchbar.go:51-66 struct) built via the same
  `mk(placeholder)` helper (searchbar.go:73-77) with prompt `replace: ` (UI-SPEC copy).
- Add a `SubReplace` const to the FSM (searchbar.go:29-35) and extend `next()/prev()`
  wrap math — it already wraps via `% subFocusCount`, so only the enum grows.
- Route it in `setSubFocus` (searchbar.go:131-146) Focus/Blur switch and in `Update`
  (searchbar.go:178-191).
- Add `Replacement() string` getter mirroring `Query()` (searchbar.go:94), plus
  `ReplaceOpen() bool` + a toggle to show/hide the field (D-01 — the field is only
  present when replace mode is open).
- Label via `b.label("Replace", SubReplace)` (searchbar.go:240-245) so the active
  label uses `FieldLabelActive` (lavender) — NO new style needed (UI-SPEC reuses it).
- The regex read for D-04 is the EXISTING `b.Regex()` getter (searchbar.go:111) — no
  new state.

**Critical:** the `View` (searchbar.go:223-235) conditionally appends the replace
field row only when open; when closed the pane reflows to its Phase 2 height
(UI-SPEC Spacing). Update `searchBarHeight` (app.go:67) handling to be replace-open
aware, or compute height dynamically.

---

### `internal/panes/results.go` (component, EXTEND — D-07/D-08/D-09)

**Analog:** the results pane's own `renderRow` (results.go:430-459) + the
`search.HighlightLine` splice it already calls (results.go:454-457).

**Inline diff render (D-07)** — the inline `[old][new]` adjacent splice extends the
SAME byte→rune→cell machinery `HighlightLine` uses (highlight.go:31-87). RESEARCH
Pattern 2: per match line emit `muted(line[:s]) + diffOld(line[s:e]) + diffNew(repl)
+ muted(line[e:])` with ZERO cells between old and new. Reuse `lipgloss.StyleRunes`
(highlight.go:86) for the span paint; the new styles are `Styles.DiffOldSpan` /
`Styles.DiffNewSpan` (see Shared Patterns). The muted context uses the existing
`Styles.Banner`/`BorderMuted`-faint role (UI-SPEC Typography).

**Per-match / per-file exclude (D-09)** — add an `included bool` to the `Row` struct
(results.go:39-44, default true → "opt-out"). The flatten/visibleRows projection
(results.go:187-202) and toggle methods (`ToggleCollapse` at results.go:262-276) are
the exact precedent for new `ExcludeMatch()` / `ExcludeFile()` methods that walk to
the owning file header the same way `ToggleCollapse` does. Excluded rows stay visible,
rendered struck + faint (`.Strikethrough(true)` via an injected style — UI-SPEC).

**Collapse (D-08)** — ALREADY EXISTS: `Row.collapsed` (results.go:44),
`visibleRows()` (results.go:187-202), `ToggleCollapse()` (results.go:262-276). Reuse
verbatim; collapse is purely visual and must NOT change `included`.

**Edit-set source for apply:** the toggled-in `[]Edit` per file is gathered by
filtering rows where `included == true` — this is the RPL-04 "drop excluded from the
edit set" mechanism.

---

### `internal/app/app.go` (controller, WIRE — D-02/D-03/D-11/D-12/D-13)

**Analog (debounce + epoch):** `scheduleSave`/`saveDebounceMsg`/`saveToken`
(app.go:29-44, 312-316, 559-568) and the search/preview epoch-drop guards
(app.go:243-309).

**Debounced derive Cmd (D-02)** — mirror `scheduleSave` (app.go:562-568) exactly,
swapping `saveToken`→`replaceEpoch` and the 250ms interval (`saveDebounceInterval`,
app.go:31, is the reusable constant):
```go
func (m *Model) scheduleDerive() tea.Cmd {
	m.replaceEpoch++
	ep := m.replaceEpoch
	return tea.Tick(saveDebounceInterval, func(time.Time) tea.Msg {
		return deriveDebounceMsg{epoch: ep}
	})
}
```
The arrival handler drops stale derives with the SAME guard shape as every search
case (app.go:244-246): `if msg.Epoch != m.replaceEpoch { return m, nil }` (Pitfall 6).

**Off-loop I/O discipline** — the derive read and the apply write run in `tea.Cmd`s,
NEVER in `Update`, exactly like `saveNow` (app.go:594-604) snapshots in the Update
body but writes off-loop. Snapshot original bytes for undo (D-12) INSIDE the apply
Cmd, not in `Update`.

**Confirm modal capture (D-03/RPL-05)** — reuse `modalOpen`/`handleModalKey`
(app.go:107, 358-363, 510-557). RESEARCH Open Question 2 recommends a modal-kind
discriminator: replace the single `modalOpen bool` with a small enum
(`modalNone|modalFolders|modalConfirm`) OR add a parallel `confirmOpen bool` routed
BEFORE the pane-cycle switch (app.go:358-363) so keys never leak. The confirm handler
mirrors `handleModalKey` (app.go:522-557): `esc` cancels, `Submit`/Enter fires the
apply Cmd, everything else is swallowed.

**Status notices (D-05/D-11/D-14)** — reuse `statusMsg` + the `saveOK/saveErr` clear
pattern (app.go:112, 318-323) and the render at app.go:760-763 (`ModalError` /
AccentCyan above the help bar). All replace notices land here verbatim.

**New model state to name explicitly** (RESEARCH Runtime State Inventory):
`replaceEpoch int`, `undoStore map[string][]byte`, `hasUndo bool`, and the apply seam
`applyFn` mirroring `saveFn` (app.go:118) for test injection.

**Preview reuse (D-10)** — `selectAndLoad` (app.go:206-217) is the single seam; the
preview pane already centers on the match (`preview.go:139-149` `Load` →
`centerOnMatch`) and exposes `Recenter` (preview.go:156-163). D-10 reuses these
unchanged.

---

### `internal/panes/foldersmodal.go` → confirm modal (component)

**Analog:** `internal/panes/foldersmodal.go` (the deliberately-reusable centered
overlay — its own doc comment at foldersmodal.go:21-30 names Phase 5's confirm dialog
as a reuse target).

**Render pattern** (`foldersmodal.go:241-276`): build `[]string` rows, join with
`lipgloss.JoinVertical`, wrap in `m.styles.Modal` with `.Width(m.width)`. The modal
renders a STRING; the app centers it via `lipgloss.Place` (app.go:770-776) — the
modal NEVER places itself.
```go
style := m.styles.Modal
if m.width > 0 { style = style.Width(m.width) }
return style.Render(body)
```
Title via `FieldLabelActive` (foldersmodal.go:245), hints via `Banner`
(foldersmodal.go:266-267), width clamp via `clampModalWidth`/`modalMaxWidth`
(foldersmodal.go:19, 137). Copy strings come from UI-SPEC Copywriting
(`Confirm Replace`, `Replace {n} matches in {m} files?`, `⏎ apply · esc cancel`).

**Centering (app.go:770-776)** — reuse `lipgloss.Place(m.width, m.height,
lipgloss.Center, lipgloss.Center, modal.View())` verbatim, gated on the confirm-open
flag.

---

## Shared Patterns

### Epoch stale-drop guard
**Source:** `internal/search/message.go:34-43` (doc), `internal/app/app.go:243-309`
(every `if msg.Epoch != m.<x>Epoch { return m, nil }`).
**Apply to:** the debounced derive (`replaceEpoch`, D-02) and any async replace msg.
```go
case replace.ReplaceBatchMsg:
	if msg.Epoch != m.replaceEpoch {
		return m, nil // stale debounced derive — drop (Pitfall 6)
	}
```

### Debounce via tea.Tick + token/epoch
**Source:** `internal/app/app.go:29-31` (`saveDebounceInterval = 250ms`),
`app.go:562-568` (`scheduleSave`).
**Apply to:** the live diff recompute (D-02). Reuse the 250ms constant.

### Atomic write (never destroy data silently)
**Source:** `internal/workspace/store.go:37-46` + `renameio` import (store.go:10).
**Apply to:** `replace/apply.go` and the undo restore path — both go through one
`writeAtomic` helper adding `renameio.WithExistingPermissions()` (RPL-07).

### Injectable I/O seam for tests
**Source:** `internal/app/app.go:101-118` (`startSearchFn`/`saveFn`),
`internal/search/stream.go:42` (`var runRG`), `internal/workspace/store.go:107`
(`var renameFn`).
**Apply to:** an `applyFn` field on the root model and a package-level write/rename
seam in `replace/apply.go`, so confirm-gate and TOCTOU-skip tests run with NO disk
write and NO real race.

### Binary / non-UTF8 detection
**Source:** `internal/preview/load.go:112` — `!utf8.Valid(b) || bytes.IndexByte(b,0)>=0`.
**Apply to:** `replace/apply.go` (D-14 auto-skip) — use the EXACT same predicate for
cross-pane consistency.

### Modal overlay (capture FSM + centered render)
**Source:** `internal/panes/foldersmodal.go` (render) + `internal/app/app.go:358-363,
510-557, 770-776` (capture + Place).
**Apply to:** the RPL-05 confirm dialog (add a modal-kind discriminator — RESEARCH OQ2).

### Byte→rune→cell span paint (no raw color)
**Source:** `internal/search/highlight.go:31-87` (`HighlightLine` + `lipgloss.StyleRunes`).
**Apply to:** the inline diff old/new span splice (D-07) in `results.go` — extend the
same machinery with `DiffOldSpan`/`DiffNewSpan` injected styles.

### Theme anchor + style derivation (the ONLY new colors this phase)
**Source:** `internal/theme/theme.go:30-32, 57-58` (`MatchBgDim`/`MatchBgActive`
struct fields + `Miami1984()` hex — the precedent for adding raw-hex anchors) and
`internal/theme/styles.go:36-37, 92-93` (`MatchVisible`/`MatchActive` one-field→
one-style derivation).
**Apply to:** add `DiffOld` (`#f38ba8`) and `DiffNew` (`#a6e3a1`) to the `Theme`
struct + `Miami1984()` (theme.go ONLY — the sanctioned raw-hex location, UI-SPEC),
then derive `DiffOldSpan`/`DiffNewSpan` styles in `NewStyles` (styles.go) exactly as
`MatchVisible`/`MatchActive` are derived. Panes consume the styles, never the raw
fields (SC-5). The excluded-row style adds `.Strikethrough(true).Faint(true)` over
`BorderMuted` — no new anchor needed.

## No Analog Found

| File | Role | Data Flow | Reason |
|------|------|-----------|--------|
| (none) | — | — | Every file has an in-repo analog. The only partially-novel logic is the **per-line Go regex derive** (RESEARCH Pitfall 3 / A1) and the **inline `[old][new]` zero-gap splice** (D-07) — both are new combinations of existing primitives (`search/args.go` purity + `search/highlight.go` span math), not analog-less work. Planner should add the A1 parity test (Go-derive count == rg summary count) per RESEARCH Wave-0 Gaps. |

## Metadata

**Analog search scope:** `internal/search`, `internal/workspace`, `internal/panes`,
`internal/app`, `internal/theme`, `internal/preview`.
**Files scanned:** 14 source files read (full or targeted ranges).
**Pattern extraction date:** 2026-06-25
