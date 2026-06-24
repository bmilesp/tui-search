---
phase: 04-workspace-persistence
reviewed: 2026-06-24T00:00:00Z
depth: standard
files_reviewed: 14
files_reviewed_list:
  - main.go
  - internal/app/app.go
  - internal/app/keys.go
  - internal/panes/foldersmodal.go
  - internal/panes/results.go
  - internal/theme/styles.go
  - internal/workspace/workspace.go
  - internal/workspace/store.go
  - internal/workspace/revalidate.go
  - internal/app/app_test.go
  - internal/panes/foldersmodal_test.go
  - internal/workspace/workspace_test.go
  - internal/workspace/store_test.go
  - internal/workspace/revalidate_test.go
findings:
  critical: 2
  warning: 6
  info: 4
  total: 12
status: resolved
resolved: 2026-06-24T00:00:00Z
resolution:
  fixed:
    - CR-01  # modal nav/remove keys no longer shadow path chars (j/k/x literal)
    - CR-02  # duplicate-folder guard (compared on absolutized path)
    - WR-01  # plain q quit flushes the pending debounced save
    - WR-02  # quit-flush save failure reported to stderr, not a swallowed msg
    - WR-03  # m.paths seeded from modal FolderPaths (single source of truth)
    - WR-04  # AddCurrent absolutizes-then-stats (validated == persisted)
    - WR-05  # documented focus-context invariant for MoveDown/Up bindings
    - WR-06  # corrupt-file recovery falls back to overwrite when .bak rename fails
  deferred:
    - IN-01  # informational — config-file durability acceptable as-is
    - IN-02  # informational — redundant clampCursor check (cosmetic)
    - IN-03  # informational — EndFile documented no-op
    - IN-04  # informational — shared accent style for errors vs notices
---

# Phase 4: Code Review Report

**Reviewed:** 2026-06-24
**Depth:** standard
**Files Reviewed:** 14
**Status:** resolved (8 Critical/Warning findings fixed; 4 Info findings intentionally deferred)

## Summary

Phase 4 adds the workspace-persistence slice: TOML schema + round-trip, the single
atomic `Save` writer (renameio), strict `Load` with corrupt-file `.bak` recovery,
on-demand folder re-validation, a folders-management modal, and the debounced +
immediate save plumbing with a quit-flush. The persistence I/O layer
(`store.go`, `workspace.go`, `revalidate.go`) is genuinely solid: the atomic
write, strict-decode-as-corrupt, non-clobbering backup, and `||`-short-circuit in
`ReValidate` are all correct.

The defects cluster in the **app/modal key-routing layer**, not the I/O layer. The
two blockers are both in the folders modal: navigation keybindings (`j`/`k`/`x`)
shadow ordinary path characters in the add-folder input, making large classes of
real paths un-typable; and there is no duplicate-folder guard, so the same folder
can be added N times and is then searched N times by ripgrep. The quit-flush has a
correctness gap on the normal `q` quit path (only `ctrl+c` flushes). Several
warnings concern unhandled save errors going silent and snapshot/seed
inconsistencies.

## Critical Issues

### CR-01: Modal navigation keys shadow path characters in the add-folder input

**File:** `internal/app/app.go:506-537` (with bindings at `internal/app/keys.go:80-85,132-135`)

**Issue:** `handleModalKey` matches `RemoveFolder` (`x`), `MoveUp` (`up`,`k`), and
`MoveDown` (`down`,`j`) *before* forwarding the key to the add-folder textinput.
The `MoveUp`/`MoveDown` bindings include the Vim aliases `j` and `k`
(`keys.go:81,85`), and `RemoveFolder` is the bare letter `x` (`keys.go:133`). While
the modal is the active input surface, a user typing a path therefore cannot type
`j`, `k`, or `x` — those keystrokes are silently consumed as nav/remove commands.
A huge fraction of real directory paths contain these letters
(`/home/jack/...`, `/usr/lib/x86_64-linux-gnu`, `~/work/...`, anything under a
user named with a `k`). Worse, pressing `x` does not just drop the character — it
*removes the currently selected folder*, a destructive side effect, while the user
believes they are typing.

