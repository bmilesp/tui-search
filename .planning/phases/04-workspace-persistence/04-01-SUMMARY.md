---
phase: 04-workspace-persistence
plan: 01
subsystem: workspace-persistence
tags: [persistence, toml, atomic-write, corrupt-recovery, revalidation]
requires:
  - "internal/search.SearchOpts (field-name alignment for LastSearch)"
  - "internal/config.ConfigDir (dir seam — passed in, not called here)"
  - "github.com/pelletier/go-toml/v2"
  - "github.com/google/renameio/v2"
provides:
  - "workspace.Workspace + workspace.LastSearch TOML schema"
  - "workspace.Default() fresh-start/fallback value"
  - "workspace.Save(dir, ws) atomic writer"
  - "workspace.Load(dir) (Workspace, bool, error) strict + .bak recovery"
  - "workspace.ReValidate([]string) []FolderState flag-not-prune"
affects:
  - "Plan 02 (modal UI + save triggers) calls Save + ReValidate"
  - "Plan 03 (restore-on-launch) calls Load + maps LastSearch -> SearchOpts"
tech-stack:
  added:
    - "github.com/pelletier/go-toml/v2 v2.4.0 (indirect -> direct)"
    - "github.com/google/renameio/v2 v2.0.2 (indirect -> direct)"
  patterns:
    - "I/O takes caller-supplied dir (seam) for t.TempDir testability"
    - "strict decode (DisallowUnknownFields) + corrupt -> non-clobbering .bak + Default()"
    - "atomic write via renameio.WriteFile; never plain overwrite"
    - "flag-not-prune: runtime Missing flag never persisted"
key-files:
  created:
    - "internal/workspace/workspace.go"
    - "internal/workspace/store.go"
    - "internal/workspace/revalidate.go"
    - "internal/workspace/workspace_test.go"
    - "internal/workspace/store_test.go"
    - "internal/workspace/revalidate_test.go"
    - "internal/workspace/testdata/good.toml"
    - "internal/workspace/testdata/unknown-field.toml"
    - "internal/workspace/testdata/corrupt.toml"
  modified:
    - "go.mod"
    - "go.sum"
decisions:
  - "D-04: Default() has empty Folders (no \".\" default) — empty workspace = no search scope"
  - "D-05/D-06: LastSearch is single-entry (no history); fields map 1:1 onto SearchOpts"
  - "D-08: ReValidate flags Missing, never prunes; missing-ness is runtime-only, never in TOML"
  - "D-09: corrupt TOML -> non-clobbering .bak + Default()+corrupt=true; never partial-apply"
  - "RESEARCH A3: file at <dir>/workspaces/default.toml for Phase 7 forward-compat"
metrics:
  duration: 3m
  tasks: 3
  files: 11
  completed: 2026-06-24
---

# Phase 04 Plan 01: Workspace Persistence Foundation Summary

Built the `internal/workspace` persistence package: a forward-compatible TOML schema with single-entry last-search state, an atomic `Save` (renameio) that creates the config dir first, a strict `Load` that renames a corrupt file to a non-clobbering `.bak` and returns `Default()`, and a `ReValidate` helper that flags missing folders without ever pruning them.

## What Was Built

