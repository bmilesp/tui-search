package app

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/search"
)

// Wave: D-16 AMENDED (a left click in the results pane SELECTS the clicked row in
// addition to focusing the pane). These tests pin the click-Y → visible-row
// mapping, the preview-drive on a match-row click (the selectAndLoad seam), the
// scroll-offset accounting, and the inert below-the-rows click.

// seedResultsGroup loads one file group with n match rows into the model's results
// pane and finishes the stream, then homes the cursor.
func seedResultsGroup(m *Model, path string, n int) {
	m.results.Reset()
	m.results.AddBegin(path)
	ms := make([]search.Match, 0, n)
	for i := 0; i < n; i++ {
		ms = append(ms, search.Match{
			Path:       path,
			LineNumber: i + 1,
			Line:       "line",
			Submatches: []search.ByteRange{{Start: 0, End: 1}},
		})
	}
	m.results.AddMatches(ms)
	m.results.Finish(n)
	m.results.Home()
}

// resultsContentTopY is the frame Y of the FIRST body row of the results pane: the
// search-bar band (searchBarHeight rows) sits on top, then the results box top
// border (1 row), then the count header (1 row), then the body. Mirrors the
// geometry the mouse handler uses.
const resultsContentTopY = searchBarHeight + 2

// TestClickSelectsResultsRow asserts a left click on a results match row moves the
// results cursor to that row AND focuses the results pane (D-16 amended).
func TestClickSelectsResultsRow(t *testing.T) {
	m := newRoutingModel(t)
	m.viewMode = viewResults // results-mode click hit-tests the results list (D-07/D-16)
	seedResultsGroup(&m, "/x/a.go", 5)

	// Body row 0 is the file header; body row 1 is the first match (line 1); body
	// row 3 is the 3rd match (line 3). Click frame-Y for body row 3.
	mm, _ := m.handleMouse(mouseClick(5, resultsContentTopY+3))
	m = mm.(Model)

	if m.focus != FocusResults {
		t.Fatalf("clicking a results row should focus the results pane; got %v", m.focus)
	}
	got, ok := m.results.SelectedMatch()
	if !ok {
		t.Fatalf("clicking match-row Y should land the cursor on a match row")
	}
	if got.LineNumber != 3 {
		t.Fatalf("click on body row 3 should select the 3rd match (line 3); got line %d", got.LineNumber)
	}
}

// TestClickMatchRowDrivesPreview asserts that clicking a MATCH row drives the
// preview load seam (selectAndLoad): the model records the selection and emits a
// non-nil load Cmd, exactly as keyboard Enter does.
func TestClickMatchRowDrivesPreview(t *testing.T) {
	m := newRoutingModel(t)
	m.viewMode = viewResults // results-mode click drives the results preview (D-07/D-16)
	seedResultsGroup(&m, "/x/a.go", 5)

	mm, cmd := m.handleMouse(mouseClick(5, resultsContentTopY+2)) // body row 2 → match line 2
	m = mm.(Model)

	sel, ok := m.SelectedResult()
	if !ok {
		t.Fatalf("clicking a match row should record a selection (selectAndLoad)")
	}
	if sel.LineNumber != 2 {
		t.Fatalf("clicked selection should be line 2; got line %d", sel.LineNumber)
	}
	if cmd == nil {
		t.Fatalf("clicking a match row should emit the preview load Cmd (selectAndLoad seam)")
	}
}

// TestClickRespectsScrollOffset asserts the click-Y → visible-row mapping accounts
// for a non-zero scroll offset: after scrolling the list down, a click at the same
// frame-Y selects the row currently rendered there, not the row at that absolute
// index.
func TestClickRespectsScrollOffset(t *testing.T) {
	m := newRoutingModel(t)
	// Enough rows that the list scrolls within the results body viewport.
	seedResultsGroup(&m, "/x/a.go", 60)

	// Drive the cursor far down so scrollOffset becomes non-zero (End scrolls to the
	// bottom). Then the first visible body row is no longer visible-index 0.
	m.results.End()

	// Click the FIRST body row (frame Y = resultsContentTopY). With a non-zero scroll
	// offset this selects whatever row is rendered at the top of the viewport — a
	// match row well past line 1, proving the offset is applied.
	mm, _ := m.handleMouse(mouseClick(5, resultsContentTopY))
	m = mm.(Model)
	got, ok := m.results.SelectedMatch()
	if !ok {
		t.Fatalf("clicking the top visible body row after scrolling should land on a match row")
	}
	if got.LineNumber <= 1 {
		t.Fatalf("with a non-zero scroll offset, the top body row must NOT be line 1; got line %d", got.LineNumber)
	}
}

// TestClickBelowRowsInert asserts a click in the empty area below the last row does
// not crash and does not select an invalid index — it clamps to the last row.
func TestClickBelowRowsInert(t *testing.T) {
	m := newRoutingModel(t)
	m.viewMode = viewResults // results-mode click hit-tests the results list (D-07/D-16)
	seedResultsGroup(&m, "/x/a.go", 3) // header + 3 matches = 4 visible rows

	// Click far below the last rendered row but still inside the results band.
	mm, _ := m.handleMouse(mouseClick(5, resultsContentTopY+15))
	m = mm.(Model)

	if m.focus != FocusResults {
		t.Fatalf("clicking below the rows should still focus the results pane; got %v", m.focus)
	}
	got, ok := m.results.SelectedMatch()
	if !ok {
		t.Fatalf("clicking below the rows should clamp to the last match row")
	}
	if got.LineNumber != 3 {
		t.Fatalf("click below the rows should clamp to the last match (line 3); got line %d", got.LineNumber)
	}
}

// TestClickResultsHeaderRowNoPreview asserts clicking the file-header row selects it
// (focuses results) but drives NO preview load (a header has no match to preview).
func TestClickResultsHeaderRowNoPreview(t *testing.T) {
	m := newRoutingModel(t)
	seedResultsGroup(&m, "/x/a.go", 3)

	mm, cmd := m.handleMouse(mouseClick(5, resultsContentTopY)) // body row 0 → file header
	m = mm.(Model)

	if m.focus != FocusResults {
		t.Fatalf("clicking the header row should focus the results pane; got %v", m.focus)
	}
	if _, ok := m.results.SelectedMatch(); ok {
		t.Fatalf("clicking the file-header row should not select a match")
	}
	if cmd != nil {
		t.Fatalf("clicking a non-match (header) row should emit no preview load Cmd")
	}
}

// ensure the tea import is used even if a future edit drops a reference.
var _ = tea.MouseLeft
