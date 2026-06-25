---
phase: 05-replace-engine
plan: 01
subsystem: replace
tags: [go, regexp, go-udiff, sha256, tdd, lipgloss, theme, diff]

# Dependency graph
requires:
  - phase: 01-foundation
    provides: theme.Theme + theme.Styles factory (SC-5 injected-styles discipline), Miami1984 palette anchors
  - phase: 02-search-core
    provides: epoch-stamped exported tea.Msg contract idiom (internal/search/message.go), pure table-tested engine shape (BuildArgs)
  - phase: 03-preview-pane
    provides: MatchBgDim/MatchBgActive anchor-add precedent, byte-offset coordinate discipline
provides:
  - "internal/replace pure engine: CompilePattern (D-05 gate) + DeriveEdits (D-04/D-06 per-line span+Expand → []udiff.Edit)"
  - "Epoch-stamped typed contract: FileEdits / ReplaceBatchMsg / ReplaceDoneMsg"
  - "sha256 file-identity helper Hash() for the TOCTOU guard (D-11)"
  - "DiffOld/DiffNew palette anchors + DiffOldSpan/DiffNewSpan injected styles"
  - "DiffExcluded injected style (Strikethrough+Faint over BorderMuted) for Plan 05-03 excluded-match render (D-09)"
affects: [05-02-apply-toctou, 05-03-inline-diff-render, 05-04-undo-store]

# Tech tracking
tech-stack:
  added: [github.com/aymanbagabas/go-udiff v0.4.1 (promoted indirect→direct)]
  patterns:
    - "Edits-as-single-source-of-truth: one []udiff.Edit drives preview dry-run AND on-disk write (D-06 preview==apply)"
    - "Per-line Go derive (running absolute byte offset) for ripgrep line-semantics parity (A1)"
    - "Compile-as-gate: regexp.Compile error IS the D-05 replace-block signal; no Rust/RE2 semantic emulation"

key-files:
  created:
    - internal/replace/message.go
    - internal/replace/identity.go
    - internal/replace/derive.go
    - internal/replace/derive_test.go
  modified:
    - internal/theme/theme.go
    - internal/theme/styles.go
    - go.mod

key-decisions:
  - "DeriveEdits derives PER LINE keeping a running absolute byte offset → match set matches rg's line semantics (A1) and the per-line spans fall out for the D-07 inline render"
  - "Edit.New computed once: literal mode passes repl verbatim (no Expand, so literal $ survives); regex mode uses re.Expand against the LINE bytes (loc is line-relative) — same value the write splices (D-06)"
  - "CompilePattern is the only D-05 divergence check — Go RE2 compile success == replace-ability; lookahead/backrefs are rejected, blocking replace while search keeps working"
  - "DiffExcluded reuses the existing BorderMuted anchor (Strikethrough+Faint), introducing NO new raw hex beyond DiffOld/DiffNew (SC-5)"

patterns-established:
  - "Pattern: one []udiff.Edit slice is the single source of truth for preview and apply (provable via two ApplyBytes calls)"
  - "Pattern: per-line derive with whole-file Edit offsets — never reuse rg per-line offsets (Pitfall 2)"

requirements-completed: [RPL-01, RPL-02]

# Metrics
duration: 4min
completed: 2026-06-25
---

# Phase 5 Plan 01: Replace Engine Core Summary

**Pure `internal/replace` engine — per-line `DeriveEdits` + RE2 `CompilePattern` producing one `[]udiff.Edit` slice that provably drives both preview and on-disk write (D-06), plus the sha256 TOCTOU identity helper and the DiffOld/DiffNew/DiffExcluded theme anchors.**

## Performance

- **Duration:** 4 min
- **Started:** 2026-06-25T16:58:46Z
- **Completed:** 2026-06-25T17:02:28Z
- **Tasks:** 2 (TDD RED → GREEN)
- **Files modified:** 7 (5 created, 2 modified)

## Accomplishments

- Pure `internal/replace` engine: `CompilePattern` (D-05 compile-gate) + `DeriveEdits` (per-line span derivation → whole-file `[]udiff.Edit`, D-04/D-06).
- Proved **preview == apply** (D-06): two `udiff.ApplyBytes` calls on the same edits are byte-identical and reproduce the expected fixture.
- Epoch-stamped exported contract (`FileEdits` / `ReplaceBatchMsg` / `ReplaceDoneMsg`) + sha256 `Hash` helper for the TOCTOU guard (D-11).
- Two new themed diff anchors (`DiffOld` red, `DiffNew` green) added in `theme.go` only, exposed as `DiffOldSpan`/`DiffNewSpan` injected styles; `DiffExcluded` (Strikethrough+Faint over BorderMuted) exposed for Plan 05-03 — all with zero raw-hex leakage into panes (SC-5).
- `go-udiff` v0.4.1 promoted from indirect to a direct require; full suite green.

## Task Commits

Each task was committed atomically (TDD RED → GREEN):

1. **Task 1: RED tests + typed contract + identity helper** - `322b55b` (test)
2. **Task 2: DeriveEdits + CompilePattern (GREEN) + theme anchors** - `f45c9c1` (feat)

