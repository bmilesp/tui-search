---
phase: 04-workspace-persistence
plan: 02
subsystem: workspace-management-ui
tags: [modal, capture-fsm, autosave, debounce, quit-flush, empty-paths-guard, tab-completion]
requires:
  - "internal/workspace.Save (atomic writer, Plan 01)"
  - "internal/workspace.ReValidate + FolderState (flag-not-prune, Plan 01)"
  - "internal/workspace.Workspace + LastSearch (schema, Plan 01)"
  - "internal/config.ConfigDir (path-only XDG seam, Phase 1)"
  - "charm.land/bubbles/v2/textinput (built-in suggestions)"
  - "charm.land/lipgloss/v2 (Place overlay)"
provides:
  - "panes.FoldersModal — reusable centered modal: folder list + missing flags + add input with tab-completion + inline error"
  - "app modalOpen capture FSM + handleModalKey (capture before pane-cycle)"
  - "app saveFn seam + saveNow/scheduleSave (one writer, two triggers: immediate D-11 + debounced D-10)"
  - "app quit-flush via tea.Sequence(saveNow, Quit) (D-10/OQ-2)"
  - "app empty-paths short-circuit + results.ShowEmptyPrompt (D-04)"
  - "theme.Styles Modal/Missing/ModalError roles"
affects:
  - "Plan 03 (restore-on-launch) builds on the saveFn seam, snapshotWorkspace, the empty-paths guard, and corrupt/statusMsg surface; will change New's signature to take ws+dir+corrupt"
tech-stack:
  added: []
  patterns:
    - "centered modal overlay via lipgloss.Place over the composed body (RESEARCH Pattern 1)"
    - "modal-capture FSM branch placed before pane-cycle routing (Pitfall 4)"
    - "one atomic Save reached by two triggers: tea.Tick debounce (typing, D-10) + direct immediate calls (discrete actions, D-11), token-guarded like searchEpoch"
    - "quit-flush via tea.Sequence(saveNow, Quit) so a half-typed query survives immediate quit (D-10/OQ-2)"
    - "full-path textinput suggestions (filepath.Join) — not basenames (Pitfall 2)"
    - "saveFn injectable seam (mirrors startSearchFn) for disk-free save-trigger tests"
key-files:
  created:
    - "internal/panes/foldersmodal.go"
    - "internal/panes/foldersmodal_test.go"
  modified:
    - "internal/theme/styles.go"
    - "internal/app/app.go"
    - "internal/app/keys.go"
    - "internal/app/app_test.go"
    - "internal/panes/results.go"
decisions:
  - "D-01: folders managed in a centered modal overlay (lipgloss.Place), not a persistent column"
  - "D-02: add-folder uses textinput built-in suggestions; suggestions are FULL dir paths (Pitfall 2)"
  - "D-03: add validated via os.Stat + IsDir; invalid path → inline error, not appended; valid → filepath.Abs"
  - "D-04: empty folder list short-circuits before rg (ShowEmptyPrompt), no implicit CWD search"
  - "D-08: folders re-validated on modal open (ReValidate) → missing flag, never pruned"
  - "D-10: continuous typing debounced (250ms tea.Tick, token-guarded); ctrl+c flushes pending via tea.Sequence(saveNow, Quit)"
  - "D-11: folder add/remove + toggle flips save immediately (no debounce); both paths funnel through one saveNow writer"
  - "OQ-3: transient statusMsg field rendered above the help bar in AccentCyan for save errors / corrupt notice"
  - "configDir defaults to config.ConfigDir() inside New this plan; Plan 03 will pass it in alongside ws+corrupt"
metrics:
  duration: 7m
  tasks: 2
  files: 7
  completed: 2026-06-24
---

# Phase 04 Plan 02: Folders Modal + Save Plumbing Summary