This makes the headline feature of the phase (adding a folder by typing its path)
unusable for common paths and can silently delete a folder mid-type.

**Fix:** While the modal owns input, route only keys that cannot be literal path
text as commands, and forward everything else to the textinput. Either gate the
nav/remove commands on a non-text modifier, or — simpler and matching the existing
"modal swallows everything except its own keys" intent — drop `j`/`k` from the
modal nav path and use a dedicated remove key (e.g. a modifier or `delete`) instead
of bare `x`. For example, in `handleModalKey` match arrow keys explicitly rather
than reusing the result-pane bindings:

```go
case msg.String() == "up":
    m.foldersModal.MoveUp()
    return m, nil
case msg.String() == "down":
    m.foldersModal.MoveDown()
    return m, nil
case msg.String() == "delete": // not a literal path char
    if m.foldersModal.RemoveSelected() { ... }
```

and remove the `key.Matches(msg, m.keys.MoveUp/MoveDown/RemoveFolder)` branches
from the modal handler so `j`/`k`/`x` fall through to `m.foldersModal.Update(msg)`.

### CR-02: No duplicate-folder guard — same folder added N times, searched N times

**File:** `internal/panes/foldersmodal.go:176-200` (`AddCurrent`), consumed at
`internal/app/app.go:526-531` and `internal/app/app.go:611-645`

**Issue:** `AddCurrent` appends the resolved absolute path unconditionally; there
is no check against the existing `m.folders`. A user can add `/home/dev/proj`
twice (or add it, type it again, add again). `FolderPaths()` then returns the path
twice, which (a) gets persisted twice in `Workspace.Folders`, and (b) is passed as
duplicate path operands to ripgrep in `launchSearch` (`app.go:638` →
`SearchOpts.Paths`). ripgrep with the same path twice yields **duplicated match
results** for every file under that root — the results list shows each hit twice,
the count header doubles, and the cap is hit at half the real match count. This is
a data-correctness defect in the core search output, caused on the persistence
path.

**Fix:** Reject (or no-op) a path already present, after resolving to absolute so
`./proj` and `/abs/proj` are recognized as the same:

```go
abs, err := filepath.Abs(value)
if err != nil {
    m.errMsg = "path not found: " + value
    return false
}
for _, f := range m.folders {
    if f.Path == abs {
        m.errMsg = "already added: " + abs
        return false
    }
}
m.folders = append(m.folders, workspace.FolderState{Path: abs})
```

## Warnings

### WR-01: Plain `q` quit does NOT flush the pending debounced save — data loss window

**File:** `internal/app/app.go:343-345,410-418`

**Issue:** Only `ctrl+c` flushes the pending save via
`tea.Sequence(m.saveNow(), tea.Quit)` (`app.go:344`). The other documented quit
key, `q` (`keys.go:73`), is handled in the focus switch as a bare
`return m, tea.Quit` (`app.go:410-411` for results, `app.go:416-417` for preview).
If a user edits a glob/query (arming the 250 ms debounce) then immediately presses
`q` to quit, the in-flight `saveDebounceMsg` tick is discarded by the runtime
teardown and the last edit is lost. The phase's own intent (D-10 / OQ-2, "a
half-typed query survives an immediate quit") is only honored for `ctrl+c`.

Note `q` is only a quit outside text fields, so the *query* field is partially
protected, but the include/exclude glob fields are edited from the search bar too,
and toggles/folder state are debounced/queued — and a user can type in the query,
Tab to the results pane, and press `q`. The save is still pending.

**Fix:** Route both quit keys through the same flush. Move the flush to cover any
`Quit` match, not just `ctrl+c`:

```go
if key.Matches(msg, m.keys.Quit) && !inTextField(m.focus) || msg.String() == "ctrl+c" {
    return m, tea.Sequence(m.saveNow(), tea.Quit)
}
```

and delete the bare `tea.Quit` returns in the results/preview focus arms.

### WR-02: Save errors on the immediate (folder add/remove) path are silently swallowed by Bubble Tea sequencing

