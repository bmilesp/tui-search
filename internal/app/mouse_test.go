package app

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/search"
)

// Wave 5 tests for native mouse support (D-16): click-to-focus panes, click the
// collapsed replace row to reveal+focus it, and mouse-wheel scroll over results.
// The pure paneAt(x,y,w,h,leftPct,replaceOpen) geometry helper is table-tested
// with NO tea model (PaneAtPure).

// mouseClick builds a left-button click at (x,y).
func mouseClick(x, y int) tea.MouseClickMsg {
	return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}
}

// mouseWheel builds a wheel event (up/down) at (x,y).
func mouseWheel(x, y int, btn tea.MouseButton) tea.MouseWheelMsg {
	return tea.MouseWheelMsg{X: x, Y: y, Button: btn}
}

// TestPaneAtPure table-tests the pure hit-test helper for representative
// coordinates: left search-bar band, left results band, right preview column, and
// out-of-bounds (help row / beyond frame) → zoneNone.
func TestPaneAtPure(t *testing.T) {
	// 120x40 frame, 30% left split → LeftWidth = 36. searchBarHeight = 9, so
	// rows 0..8 in the left column are the search bar; rows 9..(BodyHeight-1) are
	// results; the help row is the last frame row (y = h-1 = 39); BodyHeight = 39.
	const w, h, leftPct = 120, 40, 30
	cases := []struct {
		name        string
		x, y        int
		replaceOpen bool
		want        mouseZone
	}{
		{"search bar band", 5, 2, false, zoneSearchBar},
		{"results band", 5, 20, false, zoneResults},
		{"preview column", 80, 20, false, zonePreview},
		{"help row", 5, 39, false, zoneNone},
		{"below frame", 5, 100, false, zoneNone},
		{"right of frame", 200, 5, false, zoneNone},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := paneAt(c.x, c.y, w, h, leftPct, c.replaceOpen)
			if got != c.want {
				t.Fatalf("paneAt(%d,%d) = %v; want %v", c.x, c.y, got, c.want)
			}
		})
	}
}

// TestClickFocus asserts a left click in each band sets the corresponding focus.
func TestClickFocus(t *testing.T) {
	m := newRoutingModel(t) // 120x40
	// Click the results band.
	mm, _ := m.handleMouse(mouseClick(5, 20))
	m = mm.(Model)
	if m.focus != FocusResults {
		t.Fatalf("click in results band should focus results; got %v", m.focus)
	}
	// Click the preview column.
	mm, _ = m.handleMouse(mouseClick(80, 20))
	m = mm.(Model)
	if m.focus != FocusPreview {
		t.Fatalf("click in preview column should focus preview; got %v", m.focus)
	}
	// Click the search-bar band.
	mm, _ = m.handleMouse(mouseClick(5, 2))
	m = mm.(Model)
	if m.focus != FocusSearchBar {
		t.Fatalf("click in search-bar band should focus searchbar; got %v", m.focus)
	}
}

// TestClickRevealsReplace asserts that with replace closed, a click on the
// search-bar band reveals + focuses the replace row (the documented click target
// for "reveal the replace row"), and arms a derive when matches exist.
func TestClickRevealsReplace(t *testing.T) {
	m := newRoutingModel(t)
	seedOneMatch(&m, "/x/a.go", "alpha")
	if m.searchbar.ReplaceOpen() {
		t.Fatalf("replace must start closed")
	}
	mm, cmd := m.handleMouse(mouseClick(5, 2))
	m = mm.(Model)
	if !m.searchbar.ReplaceOpen() {
		t.Fatalf("clicking the search-bar band (replace closed) should reveal the replace row")
	}
	if m.focus != FocusSearchBar {
		t.Fatalf("reveal should focus the search bar; got %v", m.focus)
	}
	if cmd == nil {
		t.Fatalf("revealing with matches present should arm an initial derive (cmd != nil)")
	}
}

// TestWheelScroll asserts a wheel-down over the results band advances the results
// cursor (a different match becomes selected), wheel-up retreats it, and a wheel
// event outside the results band is a no-op.
func TestWheelScroll(t *testing.T) {
	m := newRoutingModel(t)
	// Seed a file group with several match rows so the cursor has room to move.
	m.results.Reset()
	m.results.AddBegin("/x/a.go")
	ms := make([]search.Match, 0, 5)
	for i := 0; i < 5; i++ {
		ms = append(ms, search.Match{Path: "/x/a.go", LineNumber: i + 1, Line: "line", Submatches: []search.ByteRange{{Start: 0, End: 1}}})
	}
	m.results.AddMatches(ms)
	m.results.Finish(5)
	m.results.Home() // cursor at the file header (row 0)

	before, _ := m.results.SelectedMatch()
	mm, _ := m.handleMouse(mouseWheel(5, 20, tea.MouseWheelDown))
	m = mm.(Model)
	afterDown, okDown := m.results.SelectedMatch()
	if !okDown {
		t.Fatalf("wheel-down over results should move the cursor onto a match row")
	}
	_ = before

	// Wheel-up retreats.
	mm, _ = m.handleMouse(mouseWheel(5, 20, tea.MouseWheelUp))
	m = mm.(Model)
	afterUp, _ := m.results.SelectedMatch()
	if afterUp.LineNumber == afterDown.LineNumber && okDown {
		t.Fatalf("wheel-up should retreat the cursor from the wheel-down position")
	}

	// A wheel event in the preview column is a no-op for results.
	m.results.Home()
	mm, _ = m.handleMouse(mouseWheel(80, 20, tea.MouseWheelDown))
	m = mm.(Model)
	if _, ok := m.results.SelectedMatch(); ok {
		t.Fatalf("wheel over the preview column must NOT scroll the results pane")
	}
}
