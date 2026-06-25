package app

import (
	tea "charm.land/bubbletea/v2"
)

// mouseZone is the pane a mouse coordinate maps to (D-16). zoneReplaceRow is the
// sub-band of the search-bar region where the replace field renders when open; a
// click there focuses the search bar (and, when replace is closed, reveals it).
type mouseZone int

const (
	zoneNone       mouseZone = iota // help row / outside the frame — no focus change
	zoneSearchBar                   // the search-bar band (query/glob/toggle rows)
	zoneReplaceRow                  // the replace field's sub-band when open
	zoneResults                     // the results list band
	zonePreview                     // the right preview column
)

// wheelStep is the number of results rows a single mouse-wheel notch scrolls
// (D-16, Claude's discretion — 3 lines feels natural and matches common editors).
const wheelStep = 3

// paneAt is the PURE mouse hit-test (D-16 / T-05-11): it maps a zero-based cell
// coordinate (x,y) onto the 3-pane layout using the SAME computeLayout geometry the
// render uses, so a click can never focus a pane the user did not visibly click.
// It takes the frame size, the split percentage, and whether the replace row is
// open (which grows the search-bar band by replaceRowHeight). It is fully
// table-testable with no Bubble Tea model (PaneAtPure). Out-of-bounds coordinates
// and the help-bar row return zoneNone (no focus change, no stray reveal).
func paneAt(x, y, w, h, leftPct int, replaceOpen bool) mouseZone {
	lay := computeLayout(w, h, leftPct)
	if lay.TooSmall {
		return zoneNone
	}
	// Outside the frame entirely.
	if x < 0 || y < 0 || x >= w || y >= h {
		return zoneNone
	}
	// The help bar occupies the rows from BodyHeight to h-1 (always >= 1 row).
	if y >= lay.BodyHeight {
		return zoneNone
	}
	// Right column → the preview pane.
	if x >= lay.LeftWidth {
		return zonePreview
	}
	// Left column: the search-bar band sits on top, the results list below it. The
	// band grows by replaceRowHeight when the replace field is open (mirrors
	// relayout). The replace field renders in the LAST replaceRowHeight rows of the
	// open band → zoneReplaceRow; the rest of the band → zoneSearchBar.
	sbHeight := searchBarHeight
	if replaceOpen {
		sbHeight += replaceRowHeight
	}
	if y < sbHeight {
		if replaceOpen && y >= sbHeight-replaceRowHeight {
			return zoneReplaceRow
		}
		return zoneSearchBar
	}
	// Below the search-bar band and above the help bar → the results list.
	return zoneResults
}

// handleMouse routes a native Bubble Tea v2 mouse event (D-16). A LEFT click moves
// focus to the clicked pane; clicking the collapsed replace row (or the search-bar
// band while replace is closed) reveals + focuses the replace row via the SAME
// revealReplace() seam Ctrl+H uses. A mouse-wheel event over the results band
// scrolls the results cursor by wheelStep rows. Mouse input NEVER opens a modal or
// fires apply — it only moves focus, reveals the replace row, or scrolls
// (T-05-11). Any event in zoneNone (help row / out of bounds) is a no-op.
func (m Model) handleMouse(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch e := msg.(type) {
	case tea.MouseClickMsg:
		if e.Button != tea.MouseLeft {
			return m, nil // only the left button focuses/reveals
		}
		zone := paneAt(e.X, e.Y, m.width, m.height, m.leftPct, m.searchbar.ReplaceOpen())
		switch zone {
		case zoneReplaceRow:
			// Clicking the replace row focuses the search bar; if it was somehow closed
			// (defensive) the reveal seam opens it.
			if !m.searchbar.ReplaceOpen() {
				return m.revealReplace()
			}
			m.focus = FocusSearchBar
			m.searchbar.FocusReplace()
			return m, nil
		case zoneSearchBar:
			// Clicking the search-bar band reveals + focuses the replace row when it is
			// closed (the documented "click to reveal the replace row" affordance,
			// D-16); when it is already open the click just focuses the search bar.
			if !m.searchbar.ReplaceOpen() {
				return m.revealReplace()
			}
			m.focus = FocusSearchBar
			return m, nil
		case zoneResults:
			m.focus = FocusResults
			return m, nil
		case zonePreview:
			m.focus = FocusPreview
			return m, nil
		}
		return m, nil // zoneNone — no focus change

	case tea.MouseWheelMsg:
		zone := paneAt(e.X, e.Y, m.width, m.height, m.leftPct, m.searchbar.ReplaceOpen())
		if zone != zoneResults {
			return m, nil // wheel only scrolls over the results list
		}
		switch e.Button {
		case tea.MouseWheelDown:
			for i := 0; i < wheelStep; i++ {
				m.results.MoveDown()
			}
		case tea.MouseWheelUp:
			for i := 0; i < wheelStep; i++ {
				m.results.MoveUp()
			}
		}
		return m, nil
	}
	return m, nil
}
