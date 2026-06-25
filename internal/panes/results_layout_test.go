package panes

import (
	"strings"
	"testing"

	"tui-search/internal/search"
	"tui-search/internal/theme"
)

// Wave 2 RED tests for the virtualized flattened-row results model (plan 02-02
// Task 1). They cover the PURE height budget (computeResultsLayout), the cap +
// cancel-trigger contract of AddMatches (SC-4), and the verbatim state-branch
// copy from UI-SPEC §Copywriting. They mirror layout.go's table-test discipline.

func newTestResults() Results {
	s := theme.NewStyles(theme.Miami1984())
	r := NewResults(s)
	// Wide enough that single-line copy (banner / empty-state / error) is not
	// soft-wrapped across cells, so substring assertions stay contiguous.
	r.SetWidth(80)
	r.SetHeight(20)
	return r
}

// computeResultsLayout: header always 1; banner 1 only when truncated; body
// floors at 1; no overflow.
func TestComputeResultsLayout(t *testing.T) {
	cases := []struct {
		name      string
		innerH    int
		truncated bool
		wantHdr   int
		wantBody  int
		wantBan   int
	}{
		{"roomy untruncated", 20, false, 1, 19, 0},
		{"roomy truncated", 20, true, 1, 18, 1},
		{"tight untruncated floors body at 1", 1, false, 1, 1, 0},
		{"tight truncated floors body at 1", 1, true, 1, 1, 1},
		{"zero floors body at 1", 0, false, 1, 1, 0},
		{"two rows untruncated", 2, false, 1, 1, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			hdr, body, ban := computeResultsLayout(c.innerH, c.truncated)
			if hdr != c.wantHdr {
				t.Fatalf("header = %d, want %d", hdr, c.wantHdr)
			}
			if body != c.wantBody {
				t.Fatalf("body = %d, want %d", body, c.wantBody)
			}
			if ban != c.wantBan {
				t.Fatalf("banner = %d, want %d", ban, c.wantBan)
			}
			if body < 1 {
				t.Fatalf("body must floor at 1, got %d", body)
			}
		})
	}
}

func mkMatches(n int) []search.Match {
	out := make([]search.Match, n)
	for i := range out {
		out[i] = search.Match{Path: "a.go", LineNumber: i + 1, Line: "x"}
	}
	return out
}

// TestScrollOffsetClampedToBottom asserts the scroll offset never pushes the LAST
// visible row past the bottom of the viewport (the "falls off the screen" bug): for
// a list longer than the body, max scrollOffset == max(0, totalVisible - body), for
// both cursor/arrow scroll (End / repeated MoveDown) and the mouse-wheel path (which
// drives the same MoveDown → clampCursor).
func TestScrollOffsetClampedToBottom(t *testing.T) {
	r := newTestResults() // height 20 → body 19 (1 header row), untruncated
	r.AddBegin("a.go")
	r.AddMatches(mkMatches(200)) // 1 file header + 200 match rows = 201 visible
	r.Finish(200)

	totalVisible := len(r.visibleRows())
	_, body, _ := computeResultsLayout(r.height, r.truncated)
	maxOffset := totalVisible - body
	if maxOffset < 0 {
		maxOffset = 0
	}

	// Jump to the bottom (cursor/arrow path).
	r.End()
	if r.scrollOffset > maxOffset {
		t.Fatalf("End: scrollOffset %d exceeds clamp %d (last row scrolled off screen)", r.scrollOffset, maxOffset)
	}
	if r.scrollOffset != maxOffset {
		t.Fatalf("End: scrollOffset should rest at the clamp %d; got %d", maxOffset, r.scrollOffset)
	}

	// Over-scroll past the end with many MoveDown calls (mouse-wheel path drives the
	// same MoveDown). The offset must STILL be clamped, never running off the end.
	for i := 0; i < totalVisible+50; i++ {
		r.MoveDown()
	}
	if r.scrollOffset > maxOffset {
		t.Fatalf("over-scroll: scrollOffset %d exceeds clamp %d", r.scrollOffset, maxOffset)
	}

	// The rendered body must paint a full viewport of rows at the bottom (no blank
	// fold): exactly body rows are visible from the clamped offset.
	if n := totalVisible - r.scrollOffset; n < body {
		t.Fatalf("at the bottom the viewport should stay full: %d rows below offset, want >= %d", n, body)
	}
}

// AddMatches caps at ResultCap, sets truncated, stops growing, and returns true
// EXACTLY on the call that appends the 2000th match (SC-4 cancel trigger).
func TestAddMatchesCapAndCancelTrigger(t *testing.T) {
	r := newTestResults()
	r.AddBegin("a.go")

	// Feed 1999 matches in one go — under cap, must NOT trigger.
	if hit := r.AddMatches(mkMatches(search.ResultCap - 1)); hit {
		t.Fatalf("under-cap AddMatches must return false")
	}
	if r.Truncated() {
		t.Fatalf("must not be truncated under cap")
	}

	// The call that appends the 2000th match must return true exactly once.
	if hit := r.AddMatches(mkMatches(1)); !hit {
		t.Fatalf("the call appending the 2000th match must return true (cancel trigger)")
	}
	if !r.Truncated() {
		t.Fatalf("truncated must be set once cap is hit")
	}
	capCount := r.MatchRowCount()
	if capCount != search.ResultCap {
		t.Fatalf("match rows = %d, want exactly ResultCap=%d", capCount, search.ResultCap)
	}

	// Any further AddMatches after the cap is already hit must return false and
	// not grow the row set.
	if hit := r.AddMatches(mkMatches(50)); hit {
		t.Fatalf("post-cap AddMatches must return false")
	}
	if r.MatchRowCount() != search.ResultCap {
		t.Fatalf("rows grew past cap: %d", r.MatchRowCount())
	}
}

