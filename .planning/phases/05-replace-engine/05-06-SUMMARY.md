---
phase: 05-replace-engine
plan: 06
subsystem: folders-scope
tags: [go, bubbletea, focus-routing, folders-modal, search-scope, ripgrep, tdd, verification-feedback]

# Dependency graph
requires:
  - phase: 05-replace-engine
    plan: 05
    provides: "D-15 focus-routing gate (the rule this plan reapplies inside the modal and the scope selector), always-visible sub-focus cycle precedent"
  - phase: 04-workspace-persistence
    provides: "FoldersModal (RemoveSelected/AddCurrent/MoveUp/MoveDown/FolderPaths/AddInputValue), handleModalKey routing, saveNow immediate save, m.paths seeded from FolderPaths"
  - phase: 02-search-core
    provides: "searchbar sub-focus FSM (SubFocusPos enum + renderOrder, SubToggleBar non-textinput precedent), launchSearch / afterControlChange / handleSearchBarKey, search.BuildArgs (SearchOpts.Paths)"
provides:
  - "D-20 folders-modal list-vs-input focus distinction (internal/panes/foldersmodal.go): modalFocus (focusInput|focusList), FocusedList(), ToggleFocus(), InputFocused() — delete gated behind list focus so d/x type literally while the path input is focused"
  - "D-20 app routing (handleModalKey): Tab→ToggleFocus; list-focused d/delete/x→RemoveSelected + reseed paths + saveNow; input-focused d/x forward to the textinput; arrows gated on FocusedList()"
  - "D-21 per-folder search scope (internal/panes/searchbar.go): SubFolderScope sub-focus stop (no textinput, D-15-obedient), scopeFolders/scopeIndex state, ScopePath()/ScopeLabel()/SetScopeFolders()/CycleScope() — All-folders default sentinel"
  - "D-21 scoped search: scopedPaths() feeds SearchOpts.Paths (one folder or all); CycleScope re-runs the search on change when a query exists; scope options reseeded from FolderPaths on launch and on folder add/remove"
affects: []

# Tech tracking
tech-stack:
  added: []
  patterns:
    - "D-15 applied inside a modal: the FoldersModal exposes its focus state (FocusedList) so the APP router decides whether d/x are delete-commands (list focused) or literal text (input focused) — the modal never silently deletes mid-typing"
    - "Non-textinput sub-focus stop: SubFolderScope mirrors SubToggleBar — setSubFocus focuses NO textinput, so the selector reacts to its keys only when sub-focused and stays literal in every text field (D-15)"
    - "All-folders sentinel: scopeIndex 0 == All (ScopePath()==\"\"); index i>0 selects scopeFolders[i-1]; CycleScope wraps via (scopeIndex+1) % (len+1); SetScopeFolders re-clamps on reseed so a removed folder never leaves a dangling scope"
    - "scopedPaths(): if ScopePath()!=\"\" return []string{p} else m.paths — the existing len(paths)==0 short-circuit still blocks an empty-workspace rg run (no implicit-CWD search, D-04)"
    - "scope re-run mirrors toggle-bar: CycleScope returns afterControlChange() (re-run when query != \"\", persist nothing extra — scope is not part of LastSearch)"

key-files:
  created:
    - internal/panes/foldersmodal_focus_test.go
    - internal/panes/searchbar_scope_test.go
    - internal/app/scope_test.go
  modified:
    - internal/panes/foldersmodal.go
    - internal/panes/searchbar.go
    - internal/app/app.go
    - internal/app/keys.go