Delivered the project's first modal overlay (the folders dialog) and the dual save-trigger plumbing: pressing `f` opens a centered `lipgloss.Place` modal that captures all keys before the pane-cycle router, lists folders with on-open missing flags, and adds/removes validated directories that persist immediately and re-seed the search scope. Continuous query/glob typing debounces through a 250ms `tea.Tick`; discrete actions write immediately; both funnel through one injectable `saveFn`. `ctrl+c` flushes a pending debounced save via `tea.Sequence(saveNow, Quit)` so a half-typed query survives an immediate quit, and an empty workspace short-circuits before rg with an add-a-folder prompt instead of silently searching the CWD.

## What Was Built

- **`panes.FoldersModal` (foldersmodal.go)** — reusable centered modal: `folders []workspace.FolderState` + cursor + `addInput` textinput + inline `errMsg`. `AddCurrent` stats the typed path (`path not found` / `not a directory` inline errors, else `filepath.Abs` + append — D-03), `RemoveSelected` drops the cursor row, `FolderPaths()` is the reseed/snapshot seam (missing flag never escapes — T-04-10). `refreshSuggestions` sets FULL `filepath.Join(dir, name)` directory candidates (Pitfall 2). `View()` renders the `Workspace Folders` title, the `▸`-cursor folder list with ` (missing)` suffixes, the empty-list copy, the add input, the inline error, and the faint hint lines — styled only via injected Styles (zero raw hex).
- **Theme roles (styles.go)** — `Modal` (AccentLavender rounded border + 2/1-cell interior padding), `Missing` and `ModalError` (AccentCyan + bold), each derived from an existing accent (SC-5).
- **Root-model wiring (app.go + keys.go)** — `modalOpen` capture FSM with `handleModalKey` inserted before the pane-cycle switch (Pitfall 4); `OpenFolders`(`f`)/`RemoveFolder`(`x`) bindings; `f` re-validates via `ReValidate` on open (D-08). `saveFn` seam (defaults `workspace.Save`), `scheduleSave` (250ms debounce, token-guarded like `searchEpoch`, D-10), `saveNow` (immediate, off the Update loop), `snapshotWorkspace` (FolderPaths + searchbar last-search). Typing arms the debounce; toggle flips + folder add/remove save immediately (D-11). `ctrl+c` → `tea.Sequence(m.saveNow(), tea.Quit)` (D-10/OQ-2). `launchSearch` short-circuits on `len(m.paths)==0` → `results.ShowEmptyPrompt()` (D-04/Pitfall 1). `View` overlays the modal via `lipgloss.Place` and renders a transient `statusMsg` above the help bar (OQ-3).
- **Results empty-workspace state (results.go)** — new `stateEmptyWorkspace` + `ShowEmptyPrompt()` rendering `No folders in this workspace` / `Press f to add a folder to search.` (D-04).
- **Tests** — panes: `TestAddFolderValidation`, `TestSuggestionSourceFullPaths`, `TestModalViewContents`. app: `TestImmediateSaveOnFolderChange`, `TestDebouncedSave`, `TestQuitFlushesPendingSave`, `TestEmptyFoldersNoSearch`, `TestFoldersModal` (teatest) — all with injected `saveFn` + `startSearchFn` spies so no disk write and no real rg spawn.

## Tasks

| Task | Name | Commit | Files |
|------|------|--------|-------|
| 1 | Folders modal pane — list, tab-completion, add-validation, missing flags | e1d8b01 | foldersmodal.go, foldersmodal_test.go, theme/styles.go |
| 2 | Wire modal into root model — capture FSM, save triggers, quit-flush, empty-paths guard | 1f7de07 | app/app.go, app/keys.go, app/app_test.go, panes/results.go |

## Verification

- `GO111MODULE=on GOTOOLCHAIN=auto go test ./...` — all green (app, panes, theme, workspace, preview, search, preflight).
- `GO111MODULE=on GOTOOLCHAIN=auto go vet ./internal/app/... ./internal/panes/...` — clean.
- `grep -c '#' internal/panes/foldersmodal.go` — 0 (no raw hex, SC-5).
- `grep -c 'tea.Sequence(m.saveNow(), tea.Quit)' internal/app/app.go` — 1 (quit-flush, D-10/OQ-2).
- `grep -c 'lipgloss.Place' internal/app/app.go` — 2 (modal overlay, Pattern 1).
- `grep -c 'ReValidate' internal/app/app.go` — 1 (on-open re-validate, D-08).
- `handleModalKey` is called at app.go:309, before the `NextPane` case at app.go:322 (capture precedes pane-cycle, Pitfall 4).