**Plan metadata:** committed separately (docs: complete plan)

## Files Created/Modified

- `internal/replace/message.go` - Epoch-stamped exported contract: `FileEdits{Path, Edits []udiff.Edit, Hash [32]byte}`, `ReplaceBatchMsg`, `ReplaceDoneMsg`; package doc.
- `internal/replace/identity.go` - `Hash(b []byte) [32]byte` sha256 file-identity for TOCTOU (D-11).
- `internal/replace/derive.go` - `CompilePattern` (D-05 gate) + per-line `DeriveEdits` (D-04 Expand/literal, D-06 whole-file `[]udiff.Edit`).
- `internal/replace/derive_test.go` - Four named tests: `Parity` (A1), `PreviewApply` (D-06), `Expand` (D-04), `DivergenceGuard` (D-05).
- `internal/theme/theme.go` - `DiffOld` (#f38ba8) / `DiffNew` (#a6e3a1) palette anchors (only new raw hex this phase).
- `internal/theme/styles.go` - `DiffOldSpan`/`DiffNewSpan` fg-tint styles + `DiffExcluded` (Strikethrough+Faint over BorderMuted, D-09).
- `go.mod` - `github.com/aymanbagabas/go-udiff` promoted indirect → direct.

## Decisions Made

- **Per-line derive (A1):** `DeriveEdits` walks the file line by line with a running absolute offset and runs `FindAllSubmatchIndex` per line, so the Go match set matches ripgrep's line-oriented count and `^`/`$` behave per line. The `Parity` test asserts the hand-counted occurrence count.
- **`Expand` reads the line, Edit offsets are whole-file:** `loc` from `FindAllSubmatchIndex(line)` is line-relative, so `re.Expand(nil, repl, line, loc)` is correct, while `Edit.Start/End` are translated to whole-file offsets (Pitfall 2 — never reuse per-line offsets in the write coordinate system).
- **Literal mode never calls `Expand`:** a literal `$` in the replacement survives (D-04); only regex mode expands `$1`/`${name}`/`$$`.
- **`DiffExcluded` reuses `BorderMuted`:** no third new anchor — excluded matches reuse the muted context color with strikethrough+faint (SC-5).

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Corrected `$1` capture-group test fixture to `${1}` brace form**
- **Found during:** Task 2 (turning the `Expand` test GREEN)
- **Issue:** The RED test used replacement `$1_AT`. Go's `regexp.Expand` longest-name rule parses bare `$1_AT` as a reference to a group literally named `1_AT` (which does not exist → empty), not group 1 followed by `_AT`. This is documented Go behavior, so the engine was correct and the test fixture was wrong.
- **Fix:** Changed the fixture to `${1}_AT` (braces delimit group 1 from the trailing literal), with an inline comment explaining the longest-name rule. The named-group, `$$`, and literal-mode sub-tests were already correct and unchanged.
- **Files modified:** `internal/replace/derive_test.go`
- **Verification:** `go test ./internal/replace/ -run Expand` passes all four sub-tests.
- **Committed in:** `f45c9c1` (Task 2 commit)

---

**Total deviations:** 1 auto-fixed (1 bug — test-fixture correction)
**Impact on plan:** The fix corrected a test expectation, not engine behavior; the D-04 contract ($1/${name}/$$/literal) is fully exercised. No scope creep.

## Issues Encountered

None beyond the fixture correction above. The package was correctly RED after Task 1 (only `CompilePattern`/`DeriveEdits` undefined) and turned fully GREEN in Task 2.

## TDD Gate Compliance

- RED gate: `322b55b` (`test(05-01)`) — four named tests failing to compile (`undefined: CompilePattern`, `undefined: DeriveEdits`), confirmed via the plan's RED check.
- GREEN gate: `f45c9c1` (`feat(05-01)`) — implementation turns all four tests GREEN.
- REFACTOR gate: not needed (implementation was minimal and clean).

## User Setup Required

None - no external service configuration required. No new third-party package (`go-udiff` was already vetted in the committed `go.sum`; only promoted to a direct require).

## Next Phase Readiness

- The contract layer Plans 02/03/04 consume is locked: `FileEdits`/`ReplaceBatchMsg`/`ReplaceDoneMsg`, `Hash`, `DeriveEdits`, `CompilePattern`, and the diff styles.
- Plan 05-02 (apply/TOCTOU/atomic write) builds on `Hash` + the derived `[]udiff.Edit` (apply = `udiff.ApplyBytes(orig, edits)` then `renameio` atomic write).
- Plan 05-03 (inline diff render) consumes `DiffOldSpan`/`DiffNewSpan`/`DiffExcluded` and the per-line edit spans.
- No blockers. Full suite (`go test ./...`) and `go build ./...` green.

## Self-Check: PASSED

- FOUND: internal/replace/message.go
- FOUND: internal/replace/identity.go
- FOUND: internal/replace/derive.go
- FOUND: internal/replace/derive_test.go
- FOUND: commit 322b55b
- FOUND: commit f45c9c1

---
*Phase: 05-replace-engine*
*Completed: 2026-06-25*
