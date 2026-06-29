package panes

import (
	"testing"

	"tui-search/internal/search"
	"tui-search/internal/theme"
)

// Wave: D-16 AMENDED (mouse click selects the clicked results row). These tests
// pin SelectVisibleRow — the visible-projection cursor setter the app's mouse
// handler calls to move the results cursor to a clicked row. It must clamp to the
// valid visible range, respect collapsed groups + the scroll offset, and never
// select an invalid index.

// seedResultsRows builds a single file group with n match rows, finished.
func seedResultsRows(t *testing.T, n int) Results {
	t.Helper()
	r := NewResults(theme.NewStyles(theme.Miami1984()))
	r.SetWidth(40)
	r.SetHeight(20)
	r.Reset()
	r.AddBegin("/x/a.go")
	ms := make([]search.Match, 0, n)
	for i := 0; i < n; i++ {
		ms = append(ms, search.Match{
			Path:       "/x/a.go",
			LineNumber: i + 1,
			Line:       "line",
			Submatches: []search.ByteRange{{Start: 0, End: 1}},
		})
	}
	r.AddMatches(ms)
	r.Finish(n)
	return r
}

// TestSelectVisibleRowMovesCursor asserts SelectVisibleRow(i) moves the cursor to
// the i-th VISIBLE row. Visible row 0 is the file header; visible row 1..n are the
// match rows. Selecting a match-row index lands SelectedMatch on that match.
func TestSelectVisibleRowMovesCursor(t *testing.T) {
	r := seedResultsRows(t, 5)
	r.Home() // cursor at the file header (visible row 0)

	// Visible row 3 → the 3rd match row (header is index 0, matches are 1..5).
	r.SelectVisibleRow(3)
	got, ok := r.SelectedMatch()
	if !ok {
		t.Fatalf("SelectVisibleRow(3) should land on a match row")
	}
	if got.LineNumber != 3 {
		t.Fatalf("SelectVisibleRow(3) selected line %d; want 3", got.LineNumber)
	}
}

// TestSelectVisibleRowClampsBelow asserts an index past the last visible row is
// clamped to the last row (no crash, no invalid index) — clicking the empty area
// below the rows selects the last row rather than panicking.
func TestSelectVisibleRowClampsBelow(t *testing.T) {
	r := seedResultsRows(t, 3)
	r.Home()

	r.SelectVisibleRow(999) // way past the end
	got, ok := r.SelectedMatch()
	if !ok {
		t.Fatalf("clamped selection should land on the last (match) row")
	}
	if got.LineNumber != 3 {
		t.Fatalf("SelectVisibleRow(999) should clamp to the last match (line 3); got line %d", got.LineNumber)
	}
}

// TestSelectVisibleRowClampsNegative asserts a negative index clamps to row 0 (the
// file header) — defensive, never an out-of-range cursor.
func TestSelectVisibleRowClampsNegative(t *testing.T) {
	r := seedResultsRows(t, 3)
	r.End() // cursor at the last row

	r.SelectVisibleRow(-5)
	// Row 0 is the file header — SelectedMatch is false there, but it must not crash
	// and must not leave the cursor on an invalid index.
	if _, ok := r.SelectedMatch(); ok {
		t.Fatalf("SelectVisibleRow(-5) should clamp to the file header (no match selected)")
	}
}

// TestSelectVisibleRowRespectsCollapse asserts the index maps to the VISIBLE
// projection (collapsed groups hidden), not the raw rows slice. With the first
// group collapsed its match rows vanish from the projection, so visible row 1 is
// the SECOND file header, and row 2 is that group's first match.
func TestSelectVisibleRowRespectsCollapse(t *testing.T) {
	r := NewResults(theme.NewStyles(theme.Miami1984()))
	r.SetWidth(40)
	r.SetHeight(20)
	r.Reset()
	r.AddBegin("/x/a.go")
	r.AddMatches([]search.Match{
		{Path: "/x/a.go", LineNumber: 1, Line: "line", Submatches: []search.ByteRange{{Start: 0, End: 1}}},
		{Path: "/x/a.go", LineNumber: 2, Line: "line", Submatches: []search.ByteRange{{Start: 0, End: 1}}},
	})
	r.AddBegin("/x/b.go")
	r.AddMatches([]search.Match{
		{Path: "/x/b.go", LineNumber: 7, Line: "line", Submatches: []search.ByteRange{{Start: 0, End: 1}}},
	})
	r.Finish(3)

	// Collapse the first group (cursor at row 0 → its header).
	r.Home()
	r.ToggleCollapse()

	// Visible projection now: [a.go header], [b.go header], [b.go match line 7].
	r.SelectVisibleRow(2)
	got, ok := r.SelectedMatch()
	if !ok {
		t.Fatalf("SelectVisibleRow(2) with the first group collapsed should land on a match row")
	}
	if got.LineNumber != 7 {
		t.Fatalf("collapsed projection: visible row 2 should be b.go line 7; got line %d", got.LineNumber)
	}
}
