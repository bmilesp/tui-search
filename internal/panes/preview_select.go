package panes

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Mouse text-selection for the preview pane: the app's mouse handler drives a
// drag through StartSelectionAt / ExtendSelectionTo / EndSelection using
// PANE-LOCAL inner coordinates (0,0 = the first content cell inside the border),
// and Ctrl+Shift+C reads SelectedText for the clipboard. All positions live in
// the tab-expanded CELL space the match painter already uses, so the selection
// band and the copied text always agree with what is on screen.

// gutterCells returns the total cell width the gutter renders in front of every
// content line: marker(1) + number(gutterW-1) + trailing gap(1) = gutterW + 1.
func (p Preview) gutterCells() int { return p.gutterW + 1 }

// noticeRows is the number of rows the degrade-notice banner occupies above the
// viewport inside the pane body (D-08/D-09 — a single Banner line when present).
func (p Preview) noticeRows() int {
	if p.notice != "" {
		return 1
	}
	return 0
}

// LineCellAt maps a pane-local inner coordinate onto a (content line, cell)
// position, accounting for the notice banner row, the viewport scroll offset,
// and the line-number gutter. clamp=false reports ok only for a coordinate that
// lands on a real content row (a click); clamp=true snaps out-of-range rows to
// the nearest content line (a drag past the pane edge keeps extending).
func (p Preview) lineCellAt(localX, localY int, clamp bool) (selPos, bool) {
	if !p.loaded || len(p.lines) == 0 {
		return selPos{}, false
	}
	row := localY - p.noticeRows()
	line := p.vp.YOffset() + row
	if line < 0 {
		if !clamp {
			return selPos{}, false
		}
		line = 0
	}
	if line >= len(p.lines) {
		if !clamp {
			return selPos{}, false
		}
		line = len(p.lines) - 1
	}
	cell := localX - p.gutterCells()
	if cell < 0 {
		cell = 0
	}
	return selPos{Line: line, Cell: cell}, true
}

// StartSelectionAt begins a drag-selection at the pane-local inner coordinate.
// A press outside the content (nothing loaded, the notice row) is a no-op. The
// anchor and head start equal — an empty selection until the drag extends it —
// so a plain click clears any prior selection without creating a new one.
func (p *Preview) StartSelectionAt(localX, localY int) {
	pos, ok := p.lineCellAt(localX, localY, false)
	if !ok {
		p.ClearSelection()
		return
	}
	p.selAnchor = pos
	p.selHead = pos
	p.selHas = true
	p.selActive = true
	p.repaintVisible()
}

// ExtendSelectionTo moves the selection head to the pane-local inner coordinate
// while a drag is active. Coordinates past the pane edges clamp to the nearest
// content line so the drag keeps extending at the top/bottom.
func (p *Preview) ExtendSelectionTo(localX, localY int) {
	if !p.selActive {
		return
	}
	pos, ok := p.lineCellAt(localX, localY, true)
	if !ok {
		return
	}
	p.selHead = pos
	p.repaintVisible()
}

// EndSelection finishes the drag (button release). The selection itself — if the
// drag covered any cells — stays highlighted for Ctrl+Shift+C to copy.
func (p *Preview) EndSelection() { p.selActive = false }

// SelectionActive reports whether a drag is currently in progress (button held).
func (p Preview) SelectionActive() bool { return p.selActive }

// HasSelection reports whether a non-empty selection exists to copy.
func (p Preview) HasSelection() bool {
	return p.selHas && p.selAnchor != p.selHead
}

// ClearSelection discards any selection and repaints the plain match blocks.
func (p *Preview) ClearSelection() {
	had := p.selHas
	p.resetSelection()
	if had {
		p.repaintVisible()
	}
}

// resetSelection zeroes the selection state WITHOUT repainting — the form
// Load/Recenter/SetError use, since they rebuild/repaint the content themselves
// right after (repainting here would run against the not-yet-installed lines).
func (p *Preview) resetSelection() {
	p.selActive = false
	p.selHas = false
	p.selAnchor = selPos{}
	p.selHead = selPos{}
}

// selOrdered returns the selection endpoints in document order (top-left first).
func (p Preview) selOrdered() (selPos, selPos) {
	a, b := p.selAnchor, p.selHead
	if a.Line > b.Line || (a.Line == b.Line && a.Cell > b.Cell) {
		a, b = b, a
	}
	return a, b
}

// selectionCellsFor returns the half-open selected cell range on content line i,
// ok=false when the line is outside the selection (or the range is empty). A
// middle line of a multi-line selection is covered start-to-end of its text.
func (p Preview) selectionCellsFor(i int) (int, int, bool) {
	if !p.HasSelection() {
		return 0, 0, false
	}
	start, end := p.selOrdered()
	if i < start.Line || i > end.Line {
		return 0, 0, false
	}
	width := ansi.StringWidth(expandTabs(ansi.Strip(p.lines[i])))
	cs, ce := 0, width
	if i == start.Line {
		cs = start.Cell
	}
	if i == end.Line {
		ce = end.Cell
	}
	if cs > width {
		cs = width
	}
	if ce > width {
		ce = width
	}
	if cs >= ce {
		return 0, 0, false
	}
	return cs, ce, true
}

// SelectedText extracts the selected text — the tab-expanded source exactly as
// rendered, ANSI-stripped — joining multi-line selections with "\n". Empty when
// no selection exists. The cell→text slice uses the same ANSI-aware ansi.Cut the
// painter uses, so multibyte/CJK lines copy the runes the band visibly covers.
func (p Preview) SelectedText() string {
	if !p.HasSelection() {
		return ""
	}
	start, end := p.selOrdered()
	var parts []string
	for i := start.Line; i <= end.Line && i < len(p.lines); i++ {
		src := expandTabs(ansi.Strip(p.lines[i]))
		width := ansi.StringWidth(src)
		cs, ce := 0, width
		if i == start.Line {
			cs = start.Cell
		}
		if i == end.Line {
			ce = end.Cell
		}
		if cs > width {
			cs = width
		}
		if ce > width {
			ce = width
		}
		if cs >= ce {
			parts = append(parts, "")
			continue
		}
		parts = append(parts, ansi.Cut(src, cs, ce))
	}
	return strings.Join(parts, "\n")
}
