---
phase: 05-replace-engine
plan: 03
subsystem: replace-apply
tags: [go, renameio, udiff, sha256, toctou, atomic-write, confirm-modal, bubbletea, tdd]

# Dependency graph
requires:
  - phase: 05-replace-engine
    plan: 01
    provides: "replace engine — FileEdits{Path,Edits,Hash} contract, Hash (sha256 TOCTOU identity), ReplaceDoneMsg, DiffExcluded themed style; udiff.ApplyBytes on the SAME edits (preview==apply, RPL-03)"
  - phase: 05-replace-engine
    plan: 02
    provides: "m.latestEdits ([]replace.FileEdits with per-file Hash), inline [old][new] diff (SetDiff/HasDiff/MatchPaths), deriveNow off-loop Cmd — the exact batch this plan applies"
  - phase: 04-workspace-persistence
    provides: "renameio atomic-write precedent (store.go renameio.WriteFile + injectable renameFn seam), modalOpen/handleModalKey overlay pattern, statusMsg surface, saveFn seam"
  - phase: 03-preview-pane
    provides: "binary/non-UTF8 gate (!utf8.Valid || NUL) reused verbatim for D-14 skip"
provides:
  - "ApplyFile/ApplyBatch (internal/replace/apply.go): atomic renameio write + WithExistingPermissions (RPL-07 EOL/mode preserve), sha256 TOCTOU re-check (D-11 skip-never-overwrite), binary auto-skip (D-14), udiff.ApplyBytes on the SAME edits (RPL-03 preview==apply), injectable writeFn seam"
  - "Results per-match/per-file exclude: included bool per Row + ExcludeMatch()/ExcludeFile() (walk-to-header) + IncludedFileEdits() projection (RPL-04/D-09); excluded rows stay visible struck+faint via injected DiffExcluded"
  - "Confirm Replace modal (internal/panes/confirmmodal.go): counts + skip-list render reusing Styles.Modal, returns a STRING (app centers via lipgloss.Place); modalKind discriminator (modalNone|modalFolders|modalConfirm); applyFn seam + ReplaceAll wiring (RPL-05/D-03)"
  - "x/X exclude + replace-all CTA keybindings"
affects: [05-04-undo, 05-05-focus-mouse-results]

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "Atomic destructive write mirrors store.go: var writeFn = renameio.WriteFile(path, data, perm, WithExistingPermissions()) injectable seam; WithExistingPermissions copies the real mode so 0o644 is only the absent-target fallback (RPL-07)"
    - "TOCTOU guard: re-hash on-disk bytes at apply time and compare to the derive-time FileEdits.Hash; mismatch returns a skip signal and NEVER calls writeFn (D-11)"
    - "Raw-byte splice on apply: udiff.ApplyBytes operates on the RAW file bytes — no strings.Split/Join on \\n in the write path, so CRLF/BOM/trailing-newline state outside edited spans is preserved (Pitfall 5)"
    - "modalKind discriminator replaces the single modalOpen bool so the confirm modal captures every key except ctrl+c/esc and routes BEFORE the pane-cycle switch (OQ2)"
    - "applyFn seam mirrors saveFn — ApplyBatch fires off the Update loop only on Enter; teatest asserts no write before confirm"

key-files:
  created:
    - internal/replace/apply.go
    - internal/replace/apply_test.go
    - internal/panes/confirmmodal.go
  modified:
    - internal/panes/results.go
    - internal/app/app.go
    - internal/app/keys.go

