---
phase: 4
slug: workspace-persistence
status: draft
nyquist_compliant: false
wave_0_complete: false
created: 2026-06-22
---

# Phase 4 — Validation Strategy

> Per-phase validation contract for feedback sampling during execution.
> Derived from `04-RESEARCH.md` §"Validation Architecture".

---

## Test Infrastructure

| Property | Value |
|----------|-------|
| **Framework** | Go stdlib `testing` + `charmbracelet/x/exp/teatest/v2` (TUI) + `x/exp/golden` (golden files) — all already present |
| **Config file** | none — `go test ./...` |
| **Quick run command** | `GO111MODULE=on GOTOOLCHAIN=auto go test ./internal/workspace/... ./internal/panes/... ./internal/app/...` |
| **Full suite command** | `GO111MODULE=on GOTOOLCHAIN=auto go test ./...` |
| **Estimated runtime** | ~15 seconds (full suite; teatest TUI cases dominate) |

---

## Sampling Rate

- **After every task commit:** Run the quick run command
- **After every plan wave:** Run the full suite command
- **Before `/gsd:verify-work`:** Full suite green + `GO111MODULE=on GOTOOLCHAIN=auto go vet ./...`
- **Max feedback latency:** ~15 seconds

---

## Per-Task Verification Map

> Plan/task IDs are provisional (final IDs assigned by the planner). Mapping is requirement-anchored so it survives plan-ID changes.

| Req / Decision | Behavior | Test Type | Automated Command | File Exists | Status |
|----------------|----------|-----------|-------------------|-------------|--------|
| PERS-02 | Workspace round-trips through TOML (Marshal→Decode == original) | unit (golden/round-trip) | `go test ./internal/workspace -run TestRoundTrip` | ❌ W0 | ⬜ pending |
| PERS-02 | Strict decode rejects unknown field → `StrictMissingError` path | unit | `go test ./internal/workspace -run TestStrictDecode` | ❌ W0 | ⬜ pending |
| PERS-03 / D-09 | Corrupt fixture → `.bak` created, original gone, `Default()` returned, corrupt flag true | unit (fixture) | `go test ./internal/workspace -run TestCorruptRecovery` | ❌ W0 | ⬜ pending |
| PERS-01 / D-11 | Folder add/remove triggers an immediate `Save` (one atomic write) | unit (inject Save spy) | `go test ./internal/app -run TestImmediateSaveOnFolderChange` | ❌ W0 | ⬜ pending |
| PERS-01 / D-10 | Typing arms a debounce; only the latest token writes (stale tokens dropped) | unit (token guard) | `go test ./internal/app -run TestDebouncedSave` | ❌ W0 | ⬜ pending |
| WS-01 / D-03 | Add: non-existent / non-dir path → inline error, NOT added | unit | `go test ./internal/panes -run TestAddFolderValidation` | ❌ W0 | ⬜ pending |
| WS-01/02/03 | Modal opens (key), lists folders, add appends, remove drops | teatest/v2 | `go test ./internal/app -run TestFoldersModal` | ❌ W0 | ⬜ pending |
| WS-03 / D-08 | Re-validate flags a missing folder, does NOT prune it | unit | `go test ./internal/workspace -run TestReValidateMissing` | ❌ W0 | ⬜ pending |
| D-04 | Empty `Folders` ⇒ empty `paths` (no `["."]`) ⇒ no rg, prompt shown | teatest/v2 + unit | `go test ./internal/app -run TestEmptyFoldersNoSearch` | ❌ W0 | ⬜ pending |
| PERS-03 / D-07 | Launch with folders+query: search auto-runs; empty: no rg | teatest/v2 (inject startSearchFn spy) | `go test ./internal/app -run TestRestoreAutoRun` | ❌ W0 | ⬜ pending |
| D-06 | Searchbar fields (query/globs/toggles) restore from workspace | unit (searchbar setters) | `go test ./internal/app -run TestRestoreSearchState` | ❌ W0 | ⬜ pending |

*Status: ⬜ pending · ✅ green · ❌ red · ⚠️ flaky*

---

## Wave 0 Requirements

- [ ] `internal/workspace/workspace_test.go` — round-trip + strict-decode (PERS-02)
- [ ] `internal/workspace/store_test.go` + `testdata/{good,corrupt,unknown-field}.toml` — corrupt recovery + `.bak` (PERS-03/D-09)
- [ ] `internal/workspace/revalidate_test.go` — missing-flag-not-prune (WS-03/D-08)
- [ ] `internal/panes/foldersmodal_test.go` — add-validation, suggestion source (WS-01/D-02/D-03)
- [ ] `internal/app/app_test.go` additions — immediate vs debounced save, empty-folders no-rg, restore auto-run, restore search state (PERS-01/D-04/D-06/D-07/D-10/D-11)
- [ ] No framework install needed — `testing` + `teatest/v2` + `golden` already present
- [ ] **Touch-point:** `app.New` signature change (workspace/dir/corrupt params) requires updating the existing `newTestModel` helper (`app_test.go:22-26`) so current tests keep compiling

*Seam: inject a `Save` function field (defaulting to `workspace.Save`, mirroring the existing `startSearchFn` seam at `app.go:82`) so save-trigger tests assert calls without touching disk and restore/auto-run tests assert no real rg spawns.*

---

## Manual-Only Verifications

| Behavior | Requirement | Why Manual | Test Instructions |
|----------|-------------|------------|-------------------|
| Modal visual centering + Esc-to-close over the live 3-pane layout | WS-03 / D-01 | Lip Gloss `Place` rendering + terminal compositing is visual; teatest asserts content not pixel placement | Launch app, press the folders-modal key, confirm modal is centered and dims/overlays panes, Esc closes and restores focus |
| Path tab-completion feel (cycle/inline, full-path prefix) | WS-01 / D-02 | Interactive keypress UX; correctness (full-path prefix) is unit-tested but feel is manual | In add-folder input, type a partial path, press Tab, confirm real directory candidates complete and a trailing `/` continues to complete |
| Corrupt-config status-line notice surface | PERS-03 / D-09 | No status-line component exists yet (only help bar) — surface choice is an open question (see RESEARCH OQ-3) | Corrupt the workspace TOML, relaunch, confirm a user-visible notice appears and `.bak` exists on disk |

---

## Validation Sign-Off

- [ ] All tasks have `<automated>` verify or Wave 0 dependencies
- [ ] Sampling continuity: no 3 consecutive tasks without automated verify
- [ ] Wave 0 covers all MISSING references
- [ ] No watch-mode flags
- [ ] Feedback latency < 15s
- [ ] `nyquist_compliant: true` set in frontmatter

**Approval:** pending
