package app

import (
	tea "charm.land/bubbletea/v2"

	"tui-search/internal/explorer"
)

// mouseZone is the pane a mouse coordinate maps to (D-16). zoneReplaceRow is the
// sub-band of the (always-present, D-01 amended) search-bar region where the
// replace field renders; a click there focuses the replace field specifically.
type mouseZone int

const (
	zoneNone       mouseZone = iota // help row / outside the frame — no focus change
	zoneSearchBar                   // the search-bar band (query/glob/toggle rows)
	zoneReplaceRow                  // the replace field's sub-band
	zoneResults                     // the results list band
	zonePreview                     // the right preview column
)

// wheelStep is the number of results rows / preview lines a single mouse-wheel notch
// scrolls (D-16, Claude's discretion — 3 lines feels natural and matches common
// editors). Both the results pane and the preview pane (D-16 AMENDED) use the same step.
const wheelStep = 3

// replaceRowBand describes where the (always-present, D-01 amended) replace field
// renders WITHIN the search-bar band, as zero-based rows from the band top:
// row 0 is the pane's top border, rows 1-2 are the query label+input, and rows 3-4
// are the replace label+input. A click in [replaceRowTop, replaceRowTop+
// replaceRowHeight) focuses the replace field specifically; the rest of the band
// focuses the search bar generally.
const (
	replaceRowTop    = 3 // first row of the replace sub-band (after border + query rows)
	replaceRowHeight = 2 // the replace label + textinput
)

// resultsBodyTopY is the frame Y of the FIRST body row of the results pane (D-16
// AMENDED — click-to-select). The search-bar band occupies rows
// [0, searchBarHeight); the results box's top border is the next row
// (searchBarHeight), the count header the row after (searchBarHeight+1), so the
// first virtualized body row sits at searchBarHeight+2. A results-zone click's
// body-row offset is e.Y - resultsBodyTopY (clamped at 0 for the border/header).
const resultsBodyTopY = searchBarHeight + 2

// treeBodyTopY is the frame Y of the FIRST body row of the file-explorer tree (D-16 /
// D-12 — click-to-select in explorer view). Unlike the results pane the tree has NO
// count header (Tree.renderBody starts at the first row after the box border), so its
// body sits ONE row higher than the results body: the search-bar band occupies rows
// [0, searchBarHeight), the tree box's top border is the next row (searchBarHeight),
// and the first virtualized tree row is searchBarHeight+1. An explorer-zone click's
// body-row offset is e.Y - treeBodyTopY (clamped at 0 for the border row).
const treeBodyTopY = searchBarHeight + 1

// paneAt is the PURE mouse hit-test (D-16 / T-05-11): it maps a zero-based cell
// coordinate (x,y) onto the 3-pane layout using the SAME computeLayout geometry the
// render uses, so a click can never focus a pane the user did not visibly click.
// It takes the frame size and the split percentage; the replace row is always
// present (D-01 amended), so the search-bar band is a fixed searchBarHeight tall.
// It is fully table-testable with no Bubble Tea model. Out-of-bounds coordinates
// and the help-bar row return zoneNone (no focus change).
func paneAt(x, y, w, h, leftPct int) mouseZone {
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
	// Left column: the fixed-height search-bar band sits on top, the results list
	// below it. Within the band, the replace field's sub-band (rows
	// [replaceRowTop, replaceRowTop+replaceRowHeight)) maps to zoneReplaceRow so a
	// click there focuses the replace field; the rest of the band → zoneSearchBar.
	if y < searchBarHeight {
		if y >= replaceRowTop && y < replaceRowTop+replaceRowHeight {
			return zoneReplaceRow
		}
		return zoneSearchBar
	}
	// Below the search-bar band and above the help bar → the results list.
	return zoneResults
}

// previewLocal maps a frame coordinate onto the preview pane's INNER content
// space (0,0 = the first cell inside the border): the right column starts at
// LeftWidth, and the rounded border consumes one row/column on each side. The
// Preview pane itself resolves the gutter, notice row, and scroll offset.
func (m Model) previewLocal(x, y int) (int, int) {
	lay := computeLayout(m.width, m.height, m.leftPct)
	return x - lay.LeftWidth - 1, y - 1
}