- **Schema (`workspace.go`)** — `Workspace{Version, Folders, Theme, LastSearch}` and `LastSearch{Query, Includes, Excludes, Case, Word, Regex}`, every field toml-tagged with a `(REQ/D-xx)` traceability comment. `LastSearch` fields align 1:1 with `search.SearchOpts` so Plan 03 restore is mechanical. `Default()` returns Version 1, theme `miami-1984`, empty Folders (D-04 — no `["."]`).
- **Store (`store.go`)** — `Save(dir, ws)` MkdirAll's `workspaces/` first (Pitfall 6), marshals TOML, writes via `renameio.WriteFile` (atomic, T-04-02). `Load(dir) (Workspace, bool, error)`: absent file → fresh `Default()` (not corrupt); strict `DisallowUnknownFields` decode error → `backupCorrupt` + `Default()` + `corrupt=true` (T-04-01/D-09). `backupCorrupt` uses a timestamped fallback so a prior `.bak` is never clobbered (T-04-03). File lives at `<dir>/workspaces/default.toml` for Phase 7 forward-compat.
- **Re-validation (`revalidate.go`)** — `FolderState{Path, Missing}` + `ReValidate([]string) []FolderState`: stat each path, `Missing = err != nil || !fi.IsDir()`, same order, same length, never pruned (D-08). Missing-ness is runtime-only and never written to TOML.
- **Tests + fixtures** — 7 tests across the three files (RoundTrip, StrictDecode, Default, CorruptRecovery, SaveRoundTrip, LoadMissingIsFresh, ReValidateMissing); `testdata/{good,unknown-field,corrupt}.toml`.
- **Deps** — `go-toml/v2 v2.4.0` and `renameio/v2 v2.0.2` promoted from indirect to direct requires.

## Tasks

| Task | Name | Commit | Files |
|------|------|--------|-------|
| 1 | Workspace schema + Default() | 76f473e | workspace.go, workspace_test.go, testdata/good.toml, testdata/unknown-field.toml, go.mod, go.sum |
| 2 | Atomic Save + strict Load + .bak recovery | 88b95bd | store.go, store_test.go, testdata/corrupt.toml, go.mod, go.sum |
| 3 | Folder re-validation (flag-not-prune) | 550f68d | revalidate.go, revalidate_test.go, store.go |

## Verification

- `go test ./internal/workspace/...` — all green (7 tests).
- `go vet ./internal/workspace/...` — clean.
- `go build ./...` — whole module builds.
- `grep 'go-toml\|renameio' go.mod` — neither carries `// indirect`.
- `grep -L 'os.WriteFile' internal/workspace/store.go` — store.go uses only atomic writes.
- `grep -c Missing internal/workspace/store.go` — 0 (missing-ness not persisted).

All commands run with `GO111MODULE=on GOTOOLCHAIN=auto` per project memory (local Go 1.22.2 vs go.mod go 1.25.0).

## Deviations from Plan

None of substance. Two cosmetic doc-comment rewordings were made so the plan's verification greps (`grep -L 'os.WriteFile'`, `grep -c Missing`) read cleanly — the words "os.WriteFile" and "Missing file" originally appeared only in explanatory comments in `store.go`, never as code. Reworded to "plain overwrite" and "Absent file" respectively. No behavior change.

Note on `go mod tidy` timing: after Task 1, `go mod tidy` temporarily dropped `renameio/v2` from go.mod/go.sum entirely (Go strips a require with no importer), exactly as observed in the prior phase (STATE 03-00). It was re-added by `go get` in Task 2 once `store.go` imported it — expected, not a deviation.

## Threat Surface

No new threat surface beyond the plan's `<threat_model>`. T-04-01 (strict decode + .bak), T-04-02 (atomic write), T-04-03 (non-clobbering .bak) are all mitigated and test-covered. T-04-05 (no symlink resolution / no traversal — stat only) is honored: `ReValidate` calls only `os.Stat`.

## Known Stubs

None. All three files are fully implemented; no placeholder data or empty returns flow to a consumer.

## Self-Check: PASSED

- internal/workspace/workspace.go — FOUND
- internal/workspace/store.go — FOUND
- internal/workspace/revalidate.go — FOUND
- internal/workspace/workspace_test.go — FOUND
- internal/workspace/store_test.go — FOUND
- internal/workspace/revalidate_test.go — FOUND
- internal/workspace/testdata/{good,unknown-field,corrupt}.toml — FOUND
- Commit 76f473e — FOUND
- Commit 88b95bd — FOUND
- Commit 550f68d — FOUND
