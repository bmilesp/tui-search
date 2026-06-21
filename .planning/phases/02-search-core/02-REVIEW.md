---
phase: 02-search-core
reviewed: 2026-06-21T00:00:00Z
depth: standard
files_reviewed: 21
files_reviewed_list:
  - internal/app/app.go
  - internal/app/app_test.go
  - internal/app/keys.go
  - internal/app/results_nav_test.go
  - internal/app/results_stream_test.go
  - internal/app/toggles_test.go
  - internal/panes/results.go
  - internal/panes/results_layout_test.go
  - internal/panes/searchbar.go
  - internal/panes/searchbar_test.go
  - internal/search/args.go
  - internal/search/args_test.go
  - internal/search/exit_test.go
  - internal/search/highlight.go
  - internal/search/highlight_test.go
  - internal/search/message.go
  - internal/search/message_test.go
  - internal/search/stream.go
  - internal/search/stream_test.go
  - internal/theme/styles.go
  - internal/theme/styles_phase2_test.go
  - main.go
findings:
  critical: 0
  warning: 4
  info: 3
  total: 7
status: resolved
resolution: All 7 findings fixed in commits 01dedf0, cc7e626, e94f97a, 08e9808/9dd8888, 622ef69, b5ba41f. build/vet/test green.
---

# Phase 02: Code Review Report

**Reviewed:** 2026-06-21
**Depth:** standard
**Files Reviewed:** 21
**Status:** issues_found

## Summary

Reviewed the full Phase 2 (search-core) implementation: the epoch/cancel/stream slice in `app.go`, the ripgrep argv builder (`args.go`), NDJSON decoder (`message.go`), streaming runner (`stream.go`), byte-offset highlight converter (`highlight.go`), the virtualized results pane (`results.go`), the sub-focus search bar (`searchbar.go`), theme styles (`styles.go`), and the companion test suites.

The argv construction is correctly using `exec.CommandContext` with a `[]string` slice and `--` separator — no shell injection surface. The epoch-drop stale-guard, context lifecycle, and WaitForMsg channel pump all appear correct in normal operation. The byte-to-rune offset conversion in `highlight.go` is correct for the standard cases (ASCII, accented, CJK, tab expansion).

Two correctness defects stand out: a contradictory display after the 2000-result cap is hit (the match count header shows "0 matches" while the truncation banner says "Showing first 2000 matches"), and a height constant that is stale by one row after the toggle bar was added to the search bar, causing the results pane to be allocated one fewer row than available.

## Narrative Findings (AI reviewer)

## Warnings

### WR-01: Cap-triggered cancel leaves match count permanently at zero

**File:** `internal/panes/results.go:158-168`, `internal/app/app.go:145-148`

**Issue:** When the 2000-result cap is hit, `app.go` calls `m.cancel()` to kill `rg`. The killed process exits without emitting a `summary` JSON line, so `Results.Finish()` — the only method that sets `r.matches` — is never called. `r.matches` stays at 0. The results pane then renders (via `renderList`) with a count header that reads **"0 matches in N files"** while the truncation banner simultaneously reads **"Showing first 2000 matches — narrow your search to see more."** These two strings directly contradict each other and will confuse users.

The `ErrMsg` path triggered by the killed-rg exit does reach `stopSearch()` (because `SetError("")` is a no-op but `stopSearch` is still called), so the spinner and `inFlight` flag are correctly cleared. Only the count is wrong.

**Fix:** In the `MatchBatchMsg` handler, when `hitCap` is true, call `m.results.Finish(search.ResultCap)` immediately before (or instead of relying on the rg summary) so the header matches the cap value shown in the banner:

```go
case search.MatchBatchMsg:
    if msg.Epoch != m.searchEpoch {
        return m, nil
    }
    if hitCap := m.results.AddMatches(msg.Matches); hitCap && m.cancel != nil {
        m.results.Finish(search.ResultCap) // set count before killing rg
        m.cancel()
    }
    return m, search.WaitForMsg(m.streamCh)
```

Alternatively, `Results.AddMatches` could call `r.matches = search.ResultCap` when it sets `r.truncated = true`, keeping the fix self-contained inside the results model.

---

### WR-02: `searchBarHeight` constant is one row too small after toggle bar was added

**File:** `internal/app/app.go:42`, `internal/app/app.go:393-395`

**Issue:** The `searchBarHeight = 8` constant (defined as a comment in `app.go` line 42 and used in `relayout()`) was written to accommodate "three labeled textinput fields + the rounded border." That is 6 content rows + 2 border rows = 8. However, Plan 02-03 added a toggle bar (the `b.toggleBarView()` row in `searchbar.go:View()`), making the search bar's actual rendered height **7 content rows + 2 border rows = 9**. The constant was not updated.

Impact: `relayout()` computes `resultsOuterH = lay.BodyHeight - searchBarHeight = lay.BodyHeight - 8`. Since the search bar actually occupies 9 rows, `resultsOuterH` is 1 row larger than the actual remaining space. The results pane's `SetHeight` receives a value 1 row too large (`resultsInnerH = resultsOuterH - 2`). The results pane's `Style.Height()` clips its content to this height, which overflows the available terminal area by 1 row at the bottom.