// handleMouse routes a native Bubble Tea v2 mouse event (D-16). A LEFT click moves
// focus to the clicked pane; clicking the (always-present, D-01 amended) replace
// row focuses the replace field specifically — there is no reveal/open semantics
// anymore. A mouse-wheel event over the results band scrolls the results cursor by
// wheelStep rows; a wheel event over the PREVIEW band scrolls the preview viewport by
// wheelStep lines (D-16 AMENDED). A left press in the PREVIEW band additionally
// anchors a drag text-selection: motion events (cell-motion mode reports them only
// while a button is held) extend it, release finishes it, and Ctrl+Shift+C copies
// it (handleKey). Mouse input NEVER opens a modal or fires apply — it only moves
// focus, selects text, or scrolls (T-05-11). Any event in zoneNone (help row / out
// of bounds) is a no-op.
func (m Model) handleMouse(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch e := msg.(type) {
	case tea.MouseClickMsg:
		if e.Button != tea.MouseLeft {
			return m, nil // only the left button focuses
		}
		// Any left press supersedes a previous preview selection: a press inside
		// the preview re-anchors below; a press anywhere else discards it (the
		// familiar editor convention — click away to deselect).
		m.preview.ClearSelection()
		zone := paneAt(e.X, e.Y, m.width, m.height, m.leftPct)
		switch zone {
		case zoneReplaceRow:
			// Clicking the replace row focuses the search bar and sub-focuses the replace
			// field (like clicking any field) — no reveal/open semantics (D-01 amended).
			return m.focusReplace()
		case zoneSearchBar:
			// Clicking elsewhere in the search-bar band just focuses the search bar.
			m.focus = FocusSearchBar
			return m, nil
		case zoneResults:
			// D-12/D-16: in EXPLORER view the results band is the file tree, so a click
			// hit-tests the tree instead of the results list. Map the click's frame-Y to a
			// 0-based tree body-row offset (treeBodyTopY — the tree has no count header, so
			// its body sits one row higher than the results body), select that row, and focus
			// the pane. A click on a FILE row opens the plain on-disk file (openPlainFile,
			// D-11); a click on a DIR row TOGGLES it open/closed to reveal its contents —
			// the same expand/collapse seam Enter uses (an expand fires the off-loop
			// ListDirCmd stamped with treeEpoch, D-08). Results-mode click behavior below is
			// untouched.
			if m.viewMode == viewExplorer {
				bodyRow := e.Y - treeBodyTopY
				if bodyRow < 0 {
					bodyRow = 0
				}
				m.tree.SelectBodyRow(bodyRow)
				m.focus = FocusResults
				path, isDir, expanded, ok := m.tree.CursorRow()
				if !ok {
					return m, nil
				}
				if !isDir {
					return m.openPlainFile(path)
				}
				if expanded {
					m.tree.CollapseCursor() // click an open folder → collapse it
					return m, nil
				}
				if p, ok := m.tree.ExpandCursor(m.treeEpoch); ok {
					return m, explorer.ListDirCmd(m.treeEpoch, p) // click a closed folder → open + list
				}
				return m, nil
			}
			// D-16 AMENDED: a click in the results band SELECTS the clicked row in
			// addition to focusing the pane. Map the click's frame-Y to a 0-based body-row
			// offset: the search-bar band (searchBarHeight rows) sits on top, then the
			// results box top border (1 row) and the count header (1 row) precede the body
			// (resultsBodyTopY). SelectBodyRow resolves that offset against the current
			// scroll start and clamps to the visible range, so a click on the border/header
			// (negative offset → 0) selects the top row and a click below the last row
			// clamps to the last row — never an invalid index.
			bodyRow := e.Y - resultsBodyTopY
			if bodyRow < 0 {
				bodyRow = 0
			}
			m.results.SelectBodyRow(bodyRow)
			m.focus = FocusResults
			// Selecting a MATCH row drives the preview through the SAME selectAndLoad seam
			// keyboard navigation uses (so the preview follows the click, incl. the D-30
			// replaced-preview when a replacement is active). A header row has no match —
			// SelectedMatch reports false — so it focuses + selects without a preview load.
			if sel, ok := m.results.SelectedMatch(); ok {
				return m.selectAndLoad(sel)
			}
			return m, nil
		case zonePreview:
			m.focus = FocusPreview
			// Anchor a drag text-selection at the pressed cell (pane-local inner
			// coords; the pane maps them through gutter/notice/scroll). A plain
			// click leaves an EMPTY selection (anchor==head — nothing to copy);
			// only dragging extends it via MouseMotionMsg below.
			lx, ly := m.previewLocal(e.X, e.Y)
			m.preview.StartSelectionAt(lx, ly)
			return m, nil
		}
		return m, nil // zoneNone — no focus change

	case tea.MouseMotionMsg:
		// Cell-motion mode reports motion only while a button is held, so this is
		// a drag. Extend the active preview selection to the pointer; coordinates
		// outside the pane clamp to the nearest content line, so dragging past the
		// edge keeps selecting (the pane guards inactive selections itself).
		if e.Button == tea.MouseLeft && m.preview.SelectionActive() {
			lx, ly := m.previewLocal(e.X, e.Y)
			m.preview.ExtendSelectionTo(lx, ly)
		}
		return m, nil

	case tea.MouseReleaseMsg:
		// Button up finishes the drag; the highlighted selection (if any) persists
		// for Ctrl+Shift+C. Releases from non-selection presses are no-ops.
		m.preview.EndSelection()
		return m, nil

	case tea.MouseWheelMsg:
		zone := paneAt(e.X, e.Y, m.width, m.height, m.leftPct)
		switch zone {
		case zoneResults:
			// D-12: in EXPLORER view the wheel scrolls the TREE cursor by wheelStep rows;
			// in results view it scrolls the results cursor (unchanged).
			if m.viewMode == viewExplorer {
				switch e.Button {
				case tea.MouseWheelDown:
					for i := 0; i < wheelStep; i++ {
						m.tree.MoveDown()
					}
				case tea.MouseWheelUp:
					for i := 0; i < wheelStep; i++ {
						m.tree.MoveUp()
					}
				}
				return m, nil
			}
			// Wheel over the results list scrolls the results cursor by wheelStep rows.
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
		case zonePreview:
			// D-16 AMENDED: wheel over the PREVIEW pane scrolls the preview viewport by
			// wheelStep lines (down = later lines, up = earlier). The viewport self-clamps
			// at the top/bottom, and ScrollBy repaints the newly-visible match blocks.
			switch e.Button {
			case tea.MouseWheelDown:
				m.preview.ScrollBy(wheelStep)
			case tea.MouseWheelUp:
				m.preview.ScrollBy(-wheelStep)
			}
			return m, nil
		}
		return m, nil // wheel outside results/preview — no scroll
	}
	return m, nil
}
