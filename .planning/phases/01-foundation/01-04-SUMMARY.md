---
phase: 01-foundation
plan: 04
subsystem: preflight
tags: [ripgrep-gate, ui-03, xdg-config, main-wiring, walking-skeleton, tdd-green]

# Dependency graph
requires:
  - phase: 01-01
    provides: "internal/preflight stub (EnsureRipgrep + injectable lookPath/runCommand/stdin/isTTY seams) + Wave 0 RED preflight tests (SC-4/UI-03)"
  - phase: 01-03
    provides: "Wired main.go (theme.NewStyles → app.New → tea.NewProgram) with the preflight-gate seam reserved in front of the program; app.New(styles) launch contract"
provides:
  - "internal/preflight.EnsureRipgrep(): LookPath rg check, OS/PM detection, full labeled install list, [y/N] confirmed install via fixed-constant command, TTY guard (UI-03 / SC-4 GREEN)"
  - "internal/config.ConfigDir(): XDG config-dir resolution for tui-search via adrg/xdg (path only — persistence is Phase 4)"
  - "main() runs the ripgrep gate FIRST and exits non-zero on failure BEFORE tea.NewProgram (D-11); full Walking Skeleton wired end-to-end"
affects: [Phase 4 persistence (consumes config.ConfigDir for workspaces/themes), Phase 2+ which assume rg is guaranteed present after the gate]

# Tech tracking
tech-stack:
  added:
    - "github.com/charmbracelet/x/term v0.2.2 (promoted indirect→direct; real isTTY default)"
    - "github.com/adrg/xdg v0.5.3 (restored as direct dep; XDG config-path resolver)"
  patterns:
    - "Pre-TUI terminal gate: full UI-03 flow in main() before any Bubble Tea call (D-11) — sudo/PM output and [y/N] prompt reach the real terminal"
    - "Injectable seams (lookPath/runCommand/stdin/isTTY package vars) keep the gate fully unit-testable with no real installs"
    - "Install command strings are constants from a fixed PM map — no user input interpolated into sh -c (threat T-04-CMDI)"
    - "Config path resolved via adrg/xdg as a path-only seam (no file I/O this phase)"

key-files:
  created:
    - internal/config/paths.go
  modified:
    - internal/preflight/ripgrep.go
    - main.go
    - go.mod
    - go.sum

key-decisions:
  - "Real isTTY default uses the already-present github.com/charmbracelet/x/term (term.IsTerminal(os.Stdin.Fd())) rather than adding golang.org/x/term — x/term was already a transitive of bubbletea v2, so no new dependency surface (RESEARCH Pitfall 4 / A2)"
  - "detectInstaller sources every command string from a single fixed allInstallers slice via filterInstallers(); the printed list and the detected install command can never diverge and no user input ever reaches the shell string (T-04-CMDI)"
  - "config.ConfigDir() joins xdg.ConfigHome with the app dir and returns the path WITHOUT creating it — Phase 1 is path-only; Phase 4 owns directory creation + persistence"
  - "main() exits non-zero via os.Exit(1) on the gate error AFTER the guidance has already been printed by EnsureRipgrep, keeping all sudo/PM messiness out of the alt-screen (D-11)"

requirements-completed: [UI-03]

# Metrics
duration: ~6min
completed: 2026-06-20
---

# Phase 1 Plan 04: Walking Skeleton End-to-End (ripgrep Gate + XDG Seam) Summary

**The ripgrep pre-flight gate (UI-03) and the XDG config-path seam are implemented and wired into `main()` so the gate runs entirely at the plain terminal BEFORE `tea.NewProgram` (D-11): missing `rg` prints the full labeled install list (brew/apt/dnf/pacman/cargo) with OS/PM detection and an optional `[y/N]` confirmed install, while non-TTY/decline/unknown-PM/failure exit non-zero without installing — closing SC-4 and turning the FULL `go test ./...` suite GREEN.**

## Performance
- **Duration:** ~6 min
- **Tasks:** 2
- **Files:** 1 created, 4 modified

## Accomplishments
- **ripgrep gate (UI-03 / SC-4 GREEN):** `EnsureRipgrep()` probes PATH via the injectable `lookPath("rg")`; present → `nil`. Missing → `printAllInstallCommands()` prints the heading `ripgrep (rg) not found on PATH`, the full labeled command list, and the closing `Install ripgrep and re-run tui-search.` (D-12). `detectInstaller()` picks the likely PM by `runtime.GOOS` + PATH-probing brew (darwin) / apt-get / dnf / pacman, with cargo as universal fallback.
- **Confirmed-install flow (D-13):** on a TTY with a known PM, prompts `Install ripgrep now via <manager>? [y/N] `, reads stdin via `bufio.Scanner`; only a trimmed-lowercase `y` runs the (constant) install at the real terminal (real stdin/stdout/stderr so `sudo` prompts naturally), then re-probes PATH. Decline / EOF / non-TTY / unknown-PM / install-failure all return a non-nil error → `main` exits non-zero, never installing (Pitfall 4 / T-04-CI).
- **Command-injection safety (T-04-CMDI):** all install command strings come from a single fixed `allInstallers` slice via `filterInstallers()`; no user input is ever interpolated into the `sh -c` string.
- **XDG config seam:** `internal/config.ConfigDir()` resolves `xdg.ConfigHome` joined with `tui-search` and returns the path — path only, no file I/O (Phase 4 owns persistence).
- **main() wiring (D-11):** the gate is the FIRST statement in `main()` and `os.Exit(1)`s on error BEFORE any Bubble Tea call; only on success does it resolve the config path, build `theme.NewStyles(theme.Miami1984())` once, and run `tea.NewProgram(app.New(styles))`. No ripgrep/sudo/PM logic lives inside the Bubble Tea model.
- **Full suite GREEN:** `go test ./...` passes (`internal/app`, `internal/preflight`, `internal/theme` ok); `go build ./...` and `go vet ./...` clean. The phase Wave 0 RED baseline is now fully resolved.