All commands run with `GO111MODULE=on GOTOOLCHAIN=auto` per project memory (local Go 1.22.2 vs go.mod go 1.25.0).

## Deviations from Plan

Two small, behavior-neutral implementation choices, neither changing the plan's contract:

1. **`configDir` defaults inside `New` rather than being passed in.** The plan kept `New(s, paths)` unchanged this plan (Plan 03 changes the signature), so there is no parameter to receive `configDir`. `New` sets `configDir: config.ConfigDir()` so saves target the correct XDG path today; Plan 03 will pass `dir` (and `ws`/`corrupt`) in and override it. This is the only way to honor both "keep `New(s, paths)`" and "saveNow writes to the real config dir."

2. **Quit-flush test asserts the flush command + drives `saveNow` directly, rather than executing the opaque `tea.Sequence`.** `tea.Sequence`'s internal wrapper message is unexported, so a unit test cannot reliably step it. `TestQuitFlushesPendingSave` asserts ctrl+c returns a non-nil flush command (not a bare `tea.Quit`) AND that the flushed `saveNow()` Cmd writes the half-typed query exactly once through the spy — proving both halves of the D-10 guarantee without depending on bubbletea internals. The production wiring is `tea.Sequence(m.saveNow(), tea.Quit)` (grep-verified).

A modal-key helper (`x`/`Enter`/`Esc`/nav) and the `inTextField` guard (so `f` stays literal while the search bar is focused, opening the modal only from the results/preview panes) were added as Rule 2 correctness additions — without the guard, `f` could not be typed into a query.

## Threat Surface

No new threat surface beyond the plan's `<threat_model>`. All six mitigations are implemented and test-covered:
- **T-04-06** (add-path validation): `AddCurrent` `os.Stat`+`IsDir` gate + `filepath.Abs` (TestAddFolderValidation).
- **T-04-07** (modal key-capture leak): `handleModalKey` placed before pane-cycle; only ctrl+c/esc escape (TestFoldersModal capture).
- **T-04-08** (un-debounced save thrash): one `tea.Tick` per idle window + token guard (TestDebouncedSave).
- **T-04-09** (empty-paths CWD search): `len(m.paths)==0` short-circuits before rg (TestEmptyFoldersNoSearch).
- **T-04-10** (persisting the missing flag): snapshot stores only `FolderPaths()`; missing-ness recomputed by `ReValidate`, never written.
- **T-04-11** (debounced query lost on quit): `tea.Sequence(saveNow, Quit)` flush (TestQuitFlushesPendingSave).

## Known Stubs

- **`corrupt bool` field on Model is wired but always false this plan.** It is set by Plan 03's restore-on-launch (Load → corrupt detection → status notice). This is intentional and documented in the plan (`corrupt is set by Plan 03; default false here`); the `statusMsg` surface that will render it (OQ-3) is fully implemented and exercised by the `saveErrMsg` path. No consumer renders a false `corrupt` flag — it is purely a forward seam for Plan 03.

No data-flow stubs: the modal, save triggers, and empty-paths guard are fully wired keypress→UI→persistence.

## Self-Check: PASSED

- internal/panes/foldersmodal.go — FOUND
- internal/panes/foldersmodal_test.go — FOUND
- internal/theme/styles.go (Modal/Missing/ModalError) — FOUND
- internal/app/app.go (modalOpen, handleModalKey, saveNow, quit-flush, lipgloss.Place) — FOUND
- internal/app/keys.go (OpenFolders/RemoveFolder) — FOUND
- internal/panes/results.go (stateEmptyWorkspace, ShowEmptyPrompt) — FOUND
- Commit e1d8b01 — FOUND
- Commit 1f7de07 — FOUND
