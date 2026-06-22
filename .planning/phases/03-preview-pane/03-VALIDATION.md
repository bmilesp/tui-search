---
phase: 3
slug: preview-pane
status: draft
nyquist_compliant: true
wave_0_complete: true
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

- **After every task commit:** Run `GO111MODULE=on GOTOOLCHAIN=auto go test ./internal/preview/ ./internal/panes/ -count=1`
- **After every plan wave:** Run `GO111MODULE=on GOTOOLCHAIN=auto go test ./... -count=1`
- **Before `/gsd:verify-work`:** Full suite must be green
- **Max feedback latency:** 30 seconds

---

## Per-Task Verification Map

> Each row maps a task to its requirement (PRV-01/PRV-02), the relevant success criterion
> (SC-1 syntax follows theme, SC-2 center-on-match with context, SC-3 match legible over syntax,
> SC-4 large/minified never freezes), the threat it touches, and its automated command.

| Task ID | Plan | Wave | Requirement | Threat Ref | Secure Behavior | Test Type | Automated Command | File Exists | Status |
|---------|------|------|-------------|------------|-----------------|-----------|-------------------|-------------|--------|
| 03-00-T1 chroma dep (gate) | 03-00 | 1 | PRV-01 | T-03-SC | Legitimacy checkpoint + go.sum checksum lock | manual+grep | `grep -q "alecthomas/chroma/v2" go.sum` | go.mod/go.sum | ✅ approved+committed |
| 03-00-T2 preview contract stubs | 03-00 | 1 | PRV-01/PRV-02 | — | N/A | build | `go build ./internal/preview/` | ✅ created | ✅ build green |
| 03-00-T3 RED test seed | 03-00 | 1 | PRV-01/PRV-02 (SC-1..4) | T-03-01-01..04 | Tests assert no raw-escape passthrough, no-freeze, stale-drop | unit/driver | `go test ./internal/preview/ ./internal/panes/ ./internal/app/ -run 'Preview|HighlightFile|MiamiChromaStyle|Load_' -count=1` (RED) | ✅ created | ❌ red (seeded) |
| 03-01-T1 load tea.Cmd + classify | 03-01 | 2 | PRV-02 | T-03-01-01 (ANSI strip), T-03-01-02 (DoS) | Strip C0/ANSI from plain path; size threshold before work | unit (table) | `go test ./internal/preview/ -run 'Load_' -count=1` | ❌ W0 | ⬜ pending |
| 03-01-T2 pane gutter+center+state | 03-01 | 2 | PRV-02 (SC-2) | — | N/A (render) | unit (golden/substring) | `go test ./internal/panes/ -run 'PreviewCenterOnMatch|PreviewCenterClamp|PreviewGutter|PreviewError' -count=1` + `go test ./internal/theme/ -run TestNoRawHexInPanes -count=1` | ❌ W0 | ⬜ pending |
| 03-01-T3 app selection->load wiring | 03-01 | 2 | PRV-02 (SC-4) | T-03-01-04 (stale load) | previewEpoch drop-guard; load is a Cmd not Update I/O | unit (driver) | `go test ./internal/app/ -run 'TestPreviewLoadIsCommand' -count=1` + `go test ./... -count=1` | ❌ W0 | ⬜ pending |
| 03-02-T1 chroma style + lex path | 03-02 | 3 | PRV-01 (SC-1) | T-03-02-02 (DoS) | Threshold before lex; whole-file lex in Cmd | unit | `go test ./internal/preview/ -run 'MiamiChromaStyle|HighlightFile|Load_' -count=1` | ❌ W0 | ⬜ pending |
| 03-02-T2 match theme roles + anchors | 03-02 | 3 | PRV-01 | — | N/A | unit | `go test ./internal/theme/ -count=1` | ❌ W0 | ⬜ pending |
| 03-02-T3 SGR match painter (Option B) | 03-02 | 3 | PRV-01 (SC-3) | T-03-02-01 (escape), T-03-02-03 (SGR) | No file-byte passthrough; bg injected, fg kept | unit (golden/substring) | `go test ./internal/panes/ -run 'PreviewMatchBlock' -count=1` + `go test ./internal/theme/ -run TestNoRawHexInPanes -count=1` + `go test ./... -count=1` | ❌ W0 | ⬜ pending |

*Status: ⬜ pending · ✅ green · ❌ red · ⚠️ flaky*

**Sampling continuity check:** No 3 consecutive tasks lack an automated verify — every task above has an `<automated>` command or (03-00-T1) a grep gate. All RED test files are created in Wave 0 (03-00) so 03-01/03-02 tasks turn them GREEN.

---

## Wave 0 Requirements

- [x] RED test stubs for the preview package (center-on-match math, lexer/lex-fallback, viewport-only highlight, match-span painter) — created by 03-00 Task 3
  - [x] `internal/preview/load_test.go` — TestLoad_Binary, TestLoad_LargeDegrade, TestHighlightFile_Go (PRV-01, D-08, D-09)
  - [x] `internal/preview/chromastyle_test.go` — TestMiamiChromaStyle (SC-1)
  - [x] `internal/panes/preview_test.go` — TestPreviewCenterOnMatch, TestPreviewCenterClamp, TestPreviewGutter, TestPreviewMatchBlock, TestPreviewError (PRV-02, D-03/D-04/D-07/D-10, error copy)
  - [x] `internal/app/preview_load_test.go` — TestPreviewLoadIsCommand (SC-4, stale-epoch drop)
- [x] `internal/preview` contract stubs compile (PreviewLoadedMsg/PreviewErrMsg/ReadAndHighlight/MiamiChromaStyle) — 03-00 Task 2
- [x] chroma/v2 added + go.sum committed — 03-00 Task 1
- [x] Existing `TestNoRawHexInPanes` auto-covers the new `preview.go` (no test change needed — SC-5)

---

## Manual-Only Verifications

| Behavior | Requirement | Why Manual | Test Instructions |
|----------|-------------|------------|-------------------|
| Visual legibility of match block over arbitrary Chroma colors (SC-3) | PRV-01 | Color contrast is perceptual | Open varied file types (go/ts/py/md/json), confirm the matched span is readable over each syntax color in the Miami-1984 theme and the opened match reads brighter than other on-screen occurrences |
| Theme-following syntax palette looks correct (SC-1) | PRV-01 | Aesthetic judgment | Confirm keywords=lavender, functions=cyan, strings=pastel pink, comments=muted — restrained, not neon |
| Large/minified file never freezes (SC-4) | PRV-01 | Real I/O timing | Open a multi-MB minified file; confirm the "Large file — showing plain text." notice appears and the UI stays responsive |

*Most behaviors have automated coverage; the perceptual/timing items above are the only manual checks.*

---

## Validation Sign-Off

- [x] All tasks have `<automated>` verify or Wave 0 dependencies
- [x] Sampling continuity: no 3 consecutive tasks without automated verify
- [x] Wave 0 covers all MISSING references
- [x] No watch-mode flags
- [x] Feedback latency < 30s
- [x] `nyquist_compliant: true` set in frontmatter

**Approval:** pending
