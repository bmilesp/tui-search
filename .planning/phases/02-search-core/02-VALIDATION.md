---
phase: 2
slug: search-core
status: draft
nyquist_compliant: false
wave_0_complete: false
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
| _TBD by planner_ | | | | | | | | | ⬜ pending |

*Status: ⬜ pending · ✅ green · ❌ red · ⚠️ flaky*

---

## Wave 0 Requirements

> Planner specifies RED test stubs per the Phase 1 TDD convention. Likely seams:
- [ ] `internal/search/*_test.go` — table tests for `rg --json` arg building (toggle/glob → flags) and NDJSON parsing (begin/match/context/end/summary; text vs base64 bytes; byte→rune→cell offset conversion)
- [ ] exit-code mapping (0 matches / 1 no-matches / 2 error) per P2-D13
- [ ] streaming/cancellation epoch-tagging + coalescing/cap behavior (SC-4)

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
