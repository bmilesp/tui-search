---
phase: 04-workspace-persistence
plan: 03
subsystem: workspace-restore-on-launch
tags: [persistence, restore, auto-run, corrupt-notice, launch-wiring, no-cwd-default]
requires:
  - "internal/workspace.Load (Workspace, bool, error) — strict load + .bak recovery (Plan 01)"
  - "internal/workspace.ReValidate + Workspace + LastSearch (Plan 01)"
  - "internal/app.New + Init + launchSearch + corrupt/statusMsg surface (Plan 02)"
  - "internal/panes.SearchBar Set*/Toggle*/Query setters (restore seam)"
  - "internal/config.ConfigDir (XDG load/save dir)"
provides:
  - "app.New(s, ws, dir, corrupt) — paths seeded from ws.Folders (no CWD default, D-04)"
  - "searchbar restore: query/globs/toggles from ws.LastSearch (D-06)"
  - "Init auto-run gate: launchSearch iff len(paths)>0 && query!=\"\" (D-07)"
  - "corrupt-config status notice surfaced on launch (D-09)"
  - "main.go workspace.Load → app.New launch wiring (drops the [\".\"] seed)"
affects:
  - "Phase 5+ launch consumes the restored paths/query; the corrupt notice surface is now exercised"
tech-stack:
  added: []
  patterns:
    - "restore in New via existing Set*/Toggle* setters; false toggle needs no call (flip-only API)"
    - "Init auto-run gated on both folders AND query (no implicit-CWD, no stale-query exposure)"
    - "non-fatal Load ioErr at the CLI; corrupt surfaced in-app via the corrupt flag (D-09)"
key-files:
  created: []
  modified:
    - "main.go"
    - "internal/app/app.go"
    - "internal/app/app_test.go"
    - "internal/app/results_nav_test.go"
    - "internal/app/results_stream_test.go"
    - "internal/app/toggles_test.go"
decisions:
  - "D-04: paths seeded directly from ws.Folders; the [\".\"] CWD default removed from BOTH main.go and app.New"
  - "D-06: searchbar restore via Set*/Toggle* — a false toggle needs no call (searchbar defaults all-false)"
  - "D-07: Init auto-runs the restored search only when folders AND a non-empty query both exist"
  - "D-08: folders modal seeded with ReValidate(ws.Folders) so the first open already flags missing"
  - "D-09: corrupt Load → in-app status notice on launch; main.go ignores the non-fatal ioErr (never a CLI crash)"
metrics:
  duration: 6m
  tasks: 2
  files: 6
  completed: 2026-06-24
---

# Phase 04 Plan 03: Restore-on-Launch Summary

Closed the workspace round-trip: `main.go` now loads the persisted workspace before the TUI starts and hands `(styles, ws, dir, corrupt)` to a re-signatured `app.New`, which seeds the search paths directly from the saved folders (the implicit `["."]` CWD default is gone from both call sites — D-04), restores the searchbar's last query/globs/toggles (D-06), seeds the folders modal with re-validated folders so the first open already flags missing ones (D-08), surfaces the corrupt-config notice on the status line (D-09), and auto-runs the restored search via `Init` only when both folders and a non-empty query exist (D-07). A user who added folders and ran a search now lands back in their results on relaunch; a corrupt config degrades to a clean empty workspace with a visible warning instead of crashing. This completes PERS-02 (saved state) and PERS-03 (restore).

## What Was Built