## Task Commits
1. **Task 1: Implement the ripgrep pre-flight gate (UI-03)** — `775fc66` (feat)
2. **Task 2: XDG config-path seam + main() wiring (gate before TUI)** — `7ba69f7` (feat)

## Files Created/Modified
- `internal/config/paths.go` (created) — `ConfigDir()` XDG path resolver (path only).
- `internal/preflight/ripgrep.go` (modified) — replaced the Wave 0 panic stub with the real `EnsureRipgrep` + `detectInstaller`/`filterInstallers`/`printAllInstallCommands`; real `isTTY`/`stdin`/`runCommand` defaults.
- `main.go` (modified) — gate-first ordering: `EnsureRipgrep()` → `os.Exit(1)` on error → config path → Styles → `tea.NewProgram`.
- `go.mod` / `go.sum` (modified) — `x/term` promoted indirect→direct; `adrg/xdg v0.5.3` restored as a direct dep (both already in the dependency tree; pinned, vetted in 01-01).

## Decisions Made
- **isTTY uses `charmbracelet/x/term`, not `golang.org/x/term`.** `x/term` is already a transitive dependency of bubbletea v2, so using `term.IsTerminal(os.Stdin.Fd())` adds no new dependency surface (RESEARCH Pitfall 4 / Assumption A2). It was promoted indirect→direct by `go mod tidy` since `internal/preflight` now imports it.
- **Single fixed install-command source.** `detectInstaller()` and `printAllInstallCommands()` both read from one `allInstallers` slice (via `filterInstallers`), so the printed guidance and the executed command can never diverge and no user data reaches the shell (T-04-CMDI).
- **`ConfigDir()` is path-only.** It returns the joined `xdg.ConfigHome/tui-search` path without `os.MkdirAll` — Phase 1 establishes the seam; Phase 4 creates the directory and reads/writes workspaces + themes.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 - Blocking] `adrg/xdg` pruned from go.mod/go.sum had to be restored**
- **Found during:** Task 2
- **Issue:** `go build` failed with `no required module provides package github.com/adrg/xdg` — the dep added in plan 01-01 was pruned by a later `go mod tidy` (nothing imported it until `internal/config` did).
- **Fix:** `go mod tidy` re-resolved the exact pinned `github.com/adrg/xdg v0.5.3` (the approved version from RESEARCH / 01-01) and re-added its go.sum checksum. No new or alternative package was chosen — this is the already-vetted, version-locked dependency, so it is NOT a package-legitimacy gate.
- **Files modified:** go.mod, go.sum
- **Commit:** 7ba69f7

**2. [Rule 3 - Blocking] `x/term` promoted indirect→direct**
- **Found during:** Task 1
- **Issue:** Implementing the real `isTTY` default required importing `github.com/charmbracelet/x/term`, which was present only as `// indirect`.
- **Fix:** `go mod tidy` promoted it to a direct require. It was already in the dependency tree (transitive of bubbletea v2) with its checksum in go.sum — no new package introduced.
- **Files modified:** go.mod
- **Commit:** 775fc66

## Authentication Gates
None.

## Known Stubs
None introduced by this plan. The pane shells from plan 01-03 (search/results/preview placeholders) remain intentional Foundation stubs resolved by Phases 2/3 — out of this plan's scope. `config.ConfigDir()` is intentionally path-only (persistence deferred to Phase 4, documented in CONTEXT.md and the function doc comment) — not a goal-blocking stub.

## TDD Gate Compliance
The RED gate for UI-03 was established in plan 01-01 (`test(01-01) 37abe58` — the four `TestEnsureRipgrep_*` cases failing against the panicking stub). This plan delivers the GREEN gate: Task 1 (`775fc66`) implements `EnsureRipgrep` and turns all four preflight tests GREEN (verified RED→GREEN: the suite panicked "unimplemented" before, `ok` after). No REFACTOR commit was needed. Per-task automated verify ran after each commit (`go test ./internal/preflight`, then `go build ./... && go vet ./... && go test ./...`).

## User Setup Required
None. (At real runtime on a box missing `rg`, the gate itself guides install — that is the feature, not setup.)

## Next Phase Readiness
- **Phase 2 (search)** can assume `rg` is guaranteed present after the gate; results/preview shells from 01-03 are ready to receive real ripgrep `--json` data.
- **Phase 4 (persistence)** consumes `config.ConfigDir()` to read/write `workspaces/*.toml` and `themes/*.{toml,json}` — the path seam is established.

## Self-Check: PASSED

- Created file `internal/config/paths.go` exists on disk; modified `internal/preflight/ripgrep.go` and `main.go` exist.
- Both task commits present in git history: `775fc66`, `7ba69f7`.
- `go test ./...`, `go build ./...`, `go vet ./...` all green (run with `GO111MODULE=on GOTOOLCHAIN=go1.25.11`).

---
*Phase: 01-foundation*
*Completed: 2026-06-20*