key-decisions:
  - "D-20: the FoldersModal gains a modalFocus discriminator (focusInput|focusList) defaulting to focusInput (open behavior unchanged — type-a-path-first); ToggleFocus() flips it and Focus()/Blur()es addInput so the cursor only blinks on the live surface; RemoveSelected/AddCurrent/MoveUp/MoveDown stay unchanged primitives — only the focus state + gate are added"
  - "D-20 safety invariant: a delete command is reachable ONLY when FocusedList() is true; while the input is focused d/x fall through to foldersModal.Update so they type literally — the accidental-mid-typing-delete bug is structurally impossible, not merely avoided"
  - "D-20 routing: handleModalKey adds Tab→ToggleFocus; list-focused d/delete/x→RemoveSelected + reseed m.paths + reseed searchbar scope (SetScopeFolders) + saveNow; arrows gated on FocusedList() (input-focused up/down forward to the input)"
  - "D-21: SubFolderScope is declared AFTER SubReplace before subFocusCount (Phase 2 enum values not renumbered) and added to renderOrder after SubToggleBar; setSubFocus case focuses NO textinput (mirrors SubToggleBar) so the selector never swallows literal text (D-15)"
  - "D-21 default is All folders (ScopePath()=='') — no behavior change until the user picks a folder; CycleScope walks All→folder→folder→All; SetScopeFolders re-clamps scopeIndex to [0, len] so an empty list collapses to All-only"
  - "D-21 scoped search: scopedPaths() returns []string{ScopePath()} when a folder is selected else m.paths; CycleScope is bound to space (mirrors the toggle-bar space-to-act precedent) and only fires when SubFolderScope is the sub-focus, staying literal in every text field; scope options seeded in New() from FolderPaths and reseeded on every add/remove"

patterns-established:
  - "Pattern: reapply the D-15 focus rule inside a modal by exposing focus state to the app router rather than letting the modal self-dispatch destructive keys"
  - "Pattern: a non-textinput sub-focus stop (SubToggleBar / SubFolderScope) is the safe home for single-key controls that must coexist with text entry"
  - "Pattern: All-folders sentinel at index 0 with re-clamping reseed keeps a per-folder selector consistent across workspace folder changes"

requirements-completed: [WS-02, WS-03, SRCH-01]

# Metrics
duration: ~iterative
completed: 2026-06-26
---

# Phase 5 Plan 06: Folders-Modal Delete Focus + Per-Folder Search Scope Summary

**Two verification-feedback items closed by reapplying the D-15 focus rule: the folders modal gains a list-vs-input focus distinction so `d`/`x` delete the selected folder only when the LIST is focused and type literally while the path input is focused (Tab toggles) — making the accidental-mid-typing-delete bug structurally impossible (D-20); and the search pane gains an "All folders / <folder>" scope selector as a new non-textinput sub-focus stop that scopes ripgrep's path operands to one workspace folder at a time and re-runs the search on change while staying literal in every text field (D-21).**

## Performance

- **Tasks:** 4 (3 TDD RED→GREEN + 1 blocking human-verify, now approved).
- **Files modified:** 7 (3 created, 4 modified).

## Accomplishments

- **D-20 folders-modal focus distinction (`internal/panes/foldersmodal.go`):** added a `modalFocus` discriminator (`focusInput|focusList`, defaulting to `focusInput` so open behavior is unchanged), with `FocusedList()`, `ToggleFocus()` (flips focus and `Focus()`/`Blur()`es `addInput` so the cursor only blinks on the live surface), and `InputFocused()`. The remove/add/move primitives are untouched — only the focus state and the gate are added. The View hint lines now reflect the model (`tab to folder list · enter to add · esc to close` when the input is focused; `d/del remove · ↑/↓ select · tab to input` when the list is focused), with the live surface emphasized via the injected `FieldLabelActive` (no raw hex, SC-5). Commit `1e483c5` (RED `c6632ec`).
- **D-21 folder-scope selector (`internal/panes/searchbar.go`):** `SubFolderScope` joins the `SubFocusPos` enum after `SubReplace` (Phase 2 values not renumbered) and `renderOrder` after `SubToggleBar`; its `setSubFocus` case focuses NO textinput (mirrors `SubToggleBar`, D-15). Selector state `scopeFolders []string` + `scopeIndex int` (index 0 = "All folders" sentinel) with `SetScopeFolders()` (re-clamps the index on reseed), `CycleScope()` (`(scopeIndex+1) % (len+1)`, wraps), `ScopePath()` (`""` for All else the selected path), and `ScopeLabel()`. Rendered as a one-line `Scope` row under the toggle bar via the existing `label(...)` helper (lavender when sub-focused, injected styles only). Commit `d990f84` (RED `b98c833`).
- **D-20/D-21 app wiring (`internal/app/app.go` + `internal/app/keys.go`):** `handleModalKey` adds `Tab`→`ToggleFocus`; when `FocusedList()` is true, `d`/`delete`/`x` call `RemoveSelected`, reseed `m.paths = FolderPaths()`, reseed the searchbar scope via `SetScopeFolders(FolderPaths())`, and `saveNow()`; while the input is focused those keys fall through to `foldersModal.Update` (literal). Arrows are gated on `FocusedList()`. A `CycleScope` binding (`space`, help `space scope`) fires only when `SubFolderScope` is the sub-focus; `handleSearchBarKey` mirrors the `SubToggleBar` block — `CycleScope()` then `afterControlChange()` (re-run on change when a query exists). A `scopedPaths()` helper feeds `SearchOpts.Paths` (one folder or all), seeded in `New()` from `FolderPaths()` and reseeded on every folder add/remove. Commit `466ef6b` (RED `7899520`).

