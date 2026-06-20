---
phase: 01-foundation
plan: 01
subsystem: scaffold
tags: [go-module, charm-v2, tdd-red, build-foundation]
requires: []
provides:
  - "Go module `tui-search` with pinned charm.land v2 stack (go 1.25 floor)"
  - "Package seams: internal/preflight (EnsureRipgrep + injectable exec/stdin), internal/theme (Theme/Styles factory), internal/app (v2 Model with View() tea.View)"
  - "Wave 0 RED test contract for plans 02-04 (preflight UI-03, theme THM-01/SC-5, app SC-1/2/3)"
  - "computeLayout(width,height) signature (app) — implemented by plan 03"
affects:
  - "All Phase 1 plans (02 theme, 03 app/layout/focus, 04 preflight) implement against these stub signatures"
tech-stack:
  added:
    - "charm.land/bubbletea/v2 v2.0.7"
    - "charm.land/lipgloss/v2 v2.0.4"
    - "charm.land/bubbles/v2 v2.1.0"
    - "github.com/adrg/xdg v0.5.3"
    - "github.com/charmbracelet/x/exp/teatest/v2 (v2 integration harness)"
  patterns:
    - "v2 idiom: View() returns tea.View struct (NOT string); alt-screen/mouse are View fields"
    - "Theme -> Styles factory: panes consume injected Styles, never raw hex (SC-5)"
    - "Injectable seams (lookPath/runCommand/stdin/isTTY) for testable pre-TUI ripgrep gate"
key-files:
  created:
    - go.mod
    - go.sum
    - .gitignore
    - main.go
    - internal/preflight/ripgrep.go
    - internal/preflight/ripgrep_test.go
    - internal/theme/theme.go
    - internal/theme/styles.go
    - internal/theme/styles_test.go
    - internal/app/app.go
    - internal/app/app_test.go
  modified: []
decisions:
  - "Pinned go 1.25 floor; toolchain normalized to go 1.25.0 in go.mod (satisfies plan's `^go 1.25` grep)"
  - "Set GOTOOLCHAIN=go1.25.11 explicitly to download a concrete go1.25 patch (bare `go1.25` is not a downloadable toolchain name on the proxy from Go 1.22.2)"
  - "Ran `go mod tidy` in Task 3 (not Task 2) so deps are classified against real imports rather than pruned"
metrics:
  duration: "~5 min"
  completed: "2026-06-20"
  tasks: 3
  files: 11
---

# Phase 1 Plan 01: Scaffold & Pin v2 Stack Summary

Go module scaffolded with the verified charm.land v2 stack (bubbletea v2.0.7 / lipgloss v2.0.4 / bubbles v2.1.0 / adrg-xdg v0.5.3 + teatest/v2), plus compiling stubs and three Wave 0 RED test files that establish the test-first contract every downstream Phase 1 plan implements against.

## What Was Built

- **Module + pinned stack** (`go.mod`/`go.sum`): `go 1.25` floor, the four pinned v2 deps, and the `teatest/v2` test harness (the `/v2` path — the bare `teatest` imports v1 Bubble Tea and will not compile against `View() tea.View`). `go.sum` is committed (threat T-01-SC).
- **Package seams** (compiling stubs):
  - `internal/preflight/ripgrep.go` — `EnsureRipgrep() error` plus injectable `lookPath`, `runCommand`, `stdin`, `isTTY` seams (UI-03; body panics "unimplemented").
  - `internal/theme/theme.go` + `styles.go` — `Theme` struct (8-color Miami-1984 palette), `Miami1984()`, `Styles` struct (FocusedPane/BlurredPane/Base/HelpBar + unexported theme), `NewStyles(Theme)` (return zero values).
  - `internal/app/app.go` — v2 `Model` with `Init`/`Update`/`View() tea.View` and a `computeLayout(width,height)` stub.
  - `main.go` — placeholder that references each seam so the build stays honest (real TUI wiring lands in plans 03/04).
- **Wave 0 RED tests** (fail for unimplemented behavior):
  - `preflight/ripgrep_test.go` — rg present / missing+y (install) / missing+n (decline) / non-TTY+EOF (no install), all via stubbed seams (no real installs).
  - `theme/styles_test.go` — `TestNewStylesDistinctBorders` (D-08/D-09: focused vs blurred differ only in border) + `TestNoRawHexInPanes` (SC-5 static guard over `internal/panes/*.go`, treats absent dir as pass).
  - `app/app_test.go` — `TestThreePaneRenders` (SC-1), `TestFocusCycle` (SC-2), `TestLayoutSplit` (SC-3) via `teatest/v2`.

## Verification Results