- **`app.New` signature change (app.go)** — `New(s theme.Styles, ws workspace.Workspace, dir string, corrupt bool) Model`. Seeds `paths: ws.Folders` directly (the `if len(paths)==0 { paths=["."] }` fallback is deleted — empty stays empty, D-04). Stores `configDir: dir` and `corrupt: corrupt`. Restores the searchbar last-search state (D-06): `SetQuery` / `SetInclude(strings.Join(...," "))` / `SetExclude(...)`, and flips each toggle (`ToggleCase`/`ToggleWord`/`ToggleRegex`) only when the corresponding LastSearch bool is `true` (the searchbar defaults all-false, so a false value needs no call). Seeds the folders modal with `workspace.ReValidate(ws.Folders)` (D-08). When `corrupt`, sets the initial `statusMsg` to the UI-SPEC corrupt notice (rendered in AccentCyan above the help bar by the Plan 02 View code, OQ-3). Removed the now-unused `internal/config` import (the dir is passed in, no longer resolved inside `New`).
- **`Init` auto-run gate (app.go)** — replaced `return nil` with the D-07 gate: `if len(m.paths) > 0 && m.searchbar.Query() != "" { return m.launchSearch() }; return nil`. Auto-run is therefore impossible with empty folders or an empty query — no implicit-CWD search (T-04-12), no stale query against unexpected roots (T-04-13 accept-disposition rationale: restoring the user's own prior state).
- **`main.go` launch wiring** — `EnsureRipgrep()` preflight stays FIRST and untouched. `_ = config.ConfigDir()` → `dir := config.ConfigDir()`. Added `ws, corrupt, _ := workspace.Load(dir)` (ioErr non-fatal — a corrupt/fresh load already yields a usable `Default()`; corruption is surfaced in-app, never at the CLI per D-09). `tea.NewProgram(app.New(styles, []string{"."}))` → `tea.NewProgram(app.New(styles, ws, dir, corrupt))`. Added the `tui-search/internal/workspace` import. No `["."]` fallback anywhere.
- **Tests (app_test.go)** — `TestRestoreSearchState` (query/globs/toggles restore from a populated LastSearch, with a false toggle staying false), `TestRestoreAutoRun` (three subtests: folders+query fires the startSearch spy once; empty folders fires zero; empty query fires zero), `TestEmptyWorkspaceNoCWD` (empty workspace yields `len(m.paths)==0`). Added a `newRestoreModel` helper that injects the save + startSearch spies. Updated `newTestModel`/`newUnitModel` and the three sibling test files' `New` call sites to the new signature so the whole package compiles.

## Tasks

| Task | Name | Commit | Files |
|------|------|--------|-------|
| RED  | failing restore-on-launch tests | 1cfe028 | app_test.go |
| 1    | app.New signature — seed paths, restore searchbar, auto-run gate | 8b96623 | app.go, app_test.go, results_nav_test.go, results_stream_test.go, toggles_test.go |
| 2    | main.go launch wiring — load workspace, pass to app.New | b05fa1f | main.go |

## Verification

- `GO111MODULE=on GOTOOLCHAIN=auto go test ./...` — full suite green (app, panes, theme, workspace, preview, search, preflight).
- `GO111MODULE=on GOTOOLCHAIN=auto go vet ./...` — clean across the whole module.
- `GO111MODULE=on GOTOOLCHAIN=auto go build ./...` — whole module builds.
- `grep -c '"\."' main.go internal/app/app.go` — both return 0 (no implicit CWD default remains).
- `grep -c 'workspace.Load' main.go` — 1.
- Launch ordering: `EnsureRipgrep()` (main.go:29) precedes `workspace.Load(dir)` (main.go:45).

All commands run with `GO111MODULE=on GOTOOLCHAIN=auto` per project memory (local Go 1.22.2 vs go.mod go 1.25.0).

## Deviations from Plan

One Rule-3 blocking-issue fix, otherwise the plan executed as written:

1. **[Rule 3 - Blocking] Updated three sibling app test files for the new `New` signature.** Changing `New`'s signature broke compilation of `results_nav_test.go`, `results_stream_test.go`, and `toggles_test.go` (each called `New(styles, []string{"."})`). The plan's `<action>` for Task 1 only named `app_test.go`'s `newTestModel`, but the package cannot compile (and thus the new tests cannot run) while sibling files reference the old signature. Fixed each to `New(styles, workspace.Workspace{Folders: []string{"."}}, t.TempDir(), false)` — preserving the prior `paths=["."]` behavior those tests depend on — and added the `tui-search/internal/workspace` import to each. No behavior change to the tests' assertions. Commit 8b96623.

Also removed the now-unused `internal/config` import from `app.go` (the dir is passed into `New` instead of resolved inside it) — required for `go vet`/build to pass; a mechanical consequence of the signature change, not a behavior change.

## TDD Gate Compliance

RED → GREEN gates present in git log:
- RED: `test(04-03): add failing restore-on-launch tests` (1cfe028) — failed to compile against the old `New` signature (the intended RED for a signature-change feature).
- GREEN: `feat(04-03): app.New seeds paths from workspace...` (8b96623) and `feat(04-03): main.go loads workspace...` (b05fa1f).
No REFACTOR commit was needed.

## Threat Surface

No new threat surface beyond the plan's `<threat_model>`. All dispositions honored:
- **T-04-11** (corrupt config crashing launch — mitigate): `main.go` ignores the non-fatal `Load` ioErr; a corrupt file yields `Default()` + the corrupt flag, and the app starts clean with the status notice (D-09). Startup never crashes on a bad file.
- **T-04-12** (restored paths point to removed dirs — mitigate): `ReValidate` flags (never prunes) missing folders on the modal seed (D-08); the empty/invalid-paths guard (`launchSearch` short-circuits on `len(paths)==0`, Plan 02) plus the no-CWD seed (D-04) prevent an unintended CWD-wide search.
- **T-04-13** (auto-running a stale query — accept): auto-run is gated on folders AND a non-empty query both present (D-07); restoring the user's own prior session state is intended, not new exposure.
- **T-04-SC** (no new package installs — n/a): this plan only wires existing code; no new dependencies.

## Known Stubs

None. The `corrupt` flag — a forward seam carried false through Plan 02 — is now genuinely driven by `workspace.Load` in `main.go` and renders the status notice when true (D-09). No placeholder data flows to the UI.

## Self-Check: PASSED

- main.go (workspace.Load → app.New wiring) — FOUND
- internal/app/app.go (New(s, ws, dir, corrupt) + Init auto-run gate) — FOUND
- internal/app/app_test.go (TestRestoreSearchState/TestRestoreAutoRun/TestEmptyWorkspaceNoCWD) — FOUND
- Commit 1cfe028 — FOUND
- Commit 8b96623 — FOUND
- Commit b05fa1f — FOUND