key-decisions:
  - "ApplyFile returns (applied bool, skipReason string, err error): the binary gate and TOCTOU mismatch return a skip signal (never an error, never a write); ApplyBatch classifies each result into OK / SkippedTOCTOU / SkippedBinary / Errors for the ReplaceDoneMsg"
  - "The binary predicate is reused VERBATIM from preview/load.go (!utf8.Valid(b) || bytes.IndexByte(b,0)>=0) so a file the preview pane would refuse to render as text is never overwritten as text (D-14)"
  - "writeFn is a package-level injectable seam (default renameio.WriteFile + WithExistingPermissions) so apply tests capture written bytes / mode without touching real disk, mirroring store.go's renameFn discipline"
  - "Exclude is opt-out: every match Row defaults included==true on construction; ExcludeFile walks to the owning rowFile header exactly like ToggleCollapse and flips all its match rows together; excluded rows STAY in visibleRows() (unlike collapse) rendered struck+faint via the injected Styles.DiffExcluded — no raw literal in results.go (SC-5)"
  - "IncludedFileEdits projects only included matches into the per-file edit set handed to ApplyBatch so excluded edits are dropped from the applied set (RPL-04)"
  - "The single modalOpen bool became a modalKind enum (modalNone|modalFolders|modalConfirm); confirm capture routes before the pane-cycle switch so the modal swallows all keys except ctrl+c (quit) and esc (cancel), and Enter fires ApplyBatch via the applyFn seam"
  - "The confirm modal renders a STRING and NEVER self-places (mirrors foldersmodal.go); the app centers it via lipgloss.Place — skip lists (TOCTOU/binary counts) surface BEFORE any write so the user sees what will be skipped"

patterns-established:
  - "Pattern: every destructive write goes through ONE atomic path (writeFn→renameio), ONE identity guard (sha256 TOCTOU), and ONE explicit confirm gate — 'never destroy data silently' enforced in code"
  - "Pattern: modalKind discriminator for multiple centered overlays sharing the same pre-pane-cycle capture + lipgloss.Place render"
  - "Pattern: included-projection (IncludedFileEdits) decouples the visible result rows from the edit set actually applied"

requirements-completed: [RPL-03, RPL-04, RPL-05, RPL-07]

# Metrics
duration: ~22min
completed: 2026-06-25
---

# Phase 5 Plan 03: Apply + Confirm + Exclude Summary

**The project's first destructive surface, made safe: an atomic `ApplyFile`/`ApplyBatch` engine writes the previewed diff byte-for-byte (`udiff.ApplyBytes` on the SAME edits, RPL-03) through `renameio` with `WithExistingPermissions` (EOL/mode preserved, RPL-07), re-hashes each file at apply time to skip anything changed on disk (D-11) or binary (D-14), per-match/per-file exclude trims the batch (RPL-04/D-09), and a mandatory `Confirm Replace` modal gates every write behind an explicit Enter (RPL-05/D-03) — nothing reaches disk before the user confirms.**

## Performance

- **Duration:** ~22 min
- **Tasks:** 3 (Tasks 1-2 TDD RED → GREEN; Task 3 a blocking human-verify checkpoint, now approved)
- **Files modified:** 6 (3 created, 3 modified)

## Accomplishments

- **RPL-07/D-11/D-14/RPL-03 apply engine (`internal/replace/apply.go`):** `ApplyFile(fe FileEdits)` reads the file, applies the binary gate (`!utf8.Valid(b) || bytes.IndexByte(b,0)>=0` → skip "binary", D-14), re-hashes the on-disk bytes and compares to `fe.Hash` (mismatch → skip "toctou", **never writes**, D-11), runs `udiff.ApplyBytes(b, fe.Edits)` on the RAW bytes (the same edits the preview rendered — preview==apply, RPL-03; no line re-join, no CRLF normalization), then writes via the injectable `writeFn` seam (default `renameio.WriteFile(path, result, 0o644, renameio.WithExistingPermissions())` — the real mode is copied, 0o644 is only the absent-target fallback, RPL-07). `ApplyBatch` loops included files and classifies each result into `OK / SkippedTOCTOU / SkippedBinary / Errors` for the `ReplaceDoneMsg`.
- **RPL-04/D-09 per-match / per-file exclude (`internal/panes/results.go`):** `Row` gained `included bool` (default true on construction — opt-out, D-09). `ExcludeMatch()` flips the cursor's match row; `ExcludeFile()` walks back to the owning `rowFile` header (mirrors `ToggleCollapse`) and flips all its match rows together. Excluded rows **stay visible** in `visibleRows()` rendered with the injected `Styles.DiffExcluded` (Strikethrough+Faint over BorderMuted — owned by Plan 05-01, consumed here, no raw literal). `IncludedFileEdits` projects only included matches into the per-file edit set handed to `ApplyBatch`. `x`/`X` bindings added with help `x exclude · X exclude file`.
- **RPL-05/D-03 confirm gate (`internal/panes/confirmmodal.go` + `internal/app/app.go`):** the `Confirm Replace` modal builds `[]string` rows (title via `FieldLabelActive`, `Replace {matchCount} matches in {fileCount} files?`, TOCTOU/binary skip lines when non-zero, hints `⏎ apply · esc cancel` via `Banner`), `JoinVertical`, wrapped in `Styles.Modal` — it returns a STRING and never self-places. The single `modalOpen bool` became a `modalKind` enum (`modalNone|modalFolders|modalConfirm`) routed BEFORE the pane-cycle switch so the confirm modal captures every key except `ctrl+c` (quit) and `esc` (cancel). The replace-all CTA gathers the included edit set (Task 2 projection), opens the modal, and ONLY on Enter fires the `ApplyBatch` tea.Cmd off the Update loop via an injectable `applyFn` seam (mirrors `saveFn`); the returned `ReplaceDoneMsg` surfaces through the existing `statusMsg` line.

