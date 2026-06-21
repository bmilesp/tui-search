---
phase: 2
slug: search-core
status: draft
nyquist_compliant: true
wave_0_complete: true
created: 2026-06-21
---

# Phase 2 — Validation Strategy

> Per-phase validation contract for feedback sampling during execution.

---

## Test Infrastructure

| Property | Value |
|----------|-------|
| **Framework** | go test (stdlib) + `charmbracelet/x/exp/teatest/v2` for the TUI model |
| **Config file** | none — established in Phase 1 (go.mod toolchain go1.25) |
| **Quick run command** | `GO111MODULE=on GOTOOLCHAIN=go1.25.11 go test ./internal/search/...` (per-package, swap pkg under test) |
| **Full suite command** | `GO111MODULE=on GOTOOLCHAIN=go1.25.11 go test ./...` |
| **Estimated runtime** | ~5 seconds |

> Note: env has `GO111MODULE=off` / `GOTOOLCHAIN=auto`; all Go commands must be prefixed `GO111MODULE=on GOTOOLCHAIN=go1.25.11` (carried from Phase 1).

---

## Sampling Rate

- **After every task commit:** Run the quick per-package command for the package under test
- **After every plan wave:** Run the full suite command
- **Before `/gsd:verify-work`:** Full suite must be green
- **Max feedback latency:** 10 seconds

---

## Per-Task Verification Map

> Filled by the planner from each PLAN.md task + the RESEARCH Validation Architecture.

| Task ID | Plan | Wave | Requirement | Threat Ref | Secure Behavior | Test Type | Automated Command | File Exists | Status |
|---------|------|------|-------------|------------|-----------------|-----------|-------------------|-------------|--------|
| 02-01-T1 | 02-01 | 1 | SRCH-01/03/04/05/06/08/09 | T-02-CMDI | argv via []string + `--`, no sh -c; exit 1=no-match, exit 2=stderr | unit | `go test ./internal/search -run 'TestBuildArgs|TestToggleFlags|TestGlobs|TestDecode|TestExitCodes'` | Created in-task (TDD RED-first) | ⬜ pending |
| 02-01-T2 | 02-01 | 1 | SRCH-06 (P2-D05) | T-02-RENDER | byte→rune offset before StyleRunes; 16MB scanner; cell-truncate; seam (no real rg) | unit | `go test ./internal/search/... ./internal/theme/...` | Created in-task (TDD RED-first) | ⬜ pending |
| 02-02-T1 | 02-02 | 2 | SRCH-06/07 (P2-D03/SC-4) | T-02-DOS | ResultCap=2000 stops append; AddMatches returns true EXACTLY on the 2000th-match call (truncated=true) — cap-cancel trigger has fast-feedback unit coverage; virtualized render; no raw hex in panes | unit | `go test ./internal/panes/... ./internal/theme/...` | Created in-task (TDD RED-first) | ⬜ pending |
| 02-02-T2 | 02-02 | 2 | SRCH-01/02/06/07/UI-01 | T-02-STALE/T-02-DOS | epoch-drop guard; cancel-on-cap; q literal in field | integration | `go test ./internal/app -run 'TestStreamingResults|TestResultsNav|TestResultCap'` | Created in-task (TDD RED-first) | ⬜ pending |
| 02-03-T1 | 02-03 | 3 | SRCH-03/04/05/08/09 | T-02-GLOB | globs space-split → discrete -g args; toggle styles from injected Styles | unit | `go test ./internal/panes/... ./internal/theme/...` | Created in-task (TDD RED-first) | ⬜ pending |
| 02-03-T2 | 02-03 | 3 | SRCH-03/04/05/08/09/UI-01 | T-02-CMDI/T-02-RERUN-DOS | toggles→argv (-w/-s/-F); re-run cancels prior epoch; no sh -c | integration | `go test ./internal/app -run 'TestToggle'` | Created in-task (TDD RED-first) | ⬜ pending |

*Status: ⬜ pending · ✅ green · ❌ red · ⚠️ flaky*

---

## Wave 0 Requirements

> **No separate pre-execution Wave 0 plan exists.** This phase uses TDD-in-task
> (Phase 1 convention): each task writes its RED test stub FIRST, commits it red,
> then implements to GREEN within the SAME task. The `File Exists` column above reads
> "Created in-task (TDD RED-first)" accordingly. `wave_0_complete: true` means the
> stubs are accounted for in their owning tasks — NOT that they are pre-written in a
> distinct pass. The stubs each task creates RED-first:
- [x] `internal/search/*_test.go` (02-01-T1) — table tests for `rg --json` arg building (toggle/glob → flags) and NDJSON parsing (begin/match/context/end/summary; text vs base64 bytes); exit-code mapping (0/1/2 per P2-D13)
- [x] `internal/search/highlight_test.go` + `stream_test.go` (02-01-T2) — byte→rune→cell offset conversion; seam-tested streaming (no real rg)
- [x] `internal/panes/results_layout_test.go` (02-02-T1) — cap behavior incl. AddMatches cap-bool return (SC-4)
- [x] `internal/app/results_stream_test.go` + `results_nav_test.go` (02-02-T2) — streaming/cancellation epoch-tagging, nav
- [x] `internal/panes/searchbar_test.go` (02-03-T1) + `internal/app/toggles_test.go` (02-03-T2) — toggles/globs → argv

*If none: "Existing infrastructure covers all phase requirements."*

---

## Manual-Only Verifications

| Behavior | Requirement | Why Manual | Test Instructions |
|----------|-------------|------------|-------------------|
| Incremental streaming "feels instant" + spinner animates on a large repo | SRCH-02 | Subjective responsiveness under real match volume | Run app on a large codebase, broad query; observe results fill incrementally without freeze |
| Match highlight legibility over syntax colors | UI-01 / P2-D05 | Visual judgment across themes/wide runes/tabs | Search a file with multibyte + tab content; confirm highlight aligns on the matched span |

*If none: "All phase behaviors have automated verification."*

---

## Validation Sign-Off

- [ ] All tasks have `<automated>` verify or Wave 0 dependencies
- [ ] Sampling continuity: no 3 consecutive tasks without automated verify
- [ ] Wave 0 covers all MISSING references
- [ ] No watch-mode flags
- [ ] Feedback latency < 10s
- [ ] `nyquist_compliant: true` set in frontmatter

**Approval:** pending