// AddMatches returns true on a single multi-match call that crosses the cap.
func TestAddMatchesCrossesCapInOneCall(t *testing.T) {
	r := newTestResults()
	r.AddBegin("a.go")
	if hit := r.AddMatches(mkMatches(search.ResultCap + 500)); !hit {
		t.Fatalf("a single call crossing the cap must return true")
	}
	if r.MatchRowCount() != search.ResultCap {
		t.Fatalf("rows = %d, want capped at %d", r.MatchRowCount(), search.ResultCap)
	}
}

// View renders the verbatim no-results copy.
func TestViewNoResults(t *testing.T) {
	r := newTestResults()
	r.Finish(0) // 0 matches after a run → no-results state
	out := r.View(true)
	if !strings.Contains(out, "No matches.") {
		t.Fatalf("no-results view must contain 'No matches.'; got:\n%s", out)
	}
	if !strings.Contains(out, "Adjust your query, globs, or toggles.") {
		t.Fatalf("no-results view must contain the faint adjust hint; got:\n%s", out)
	}
}

// View renders the verbatim truncation banner when truncated.
func TestViewTruncationBanner(t *testing.T) {
	r := newTestResults()
	r.AddBegin("a.go")
	r.AddMatches(mkMatches(search.ResultCap))
	r.Finish(search.ResultCap)
	out := r.View(true)
	if !strings.Contains(out, "Showing first 2000 matches — narrow your search to see more.") {
		t.Fatalf("truncated view must contain the verbatim banner; got:\n%s", out)
	}
}

// Count header singularizes at 1.
func TestViewCountSingularization(t *testing.T) {
	r := newTestResults()
	r.AddBegin("a.go")
	r.AddMatches(mkMatches(1))
	r.EndFile("a.go", 1)
	r.Finish(1)
	out := r.View(true)
	if !strings.Contains(out, "1 match in 1 file") {
		t.Fatalf("count must singularize to '1 match in 1 file'; got:\n%s", out)
	}
}

// Count header pluralizes above 1.
func TestViewCountPlural(t *testing.T) {
	r := newTestResults()
	r.AddBegin("a.go")
	r.AddMatches(mkMatches(3))
	r.EndFile("a.go", 3)
	r.AddBegin("b.go")
	r.AddMatches(mkMatches(2))
	r.EndFile("b.go", 2)
	r.Finish(5)
	out := r.View(true)
	if !strings.Contains(out, "5 matches in 2 files") {
		t.Fatalf("count must read '5 matches in 2 files'; got:\n%s", out)
	}
}

// Empty (no search yet) state shows the unchanged Phase-1 copy.
func TestViewEmptyState(t *testing.T) {
	r := newTestResults()
	out := r.View(false)
	if !strings.Contains(out, "No search yet — type a query and press Enter.") {
		t.Fatalf("empty state must keep the Phase-1 copy; got:\n%s", out)
	}
}

// Error state surfaces the rg stderr first line inline.
func TestViewErrorState(t *testing.T) {
	r := newTestResults()
	r.SetError("regex parse error: unclosed group")
	out := r.View(true)
	if !strings.Contains(out, "regex parse error: unclosed group") {
		t.Fatalf("error state must surface the rg stderr line inline; got:\n%s", out)
	}
}

// Navigation: cursor moves over visible rows and collapse hides match rows.
func TestNavAndCollapse(t *testing.T) {
	r := newTestResults()
	r.AddBegin("a.go")
	r.AddMatches(mkMatches(3))
	r.EndFile("a.go", 3)
	r.Finish(3)

	// Cursor starts at 0 (the file header). Move down onto a match row.
	r.MoveDown()
	if m, ok := r.SelectedMatch(); !ok || m.LineNumber != 1 {
		t.Fatalf("after one MoveDown, selected match should be line 1; ok=%v m=%+v", ok, m)
	}
	r.MoveDown()
	if m, ok := r.SelectedMatch(); !ok || m.LineNumber != 2 {
		t.Fatalf("after two MoveDown, selected match should be line 2; got %+v ok=%v", m, ok)
	}

	// Collapse the group from the header: jump home, toggle, then a MoveDown
	// must NOT land on a match (they are hidden).
	r.Home()
	r.ToggleCollapse()
	r.MoveDown()
	if _, ok := r.SelectedMatch(); ok {
		t.Fatalf("collapsed group must hide match rows from selection")
	}
}
