---
phase: 5
slug: replace-engine
status: approved
nyquist_compliant: true
wave_0_complete: false
created: 2026-06-25
---

# Phase 5 — Validation Strategy

> Per-phase validation contract for feedback sampling during execution.

---

## Test Infrastructure

| Property | Value |
|----------|-------|
| **Framework** | go test (stdlib `testing`) |
| **Config file** | none — `go.mod` present; tests live beside sources as `*_test.go` |
| **Quick run command** | `GO111MODULE=on GOTOOLCHAIN=auto go test ./internal/replace/` |
| **Full suite command** | `GO111MODULE=on GOTOOLCHAIN=auto go test ./...` |
| **Estimated runtime** | ~15 seconds |

---

## Sampling Rate

- **After every task commit:** Run `GO111MODULE=on GOTOOLCHAIN=auto go test ./internal/replace/`
- **After every plan wave:** Run `GO111MODULE=on GOTOOLCHAIN=auto go test ./...`
- **Before `/gsd:verify-work`:** Full suite must be green
- **Max feedback latency:** 15 seconds

---

## Per-Task Verification Map

> Filled by the planner against the actual task IDs. Each replace-engine invariant
> below maps to at least one automated test. Planner must keep the
> preview==apply parity test (A1, Wave 0) as the first green gate.

| Task ID | Plan | Wave | Requirement | Threat Ref | Secure Behavior | Test Type | Automated Command | File Exists | Status |
|---------|------|------|-------------|------------|-----------------|-----------|-------------------|-------------|--------|
| 5-01-01 | 01 | 0 | RPL-01 | — | Go-side derived replacement count == rg summary match count (per-line derive parity) | unit | `go test ./internal/replace/ -run Parity` | ❌ W0 | ⬜ pending |
| 5-01-02 | 01 | 1 | RPL-01, RPL-02 | — | `udiff.ApplyBytes(orig, edits)` dry-run bytes == real-write bytes (preview==apply) | unit | `go test ./internal/replace/ -run PreviewApply` | ❌ W0 | ⬜ pending |
| 5-01-03 | 01 | 1 | RPL-02 | — | `$1`/`${name}` capture expansion + `$$` literal escape via `regexp.Expand` | unit | `go test ./internal/replace/ -run Expand` | ❌ W0 | ⬜ pending |
| 5-01-04 | 01 | 1 | RPL-02 (D-05) | — | RE2-uncompilable pattern blocks replace, search still returns matches | unit | `go test ./internal/replace/ -run DivergenceGuard` | ❌ W0 | ⬜ pending |
| 5-03-01 | 03 | 2 | RPL-07 | T-5-01 | Atomic write preserves mode/EOL/encoding (raw `[]byte`, `WithExistingPermissions`) | unit | `go test ./internal/replace/ -run AtomicPreserve` | ❌ W0 | ⬜ pending |
| 5-03-02 | 03 | 2 | RPL-07 (D-11) | T-5-02 | sha256 content-hash mismatch since preview → file skipped with warning (TOCTOU) | unit | `go test ./internal/replace/ -run TOCTOU` | ❌ W0 | ⬜ pending |
| 5-04-01 | 04 | 3 | RPL-06 | T-5-03 | Undo restores exact original bytes for last batch; clobber-protection on undo | unit | `go test ./internal/replace/ -run Undo` | ❌ W0 | ⬜ pending |

*Status: ⬜ pending · ✅ green · ❌ red · ⚠️ flaky*

---

## Wave 0 Requirements

- [ ] `internal/replace/derive_test.go` — parity + preview==apply + expand + divergence-guard stubs (RPL-01, RPL-02, D-05)
- [ ] `internal/replace/apply_test.go` — atomic-preserve + TOCTOU stubs (RPL-04, RPL-07)
- [ ] `internal/replace/undo_test.go` — undo exact-bytes + clobber stubs (RPL-05)
- [ ] Test fixtures: files with CRLF endings, non-0644 mode, multi-match lines, capture-group patterns

*Existing `go test` infrastructure covers the framework; no install needed.*

---

## Manual-Only Verifications

| Behavior | Requirement | Why Manual | Test Instructions |
|----------|-------------|------------|-------------------|
| Inline diff render (old=red/new=green, zero gap) reads correctly in terminal | RPL-03 | Terminal visual rendering — ANSI styling can't be asserted from bytes alone | Run app, search a term, type replacement, visually confirm old=red strikethrough-adjacent / new=green inline spans per UI-SPEC |
| Per-match / per-file toggle updates summary counts live | RPL-03 | Interactive TUI keypress flow | Run app, open replace, press `x`/`X`, confirm match+file counts in confirm modal update |
| Confirm gate blocks write until explicit `⏎ replace all` | RPL-03 | Interactive confirmation flow | Run app, stage replacements, confirm nothing is written on `esc`, only on confirm |

*Diff-byte correctness IS automated (preview==apply test); only the ANSI/interaction surface is manual.*

---

## Validation Sign-Off

- [x] All tasks have `<automated>` verify or Wave 0 dependencies
- [x] Sampling continuity: no 3 consecutive tasks without automated verify
- [x] Wave 0 covers all MISSING references
- [x] No watch-mode flags
- [x] Feedback latency < 15s
- [x] `nyquist_compliant: true` set in frontmatter

**Approval:** approved 2026-06-25