## Task Commits

1. **Task 1: Apply engine (atomic / TOCTOU / binary / preview==apply)** — RED `310c912` (test) → GREEN `64cc858` (feat)
2. **Task 2: Per-match / per-file exclude** — RED `7480464` (test) → GREEN `5314252` (feat)
3. **Task 3: Confirm modal + replace-all → apply wiring** (blocking human-verify) — RED `e86073f` (test, no-write-before-Enter gate) → GREEN `5773cee` (feat). Session paused at the checkpoint (`71eec02` docs session); now **approved**.

**Plan metadata:** committed separately (docs: complete plan)

## Files Created/Modified

- `internal/replace/apply.go` — `ApplyFile`/`ApplyBatch`; binary gate (D-14), sha256 TOCTOU re-check vs `fe.Hash` (D-11), `udiff.ApplyBytes` raw-byte splice (RPL-03), injectable `writeFn` seam wrapping `renameio.WriteFile(... WithExistingPermissions())` (RPL-07); per-result `OK/SkippedTOCTOU/SkippedBinary/Errors` classification.
- `internal/replace/apply_test.go` — AtomicPreserve (CRLF kept, 0o755 mode preserved, trailing-newline state), TOCTOU skip (mutate bytes between derive-hash and apply → no write), BinarySkip (NUL byte → no write), PreviewApply parity, `writeFn` override capturing written bytes.
- `internal/panes/confirmmodal.go` — `Confirm Replace` modal render (counts + skip lists + hints) reusing `Styles.Modal`; returns a STRING.
- `internal/panes/results.go` — `Row.included bool` (default true); `ExcludeMatch()`/`ExcludeFile()` (header-walk like ToggleCollapse); `IncludedFileEdits()` projection; excluded render via injected `DiffExcluded`; excluded rows remain in `visibleRows()`.
- `internal/app/app.go` — `modalKind` discriminator (`modalNone|modalFolders|modalConfirm`); confirm capture routed before the pane-cycle switch; `applyFn` seam (default `replace.ApplyBatch`); replace-all CTA gathers included edits → opens modal → Enter fires `ApplyBatch` off-loop; `ReplaceDoneMsg` → `statusMsg`; confirm modal centered via `lipgloss.Place` gated on `modalKind == modalConfirm`.
- `internal/app/keys.go` — `x`/`X` exclude bindings + replace-all CTA binding; ShortHelp/FullHelp entries.

## Decisions Made

- **One atomic path, one guard, one gate:** every write flows through `writeFn`→`renameio` (atomic temp-then-rename), past one sha256 TOCTOU check, behind one Enter-gated confirm modal — the "never destroy data silently" constraint enforced structurally, not by convention.
- **Skip signals, not errors:** binary and TOCTOU outcomes return a skip reason (never an error, never a write); `ApplyBatch` classifies them so the UI reports what it left alone without aborting the rest of the batch.
- **Opt-out exclude on a visible row:** excluded matches stay in `visibleRows()` (unlike collapse which removes them) so the user always sees what is being left out, struck+faint; the `IncludedFileEdits` projection is the single source of truth for what `ApplyBatch` actually applies.
- **modalKind over a second bool:** rather than a parallel `confirmOpen bool`, the single `modalOpen` became an enum so future overlays share one pre-pane-cycle capture + one `lipgloss.Place` render path.