## Task Commits

1. **Task 1: Folders-modal list-vs-input focus distinction (D-20)** — RED `c6632ec` → GREEN `1e483c5`
2. **Task 2: Folder-scope selector in the search pane (D-21)** — RED `b98c833` → GREEN `d990f84`
3. **Task 3: Wire both into the app — modal Tab/delete routing + scoped search re-run (D-20/D-21)** — RED `7899520` → GREEN `466ef6b`
4. **Task 4: human-verify checkpoint** (now approved) — no new code; full suite + manual walkthrough of the delete-focus fix and per-folder scope.

**Plan metadata:** committed separately (docs: complete plan)

## Files Created/Modified

- `internal/panes/foldersmodal.go` — `modalFocus` discriminator; `FocusedList()`/`ToggleFocus()`/`InputFocused()`; `addInput` Focus/Blur on toggle; focus-aware hint lines; live-surface `FieldLabelActive` emphasis (no raw hex).
- `internal/panes/foldersmodal_focus_test.go` — InputFocusedTypesD / ListFocusedDeletes / TabTogglesFocus.
- `internal/panes/searchbar.go` — `SubFolderScope` enum member + `renderOrder` entry; `setSubFocus` no-textinput case; `scopeFolders`/`scopeIndex`; `SetScopeFolders`/`CycleScope`/`ScopePath`/`ScopeLabel`; `Scope` row in `View`.
- `internal/panes/searchbar_scope_test.go` — ScopeDefaultAll / ScopeCycles / ScopeReseedClamps / ScopeIsSubFocusStop.
- `internal/app/app.go` — `handleModalKey` Tab→ToggleFocus + list-gated d/delete/x→RemoveSelected (reseed paths + scope + saveNow); arrows gated on FocusedList; `scopedPaths()` feeding `SearchOpts.Paths`; `CycleScope` routed in `handleSearchBarKey` with re-run-on-change; scope seeded in `New()` and on folder add/remove.
- `internal/app/keys.go` — `CycleScope` binding (`space`, help `space scope`); ShortHelp/FullHelp entries.
- `internal/app/scope_test.go` — ModalTabAndDelete / ScopeCycleReRuns / ScopeRespectsInputFocus / ScopeSeededOnFolderChange.

## Decisions Made

- **The modal exposes focus, the app routes:** rather than letting the modal self-dispatch `d`/`x`, the modal only exposes `FocusedList()` and the app's `handleModalKey` decides delete-vs-literal — the same D-15 separation used for the main key router, applied inside the overlay. The delete command is reachable only behind list-focus, so the bug is structurally impossible.
- **SubFolderScope mirrors SubToggleBar:** a non-textinput sub-focus stop is the safe home for the single-key scope cycle; it reacts to `space`/arrows only when sub-focused and is literal text everywhere else (D-15).
- **All-folders sentinel + re-clamp:** index 0 is "All" (`ScopePath()==""`), preserving current multi-folder behavior by default; `SetScopeFolders` re-clamps on reseed so a removed folder never leaves a dangling scope, and `scopedPaths()` falls back to `m.paths` for All while the existing `len(paths)==0` short-circuit still blocks an empty-workspace rg run (no implicit-CWD search).
- **Scope is ephemeral:** changing the scope re-runs the search (via `afterControlChange`, only when a query exists) but is NOT persisted as part of `LastSearch` — it is a view-time filter, not workspace state.