- `go build ./...` — **green**.
- `go vet ./...` — **green**.
- `go test ./internal/...` — **RED (exit 1)**, the intended Wave 0 baseline: app render/focus/layout assertions fail (no-op stubs), preflight panics (unimplemented), theme borders identical (zero-value styles).
- `internal/app/app.go` declares `View() tea.View` (not `string`); no `tea.WithAltScreen(` in any `.go` file; tests use `x/exp/teatest/v2` (never the bare v1 `teatest`); all three Wave 0 test files present.
- `go.sum` present and git-tracked.

## Task 1 — Package Legitimacy Gate (approved)

Task 1 was a `checkpoint:human-verify` / `gate="blocking-human"` legitimacy gate for the charm.land v2 vanity paths (`charm.land/bubbletea/v2@v2.0.7`, `charm.land/lipgloss/v2@v2.0.4`). The slopcheck `[SUS]` verdicts were explained false positives (vanity-path redirect + patch-recency); the Go proxy `Origin` field resolves both to the official `github.com/charmbracelet/*` repos. **The human orchestrator reviewed and explicitly approved this gate before any `go get` ran.** Recorded here per the pre-approval instruction.

## Deviations from Plan

### Auto-fixed / Sequencing Adjustments

**1. [Rule 3 - Blocking] Explicit go1.25 toolchain patch required**
- **Found during:** Task 2
- **Issue:** `go get` with `go 1.25` in go.mod tried to download the bare `go1.25` toolchain and failed ("toolchain not available") — Go 1.22.2's resolver needs a concrete patch version, and `GOTOOLCHAIN=auto` did not pick one.
- **Fix:** Set `GOTOOLCHAIN=go1.25.11` (latest available go1.25 linux-amd64 patch on the proxy) for module commands. Go then downloaded go1.25.0 and resolved the full stack. `go.mod` shows `go 1.25.0` (toolchain-normalized from `1.25`), which still satisfies the plan's `^go 1.25` grep.
- **Files modified:** go.mod (go directive)
- **Commit:** f632422

**2. [Rule 3 - Sequencing] `go mod tidy` deferred from Task 2 to Task 3**
- **Found during:** Task 2/3
- **Issue:** The plan lists `go mod tidy` under Task 2, but with no `.go` files importing the deps yet, tidy would prune them (all deps were `// indirect`).
- **Fix:** Ran `go mod tidy` in Task 3 after the stub source + test files existed, so deps were classified against real imports (and `teatest/v2` promoted to a proper dependency). No functional difference to the final go.mod.
- **Files modified:** go.mod, go.sum
- **Commit:** 37abe58

### Noted (not a deviation)

**`github.com/aymanbagabas/go-udiff v0.4.1` appears in go.mod as `// indirect`.** This is a transitive dependency pulled in via the charm test tooling (`teatest/v2` → `x/exp/golden`), NOT a direct Phase 2+ install. RESEARCH.md §"Deferred to later phases" (line 106) explicitly anticipated this ("already a transitive dep of lipgloss/v2"). `go mod why` confirms it is reached only through the bubbletea test chain. The plan's "no Phase 2+ libraries" criterion targets *directly added* deps — none were added. No action taken.

## Authentication Gates

None.

## Known Stubs

All stubs in this plan are **intentional Wave 0 RED scaffolding**, resolved by downstream plans:

| Stub | File | Resolved by |
|------|------|-------------|
| `EnsureRipgrep()` panics "unimplemented" | internal/preflight/ripgrep.go | Plan 04 (UI-03 flow) |
| `Miami1984()` / `NewStyles()` return zero values | internal/theme/theme.go, styles.go | Plan 02 (THM-01 palette + factory) |
| `Model.Update/View` no-op; `computeLayout` returns 0,0 | internal/app/app.go | Plan 03 (layout, focus FSM, render) |
| `main.go` prints a scaffold line, no TUI | main.go | Plans 03/04 (ripgrep gate → tea.NewProgram) |

These are the test-first contract; they are why `go test ./internal/...` is RED. Documented in PLAN.md as the deliberate Wave 0 baseline.

## TDD Gate Compliance

This plan establishes the **RED** gate for the phase. Commit `37abe58` is the `test(...)` RED commit (stubs + failing tests, suite exits non-zero for unimplemented behavior). GREEN and REFACTOR gates are delivered by plans 02-04, which implement against these signatures. Verified: `go build`/`go vet` green, `go test ./internal/...` non-zero (RED for the right reason).

## Notes for Downstream Plans

- Build/test commands must run with `GOTOOLCHAIN=go1.25.11` (or any concrete go1.25.x) and `GO111MODULE=on` — the env has `GO111MODULE=off` and `GOTOOLCHAIN=auto` cannot resolve a bare `go1.25`.
- The `theme.Styles` fields (`FocusedPane`, `BlurredPane`, `Base`, `HelpBar`, unexported `theme`) and `app` signatures (`New`, `Update`, `View() tea.View`, `computeLayout`) are the contracts — implement, don't rename.

## Self-Check: PASSED

All 11 created source/config files and the SUMMARY exist on disk; both task commits (f632422, 37abe58) are present in git history.