## Deviations from Plan

### Auto-fixed Issues

None — the plan executed as written. Tasks 1 and 2 were correctly RED (undefined symbols) after their test commits and turned fully GREEN with the implementation; Task 3's confirm-gate teatest (no `applyFn` call before Enter, exactly one after) passed without rework.

**Total deviations:** 0
**Impact on plan:** None. No scope creep.

## Issues Encountered

None. Each TDD task's RED was a genuine compile/assertion failure before implementation. The blocking human-verify checkpoint (Task 3) paused the session as designed; the human has since approved the visual/interaction gate (modal copy, esc=no-write / Enter=apply, skipped-file report).

## TDD Gate Compliance

- Task 1: RED `310c912` (`test`) → GREEN `64cc858` (`feat`)
- Task 2: RED `7480464` (`test`) → GREEN `5314252` (`feat`)
- Task 3: RED `e86073f` (`test`) → GREEN `5773cee` (`feat`)

No REFACTOR commits were needed (implementations were minimal). Each RED was confirmed failing before the corresponding GREEN.

## Threat Model Coverage

- **T-05-01 (torn/partial write mid-replace):** mitigated — `renameio` atomic temp-then-rename via `writeFn`; no `os.WriteFile`/direct overwrite anywhere in the apply path.
- **T-05-02 (TOCTOU — file edited between preview and apply):** mitigated — sha256 re-check at apply vs derive-time `Hash`; skip-and-report, never overwrite (D-11), asserted by the TOCTOU test (no write on mismatch).
- **T-05-07 (permission/mode drift on rewrite):** mitigated — `renameio.WithExistingPermissions()` copies the original mode (RPL-07), asserted by the 0o755 AtomicPreserve case.
- **T-05-08 (corrupting a binary mistaken for text):** mitigated — `!utf8.Valid || NUL` gate auto-skips binary (D-14), asserted by BinarySkip.
- **T-05-09 (silent write without consent):** mitigated — mandatory `Confirm Replace` modal; `ApplyBatch` fires ONLY on Enter (RPL-05/D-03); the confirm-gate teatest asserts no pre-confirm write.
- **T-05-SC (package-manager installs):** n/a — no new third-party package; all deps vetted in the committed go.sum.

## User Setup Required

None — no new dependencies. `ripgrep` remains the only runtime dependency (unchanged).

## Next Phase Readiness

- Plan 05-04 (undo) snapshots original bytes before `ApplyBatch` writes and restores them through the SAME `writeFn` atomic path; the `ReplaceDoneMsg.OK` set identifies which files were written and are therefore undoable (D-12/D-13).
- The `included`/`ExcludeMatch`/`ExcludeFile`/`IncludedFileEdits` seams and the `modalKind` confirm overlay are in place for the later UX-folding plans (05-05/05-06).
- No blockers. Full suite (`go test ./...`) and `go build ./...` green; `go vet ./...` clean.

## Self-Check: PASSED

- FOUND: internal/replace/apply.go (ApplyFile/ApplyBatch, WithExistingPermissions, TOCTOU, binary skip)
- FOUND: internal/replace/apply_test.go (AtomicPreserve/TOCTOU/BinarySkip/PreviewApply)
- FOUND: internal/panes/confirmmodal.go (Confirm Replace modal)
- FOUND: internal/panes/results.go (ExcludeMatch/ExcludeFile/IncludedFileEdits/DiffExcluded)
- FOUND: internal/app/app.go (modalKind/applyFn/ReplaceDoneMsg wiring)
- FOUND: internal/app/keys.go (x/X exclude + replace-all bindings)
- FOUND: commit 310c912, 64cc858 (Task 1)
- FOUND: commit 7480464, 5314252 (Task 2)
- FOUND: commit e86073f, 5773cee (Task 3)

---
*Phase: 05-replace-engine*
*Completed: 2026-06-25*