## Deviations from Plan

### Auto-fixed Issues

None — the plan executed as written. Each TDD task was correctly RED after its test commit and turned GREEN with the implementation; the full suite stayed GREEN through Task 3.

**Total deviations:** 0
**Impact on plan:** None. No scope creep.

## Issues Encountered

None. The blocking human-verify checkpoint (Task 4) paused the session as designed; the human has since approved the modal delete-focus fix and per-folder scope behavior.

## TDD Gate Compliance

- Task 1: RED `c6632ec` → GREEN `1e483c5`
- Task 2: RED `b98c833` → GREEN `d990f84`
- Task 3: RED `7899520` → GREEN `466ef6b`

No REFACTOR commits were needed. Each RED was a genuine failure before the corresponding GREEN.

## Threat Model Coverage

- **T-05-20 (accidental deletion while typing a path):** mitigated — the D-20 list-vs-input gate; a remove command is reachable only when `FocusedList()` is true, asserted by `InputFocusedTypesD` + `ModalTabAndDelete` (no folder removed mid-typing). This is the regression guard for the reported bug.
- **T-05-21 (wrong/empty search scope):** mitigated — `SetScopeFolders` re-clamps `scopeIndex` on every reseed (`ScopeReseedClamps`); `scopedPaths()` returns all folders for All and the existing `len(paths)==0` short-circuit blocks an empty-workspace run; `ScopeCycleReRuns` asserts `BuildArgs` receives exactly the intended path operands.
- **T-05-22 (scope-cycle key collision):** mitigated — `CycleScope` fires only when `SubFolderScope` is the sub-focus (mirrors the SubToggleBar gate); literal in any text field (`ScopeRespectsInputFocus`).
- **T-05-SC (package-manager installs):** n/a — no new third-party package; all deps vetted in the committed go.sum.

## User Setup Required

None — no new dependencies. `ripgrep` remains the only runtime dependency (unchanged).

## Next Phase Readiness

- Phase 5 (Replace Engine) is functionally complete through this plan: the replace→confirm→apply flow (05-02/05-03) is manually usable (05-05), and the folders-modal delete-focus bug + per-folder search scope are closed here. Undo (05-04) remains the one structural piece tracked separately.
- No blockers. Full `go test ./...` and `go build ./...` green; `go vet ./...` clean.

## Self-Check: PASSED

- FOUND: internal/panes/foldersmodal.go (modalFocus, FocusedList/ToggleFocus/InputFocused)
- FOUND: internal/panes/foldersmodal_focus_test.go (InputFocusedTypesD / ListFocusedDeletes / TabTogglesFocus)
- FOUND: internal/panes/searchbar.go (SubFolderScope, ScopePath/ScopeLabel/SetScopeFolders/CycleScope)
- FOUND: internal/panes/searchbar_scope_test.go (ScopeDefaultAll / ScopeCycles / ScopeReseedClamps / ScopeIsSubFocusStop)
- FOUND: internal/app/app.go (Tab→ToggleFocus, list-gated delete, scopedPaths/ScopePath/SetScopeFolders)
- FOUND: internal/app/keys.go (CycleScope binding)
- FOUND: internal/app/scope_test.go (ModalTabAndDelete / ScopeCycleReRuns / ScopeRespectsInputFocus / ScopeSeededOnFolderChange)
- FOUND: commit c6632ec, 1e483c5 (Task 1 D-20)
- FOUND: commit b98c833, d990f84 (Task 2 D-21)
- FOUND: commit 7899520, 466ef6b (Task 3 wiring)

---
*Phase: 05-replace-engine*
*Completed: 2026-06-26*
