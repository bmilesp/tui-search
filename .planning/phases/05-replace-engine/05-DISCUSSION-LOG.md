# Phase 5: Replace Engine - Discussion Log

> **Audit trail only.** Do not use as input to planning, research, or execution agents.
> Decisions are captured in CONTEXT.md — this log preserves the alternatives considered.

**Date:** 2026-06-25
**Phase:** 5-replace-engine
**Areas discussed:** Replace input & trigger, Regex capture groups, Diff preview & match toggle, Apply safety & undo

---

## Replace input & trigger

| Option | Description | Selected |
|--------|-------------|----------|
| Field under search bar | VS Code-style replace input row under the existing search bar; extends searchbar pane | ✓ |
| Key-invoked replace dialog | Modal overlay prompts for the replacement when replace is triggered | |

| Option | Description | Selected |
|--------|-------------|----------|
| Live as you type (debounced) | Diff recomputes as the replacement is typed, ~250ms debounce | ✓ |
| Explicit preview trigger | Diff computed only on a dedicated preview key | |

| Option | Description | Selected |
|--------|-------------|----------|
| Replace-all key → confirm dialog | Single apply key gathers toggled-in matches, opens mandatory confirm | ✓ |
| Per-file apply | Apply file-by-file from the diff view, each with its own confirm | |

**User's choice:** Field under search bar; live debounced diff; replace-all key → confirm dialog.
**Notes:** Aligns with the VS Code search-panel model the tool is built on.

---

## Regex capture groups

| Option | Description | Selected |
|--------|-------------|----------|
| Yes — support $1/${name} | Capture-group substitution when regex toggle is on; literal otherwise | ✓ |
| Literal-only for v1 | Replacement always literal; capture groups deferred | |

| Option | Description | Selected |
|--------|-------------|----------|
| Block replace, clear message | Disable replace for patterns Go's RE2 can't compile; search still works | ✓ |
| Best-effort recompute | Try Go recompute anyway; risk preview/apply divergence | |

| Option | Description | Selected |
|--------|-------------|----------|
| Recompute in Go for preview==apply | Compute match spans + replacement once in Go, reuse for preview and write | ✓ |
| Reuse rg submatch offsets | Splice using ripgrep's reported offsets directly | |

**User's choice:** Support $1/${name}; block replace with clear message on engine mismatch; recompute in Go for guaranteed preview==apply.
**Notes:** Driven by the "never destroy data silently" constraint — preview must equal apply.

---

## Diff preview & match toggle

> Reframed three times after user clarification. Final model = VS Code in-results inline diff.

| Option | Description | Selected |
|--------|-------------|----------|
| Muted context + adjacent old/new | Full line, unchanged code muted; old text immediately followed by new text, NO space; colors distinguish | ✓ |
| Highlighted span only, no context | Just the old/new span, no surrounding muted line text | |

| Option | Description | Selected |
|--------|-------------|----------|
| Expanded by default | All files show per-line diffs immediately | ✓ |
| Collapsed by default | Show file names + counts; expand to see lines | |

| Option | Description | Selected |
|--------|-------------|----------|
| Exclude at match and file level | Separate exclude action for a match or whole file; collapse is purely visual; excluded shown struck/dimmed | ✓ |
| File-level exclude only | Exclude whole files, not individual matches | |

| Option | Description | Selected |
|--------|-------------|----------|
| Selected file in context | Preview pane shows the file centered on match with replacement highlighted | ✓ |
| Unchanged from search | Preview pane behaves as in search | |
| Hide it, widen results | Collapse preview pane in replace mode | |

**User's choice:** Inline results-list diff with muted context and adjacent (no-space) old/new; expanded by default; match- and file-level exclude separate from collapse; preview pane shows selected file in context.
**Notes:** User explicitly described VS Code behavior — the results list under each filename lists each changed line with the inline diff, files collapsible. User added: include surrounding line context in a muted color, and butt old/new together with no separating space (colors are enough to tell them apart).

---

## Apply safety & undo

| Option | Description | Selected |
|--------|-------------|----------|
| Skip changed file, apply rest, report | Detect on-disk change since search; skip conflicting files, apply rest, report skipped | ✓ |
| Abort whole batch | Cancel entire batch if any file changed | |
| Re-read and re-confirm | Reload changed files, recompute, prompt to re-confirm | |

| Option | Description | Selected |
|--------|-------------|----------|
| In-memory snapshot | Hold last batch's original bytes in memory; restore on undo; session-scoped | ✓ |
| Temp backup files | Write original bytes to temp backups keyed by batch ID | |

| Option | Description | Selected |
|--------|-------------|----------|
| Until next apply or quit | Undo available through navigation/new searches; replaced on next apply, cleared on quit | ✓ |
| Only immediately after apply | Undo dismissed once user does anything else | |

| Option | Description | Selected |
|--------|-------------|----------|
| Skip with notice | Exclude binary/non-UTF8 files automatically, note them; preserve encoding/EOL for text files | ✓ |
| Attempt replace anyway | Try replacing in binary files | |

**User's choice:** TOCTOU skip-and-report; in-memory single-batch snapshot undo; undo available until next apply or quit; binary/non-UTF8 skipped with notice, encoding + line endings preserved.
**Notes:** Durable cross-restart undo (RPL-09) and preserve-case (RPL-08) confirmed as v2.

---

## Claude's Discretion

- Exact debounce interval for live diff; atomic-write plumbing (`renameio/v2`).
- All keybindings (open/close replace field, replace-all, exclude match/file, collapse/expand) — themed, no raw colors.
- Theme roles for old/new/muted diff colors and excluded-line styling.
- TOCTOU identity mechanism (content hash vs mtime+size vs both).
- Confirm-dialog content/wording; skipped-file status surface (reuse Phase 4 `statusMsg`).
- Whether `go-udiff` drives the inline render or only a match-span splice is needed (match spans already known from the Go recompute).

## Deferred Ideas

- Preserve-case replace (RPL-08) — v2.
- Durable on-disk undo journal (RPL-09) — v2; temp-backup-files storage is the stepping stone.
- Multi-level undo / redo — out of scope; single last batch only (RPL-06).
- Per-file / re-confirm-on-conflict apply — alternatives to the chosen skip-and-report + single replace-all commit.