**Fix:** Update the constant and its comment:

```go
// searchBarHeight is the outer height (border included) reserved for the search bar.
// Three labeled textinput fields + the 1-row toggle bar + the rounded border = 9.
const searchBarHeight = 9
```

---

### WR-03: `HighlightLine` can produce a split-multibyte byte range at the truncation boundary

**File:** `internal/search/highlight.go:47-75`

**Issue:** After tab expansion, `ansi.TruncateWc` appends an ellipsis character "…" (U+2026, 3 UTF-8 bytes: `E2 80 A6`). The subsequent line `lineBytes := len(line)` measures the byte length of the expanded-and-truncated string. A submatch whose shifted `end` falls inside the 3-byte "…" sequence (e.g. `end = lineBytes - 2`) is not fully filtered by the `end > lineBytes` clamp (since `end < lineBytes`) but still points into the middle of the multibyte ellipsis. `utf8.RuneCountInString(line[:end])` then counts the partial "…" bytes as individual `RuneError` replacements, producing an off-by-one rune index passed to `lipgloss.StyleRunes`.

In practice this requires a match that spans exactly the cell where the ellipsis is inserted, which is uncommon. The existing test for truncation (`TestHighlightLine "line longer than maxCells"`) does not cover this boundary because the submatches are at the beginning of the line, not near the truncation point.

**Fix:** After clamping `end` to `lineBytes`, additionally clamp it to the start of any trailing non-ASCII bytes to avoid pointing into a multibyte sequence. A robust approach is to ensure the end index is always at a valid rune boundary:

```go
// Clamp to a valid UTF-8 rune boundary.
for end > 0 && !utf8.RuneStart(line[end-1]) {
    end--
}
```

Alternatively, add a test case with a submatch near the truncation boundary to document and validate the current behavior.

---

### WR-04: Empty query is not guarded before launching `rg`

**File:** `internal/app/app.go:269`, `internal/app/app.go:342-367`

**Issue:** The `Submit` (Enter) key in `handleSearchBarKey` calls `m.rerunSearch()` unconditionally, even when `m.searchbar.Query()` is empty. `BuildArgs` then produces `["--json", "-i", "-F", "--", "", "."]`. Ripgrep interprets an empty pattern as "match every line," which on a large codebase generates tens of thousands of matches and runs until the 2000-result cap is hit. The `afterControlChange` helper correctly guards `if m.searchbar.Query() == "" { return m, nil }`, but the `Submit` path bypasses this guard entirely.

**Fix:** Add the same empty-query guard to `handleSearchBarKey` before calling `rerunSearch`:

```go
case key.Matches(msg, m.keys.Submit):
    if m.searchbar.Query() == "" {
        return m, nil
    }
    return m.rerunSearch()
```

---

## Info

### IN-01: `arbitraryData.decode()` returns `a.Text` (always `""`) on base64 fallback — misleading tail

**File:** `internal/search/message.go:99-109`

**Issue:** The last line of `decode()` is `return a.Text` rather than `return ""`. When both `Text` and `Bytes` are empty, or when base64 decoding fails, `a.Text` is `""` — so the behavior is correct. But a future reader may misread the intent as "return the text field" when it unconditionally returns the zero value.

**Fix:**
```go
return "" // both fields empty, or Bytes present but invalid base64
```

---

### IN-02: `Results.MatchRowCount()` is called once per batch inside `AddMatches` but also inside `Finish()` — easily replaced by a maintained counter

**File:** `internal/panes/results.go:87-95`, `131`, `163`

**Issue:** `MatchRowCount()` scans all rows in `O(n)` to count `rowMatch` entries. It is called at the start of every `AddMatches` call and once inside `Finish`. The scan is correct and at 2000 matches the cost is negligible, but `r.rows` already grows monotonically under `AddMatches`, so an in-line counter (`r.matchCount int`) maintained alongside `r.rows` would eliminate the scan entirely and make the cap check trivially `O(1)`.

**Fix:** Add `matchCount int` to the `Results` struct, increment it in `AddMatches`, reset it in `Reset`, and replace `r.MatchRowCount()` callers with `r.matchCount`.

---

### IN-03: No test exercises the cap-triggered cancel path end-to-end

**File:** `internal/panes/results_layout_test.go`, `internal/app/results_stream_test.go`

**Issue:** `TestAddMatchesCapAndCancelTrigger` and `TestAddMatchesCrossesCapInOneCall` verify that `AddMatches` returns `true` at the cap and that `Truncated()` is set. However, no test checks the full round-trip: cap triggers `m.cancel()` in `app.go`, rg is killed, an `ErrMsg{Line:""}` arrives, `stopSearch()` is called, and the resulting rendered state is inspected. The contradictory "0 matches" / "Showing first 2000 matches" display (WR-01) is not caught by any existing test.

**Fix:** Add an app-layer test that seeds 2000 matches via the canned-channel driver, verifies the truncation banner is present, and verifies the count header is non-zero (e.g., `"2000 matches"`).

---

_Reviewed: 2026-06-21_
_Reviewer: Claude (gsd-code-reviewer)_
_Depth: standard_