**File:** `internal/app/app.go:574-584,310-316`

**Issue:** `saveNow` returns a `saveErrMsg` on failure, which sets the transient
status line (`app.go:314-315`). That works for the normal debounced/immediate
path. But on the **quit-flush** path (`app.go:344`,
`tea.Sequence(m.saveNow(), tea.Quit)`) the `saveErrMsg` is produced and then
`tea.Quit` tears the program down before any `Update` can render it. If the final
flush write fails (disk full, permission change, read-only FS), the user is told
nothing and the half-typed state is silently lost — directly contradicting the
"never destroy data silently" constraint that motivates the whole atomic-write
design.

**Fix:** On the quit path, run the write synchronously and surface a failure to
stderr before exiting (mirroring `main.go`'s preflight pattern), rather than
relying on a message that will never be rendered. E.g. have a quit-flush helper
that calls `m.saveFn` directly and, on error, prints to stderr via a
`tea.Printf`/`tea.Exec`-style sink before `tea.Quit`.

### WR-03: `New` seeds `m.paths` from raw `ws.Folders`, but snapshot reads from the modal — restored missing folders persisted, runtime paths diverge

**File:** `internal/app/app.go:177` vs `internal/app/app.go:554-557`

**Issue:** `New` sets `paths: ws.Folders` (raw restored slice, `app.go:177`) and
seeds the modal with `ReValidate(ws.Folders)` (`app.go:157`). `snapshotWorkspace`
(`app.go:557`) and the modal-driven reseed (`app.go:514,528`) both read
`m.foldersModal.FolderPaths()`. So immediately after launch, `m.paths` (used for
search) and the modal's folder list are two independent copies. They only
reconverge once the user opens the modal and adds/removes something. If the user
never opens the modal, a debounced save (triggered by query typing) snapshots
`FolderPaths()` — which equals the restored folders, fine — but the *search* uses
`m.paths`. These happen to be equal at launch, so it is latent rather than
actively wrong, but the two-sources-of-truth design is fragile: any future code
that mutates one without the other (and `New` already does, since `paths` is the
verbatim slice while the modal holds re-validated copies) will desync search scope
from persisted scope.

**Fix:** Make `FolderPaths()` the single source. Seed `m.paths` from the modal in
`New` (`paths: fm.FolderPaths()`) so search scope and persisted scope share one
origin, eliminating the divergent copy.

### WR-04: `AddCurrent` stats the raw typed value but persists a different (absolutized) path — TOCTOU + relative-path inconsistency

**File:** `internal/panes/foldersmodal.go:181-195`

**Issue:** `os.Stat(value)` validates the *typed* string, then
`filepath.Abs(value)` is computed and stored. Two problems: (1) the validated
entity and the stored entity are resolved separately, so a relative path typed as
`./foo` is stat'd relative to the process CWD but stored as an absolute path —
correct only as long as CWD never changes, and the project explicitly removed the
implicit-CWD assumption elsewhere (D-04). (2) Classic TOCTOU: the directory can be
swapped between the `Stat` and any later use, though impact here is low. The
relative/CWD coupling is the real concern given the phase's anti-CWD stance.

**Fix:** Absolutize first, then stat the absolute path so validation and storage
agree:

```go
abs, err := filepath.Abs(value)
if err != nil {
    m.errMsg = "path not found: " + value
    return false
}
fi, err := os.Stat(abs)
if err != nil { m.errMsg = "path not found: " + abs; return false }
if !fi.IsDir() { m.errMsg = "not a directory: " + abs; return false }
```

### WR-05: `down`/`up` ambiguity between sub-focus and results nav relies on focus context only

**File:** `internal/app/app.go:443-448` and `internal/app/keys.go:80-85,120-127`

**Issue:** `SubFocusDown`/`SubFocusUp` bind `down`/`up` (`keys.go:121,125`) and
`MoveDown`/`MoveUp` bind `down,j`/`up,k` (`keys.go:81,85`). They are disambiguated
only by which pane is focused. This is currently correct because `handleSearchBarKey`
and the `FocusResults` arm are mutually exclusive — but `j`/`k` are *also* bound to
results movement, and in the search bar `j`/`k` are forwarded as literal text
(`app.go:480`). The overloaded-binding scheme is a latent foot-gun: a future
reviewer adding a `down`-handling branch to the shared pre-switch (`app.go:363-378`)
would silently break sub-focus. Not a live bug, but the binding map is doing
double duty without a guard.

**Fix:** Document the focus-context invariant at the binding definitions, or split
the bindings so `down`/`up` are not reused across two semantic actions. At minimum
add a comment at `keys.go:80` noting `MoveDown/Up` must never be matched in the
focus-independent pre-switch.

### WR-06: Corrupt-recovery `.bak` rename failure is silently ignored AND the corrupt file remains, so every launch re-warns and never recovers

**File:** `internal/workspace/store.go:82-88`

**Issue:** `backupCorrupt` is best-effort: `_ = os.Rename(p, bak)` ignores the
error. The corrupt-recovery contract (return `corrupt=true`, file moved to `.bak`)
holds only if the rename succeeds. If the rename fails (e.g. read-only dir, or the
`.bak` target is itself unwritable), the corrupt `default.toml` stays in place.
On the *next* launch the same file is read, fails strict decode again, and the
user is warned again — a permanent stuck state with no signal that recovery never
happened. Additionally, because `Load` returns `corrupt=true` regardless of
whether the backup actually moved, the in-app message claims the file "was backed
up to default.toml.bak and reset to defaults" (`app.go:163`) even when it was not.

**Fix:** Capture the rename error and reflect reality. Either propagate a distinct
signal when backup fails (so the message can say "could not back up the corrupt
file") or, at minimum, only claim a successful backup when the rename returned nil.
Consider falling back to truncating/overwriting via the atomic writer if rename is
impossible, so the next launch is clean.

## Info

### IN-01: `Save` does not sync/fsync the parent directory after atomic rename

**File:** `internal/workspace/store.go:37-46`

**Issue:** `renameio.WriteFile` fsyncs the temp file and renames atomically, which
protects file *contents*. On most filesystems the directory entry for the rename
is not guaranteed durable without an fsync of the containing directory. For a
config file this is acceptable (the spec's data-safety bar is "no half/0-byte
file", which atomic rename satisfies), so this is informational, not a defect.

**Fix:** None required for config-file durability. Noted for completeness given the
"never destroy data silently" emphasis.

### IN-02: `clampCursor` has a redundant second `< 0` check

**File:** `internal/panes/foldersmodal.go:93-103`

**Issue:** The final `if m.cursor < 0` (lines 100-102) re-clamps after the
`m.cursor > len(m.folders)-1` branch (which can set cursor to `-1` when the list is
empty). The logic is correct but reads as defensive duplication.

**Fix:** Reorder to clamp the upper bound first, then the lower bound once:

```go
if m.cursor > len(m.folders)-1 { m.cursor = len(m.folders) - 1 }
if m.cursor < 0 { m.cursor = 0 }
```

### IN-03: `EndFile` is a documented no-op carrying unused parameters

**File:** `internal/panes/results.go:157`

**Issue:** `EndFile(path string, n int) { _ = path; _ = n }` is dead behavior kept
only so the call site "reads naturally." It is intentional per the comment, but it
is dead code that a future reader may mistake for an incomplete implementation.

**Fix:** Either implement per-file counts or drop the method and the call. If kept,
the existing comment is adequate.

### IN-04: Status message uses the same accent style for errors and the corrupt notice

**File:** `internal/app/app.go:163,315,723`

**Issue:** Both the save-error notice and the corrupt-config notice render through
`m.styles.ModalError` (AccentCyan + bold). Cyan reads as an accent, not a warning,
so a genuine save failure is visually indistinguishable from an informational
notice. Minor UX/quality point, not a correctness bug.

**Fix:** Consider a distinct error/warning color role for save failures vs the
informational corrupt notice.

---

_Reviewed: 2026-06-24_
_Reviewer: Claude (gsd-code-reviewer)_
_Depth: standard_
