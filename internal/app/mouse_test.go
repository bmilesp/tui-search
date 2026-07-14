package app

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/panes"
	"tui-search/internal/preview"
	"tui-search/internal/search"
)

// Wave 5 tests for native mouse support (D-16): click-to-focus panes, click the
// (always-present, D-01 amended) replace row to focus it, and mouse-wheel scroll
// over results. The pure paneAt(x,y,w,h,leftPct) geometry helper is table-tested
// with NO tea model.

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
	// 120x40 frame, 30% left split → LeftWidth = 36. searchBarHeight = 11 (the
	// permanent replace row, D-01 amended), so rows 0..10 in the left column are the
	// search bar band — rows 3..4 are the replace sub-band — and rows 11..(BodyHeight
	// -1) are results; the help row is the last frame row (y = h-1 = 39).
	const w, h, leftPct = 120, 40, 30
	cases := []struct {
		name string
		x, y int
		want mouseZone
	}{
		{"query band", 5, 2, zoneSearchBar},
		{"replace sub-band", 5, 3, zoneReplaceRow},
		{"include band", 5, 6, zoneSearchBar},
		{"results band", 5, 20, zoneResults},
		{"preview column", 80, 20, zonePreview},
		{"help row", 5, 39, zoneNone},
		{"below frame", 5, 100, zoneNone},
		{"right of frame", 200, 5, zoneNone},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := paneAt(c.x, c.y, w, h, leftPct)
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

// TestClickFocusesReplaceRow asserts that clicking the (always-present, D-01
// amended) replace sub-band focuses the search bar AND sub-focuses the replace
// field — no reveal/open semantics — and arms a derive when matches exist.
func TestClickFocusesReplaceRow(t *testing.T) {
	m := newRoutingModel(t)
	seedOneMatch(&m, "/x/a.go", "alpha")

	// Click the replace sub-band (rows 3..4 in the left column).
	mm, cmd := m.handleMouse(mouseClick(5, 3))
	m = mm.(Model)
	if m.focus != FocusSearchBar {
		t.Fatalf("clicking the replace row should focus the search bar; got %v", m.focus)
	}
	if m.searchbar.SubFocus() != panes.SubReplace {
		t.Fatalf("clicking the replace row should sub-focus the replace field; got %v", m.searchbar.SubFocus())
	}
	if cmd == nil {
		t.Fatalf("focusing the replace row with matches present should arm an initial derive (cmd != nil)")
	}
}

// TestWheelScroll asserts a wheel-down over the results band advances the results
// cursor (a different match becomes selected), wheel-up retreats it, and a wheel
// event outside the results band is a no-op.
func TestWheelScroll(t *testing.T) {
	m := newRoutingModel(t)
	m.viewMode = viewResults // results-mode wheel scrolls the results list (D-07/D-12)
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

// TestPreviewWheelScroll asserts the D-16-AMENDED preview-pane wheel scroll: a
// wheel-down over the PREVIEW region advances the preview viewport offset, wheel-up
// retreats it, and a wheel over the preview must NOT move the results cursor (it
// scrolls only the preview). The preview is loaded with a tall file so the viewport
// has room to scroll.
func TestPreviewWheelScroll(t *testing.T) {
	m := newRoutingModel(t)

	// Load a tall file into the preview pane (current epoch) so the viewport can scroll.
	lines := make([]string, 100)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i+1)
	}
	m.previewEpoch++
	mm, _ := m.Update(preview.PreviewLoadedMsg{
		Epoch:      m.previewEpoch,
		Lines:      lines,
		LineNumber: 1, // centered at the top so there is downward room to scroll
		Lexed:      true,
	})
	m = mm.(Model)

	// Seed several results match rows so a stray results scroll would be observable.
	m.results.Reset()
	m.results.AddBegin("/x/a.go")
	rs := make([]search.Match, 0, 5)
	for i := 0; i < 5; i++ {
		rs = append(rs, search.Match{Path: "/x/a.go", LineNumber: i + 1, Line: "line", Submatches: []search.ByteRange{{Start: 0, End: 1}}})
	}
	m.results.AddMatches(rs)
	m.results.Finish(5)
	m.results.Home()

	beforeOffset := m.preview.YOffset()

	// Wheel-down over the preview column (x>=LeftWidth=36, y in the body band).
	mm, _ = m.handleMouse(mouseWheel(80, 20, tea.MouseWheelDown))
	m = mm.(Model)
	afterDown := m.preview.YOffset()
	if afterDown <= beforeOffset {
		t.Fatalf("wheel-down over the preview must advance the preview viewport; offset before=%d after=%d", beforeOffset, afterDown)
	}
	// The results cursor must be untouched by a preview-region wheel.
	if _, ok := m.results.SelectedMatch(); ok {
		t.Fatalf("wheel over the preview must NOT move the results cursor")
	}

	// Wheel-up over the preview retreats the viewport.
	mm, _ = m.handleMouse(mouseWheel(80, 20, tea.MouseWheelUp))
	m = mm.(Model)
	afterUp := m.preview.YOffset()
	if afterUp >= afterDown {
		t.Fatalf("wheel-up over the preview must retreat the preview viewport; offset down=%d up=%d", afterDown, afterUp)
	}
}
