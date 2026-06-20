---
phase: 1
slug: foundation
status: draft
nyquist_compliant: false
wave_0_complete: false
created: 2026-06-20
---

# Phase 1 — Validation Strategy

> Per-phase validation contract for feedback sampling during execution. Sourced from RESEARCH.md §Validation Architecture. MVP / Walking-Skeleton mode is active — validation targets "the vertical slice RUNS and is correct," not exhaustive coverage.

---

## Test Infrastructure

| Property | Value |
|----------|-------|
| **Framework** | Go stdlib `testing` (`go test`) + `github.com/charmbracelet/x/exp/teatest/v2` for Bubble Tea v2 model-level integration |
| **Config file** | none (Go convention — `*_test.go` files); Wave 0 adds the `teatest/v2` test dep |
| **Quick run command** | `go build ./... && go test ./internal/<touched-pkg>/...` |
| **Full suite command** | `go test ./... && go vet ./... && go build ./...` |
| **Estimated runtime** | ~10–20 seconds |

> ⚠️ Validation landmine: the non-`/v2` `github.com/charmbracelet/x/exp/teatest` imports **v1** Bubble Tea and will NOT compile against a v2 `View() tea.View` model. Use **`github.com/charmbracelet/x/exp/teatest/v2`** (imports `charm.land/bubbletea/v2`).

---

## Sampling Rate

- **After every task commit:** Run `go build ./... && go test ./internal/<touched-pkg>/...`
- **After every plan wave:** Run `go test ./... && go vet ./...`
- **Before `/gsd:verify-work`:** Full suite green (`go test ./... && go vet ./... && go build ./...`) **plus** a manual launch (`go run .`) confirming the shell renders and Tab cycles focus (TUI visual = manual).
- **Max feedback latency:** ~20 seconds

---

## Per-Task Verification Map

| Req / Criterion | Behavior | Test Type | Automated Command | File Exists | Status |
|-----------------|----------|-----------|-------------------|-------------|--------|
| SC-1 / THM-01 | App renders a 3-pane layout styled by Miami-1984 | integration (teatest/v2) | `go test ./internal/app -run TestThreePaneRenders` | ❌ W0 | ⬜ pending |
| SC-2 | Tab/Shift+Tab moves focus; focused pane border differs | unit | `go test ./internal/app -run TestFocusCycle` | ❌ W0 | ⬜ pending |
| SC-3 | `WindowSizeMsg` reflows to 30/70 without overflow | unit | `go test ./internal/app -run TestLayoutSplit` | ❌ W0 | ⬜ pending |
| SC-4 / UI-03 | Missing rg → install guidance, [y/N], exit codes | unit (exec stub) | `go test ./internal/preflight` | ❌ W0 | ⬜ pending |
| SC-5 / THM-01 | No pane hardcodes a color (all via injected Styles) | static grep test | `go test ./internal/theme -run TestNoRawHexInPanes` | ❌ W0 | ⬜ pending |

*Status: ⬜ pending · ✅ green · ❌ red · ⚠️ flaky*

---

## Wave 0 Requirements

- [ ] `internal/preflight/ripgrep_test.go` — covers UI-03 (rg present/missing, y/n/EOF, exit codes) with stubbed exec/stdin
- [ ] `internal/theme/styles_test.go` — covers THM-01 / SC-5 (distinct focus vs blurred border, no-raw-hex grep guard over `internal/panes/*.go`)
- [ ] `internal/app/app_test.go` — covers SC-2 (focus cycle), SC-3 (layout split), SC-1 (renders) via `teatest/v2`
- [ ] `go get github.com/charmbracelet/x/exp/teatest/v2@latest` — test dependency (the `/v2` path, not the v1 one)
- [ ] No test-framework install needed (stdlib `testing`)

---

## Manual-Only Verifications

| Behavior | Requirement | Why Manual | Test Instructions |
|----------|-------------|------------|-------------------|
| 3-pane shell renders; Tab cycles focus; resize reflows | SC-1/2/3 | Full-screen TUI visual fidelity can't be fully asserted from a string snapshot | `go run .` in a real terminal; press Tab/Shift+Tab; resize window; confirm focused border changes and panes reflow ~30/70 |
| `sudo`-backed ripgrep install prompt | UI-03 / SC-4 | Needs a machine actually missing `rg` and a real TTY for `[y/N]` + sudo password | On a box without `rg`: launch, confirm full install-command list prints, answer `y` → install + relaunch; answer `n` → non-zero exit |

---

## Validation Sign-Off

- [ ] All tasks have automated verify or Wave 0 dependencies
- [ ] Sampling continuity: no 3 consecutive tasks without automated verify
- [ ] Wave 0 covers all MISSING references
- [ ] No watch-mode flags
- [ ] Feedback latency < 20s
- [ ] `nyquist_compliant: true` set in frontmatter

**Approval:** pending
