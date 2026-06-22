---
phase: 3
slug: preview-pane
status: draft
nyquist_compliant: false
wave_0_complete: false
created: 2026-06-22
---

# Phase 3 — Validation Strategy

> Per-phase validation contract for feedback sampling during execution.

---

## Test Infrastructure

| Property | Value |
|----------|-------|
| **Framework** | go test + teatest/v2 (charm.land/x/exp/teatest/v2) |
| **Config file** | none — established in Phase 1 |
| **Quick run command** | `GO111MODULE=on GOTOOLCHAIN=auto go test ./internal/preview/...` |
| **Full suite command** | `GO111MODULE=on GOTOOLCHAIN=auto go test ./...` |
| **Estimated runtime** | ~30 seconds |

---

## Sampling Rate

- **After every task commit:** Run `GO111MODULE=on GOTOOLCHAIN=auto go test ./internal/preview/...`
- **After every plan wave:** Run `GO111MODULE=on GOTOOLCHAIN=auto go test ./...`
- **Before `/gsd:verify-work`:** Full suite must be green
- **Max feedback latency:** 30 seconds

---

## Per-Task Verification Map

> Populated by gsd-planner during planning (one row per task, mapped to PRV-01 / PRV-02 and the four success criteria). See `03-RESEARCH.md` ## Validation Architecture for testable assertions.

| Task ID | Plan | Wave | Requirement | Threat Ref | Secure Behavior | Test Type | Automated Command | File Exists | Status |
|---------|------|------|-------------|------------|-----------------|-----------|-------------------|-------------|--------|
| TBD | — | — | PRV-01 / PRV-02 | — | N/A | unit/teatest | TBD by planner | ❌ W0 | ⬜ pending |

*Status: ⬜ pending · ✅ green · ❌ red · ⚠️ flaky*

---

## Wave 0 Requirements

- [ ] RED test stubs for the preview package (center-on-match math, lexer/lex-fallback, viewport-only highlight, match-span painter) — per `03-RESEARCH.md` ## Validation Architecture
- [ ] teatest/v2 golden/behavior stubs for SC-1..SC-4

*Refined by the planner against the research Validation Architecture section.*

---

## Manual-Only Verifications

| Behavior | Requirement | Why Manual | Test Instructions |
|----------|-------------|------------|-------------------|
| Visual legibility of match block over arbitrary Chroma colors (SC-3) | PRV-02 | Color contrast is perceptual | Open varied file types, confirm match span readable over syntax colors in the Miami-1984 theme |

*Most behaviors have automated coverage; final map set by the planner.*

---

## Validation Sign-Off

- [ ] All tasks have `<automated>` verify or Wave 0 dependencies
- [ ] Sampling continuity: no 3 consecutive tasks without automated verify
- [ ] Wave 0 covers all MISSING references
- [ ] No watch-mode flags
- [ ] Feedback latency < 30s
- [ ] `nyquist_compliant: true` set in frontmatter

**Approval:** pending
