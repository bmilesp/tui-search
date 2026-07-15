package panes

import (
	"strings"
	"testing"

	"tui-search/internal/preview"
	"tui-search/internal/search"
	"tui-search/internal/theme"
)

// Mouse text-selection tests: drag-to-select over the preview pane, cell→text
// extraction (tabs, multibyte, scroll offset, notice row), the click-away/reload
// clears, and the SelectionBlock paint. Coordinates below are PANE-LOCAL inner
// cells: for these small fixtures the gutter renders gutterMinWidth+1 = 5 cells
// (marker + number + gap), so content cell 0 sits at localX 5.

// selTestGutter is the gutter cell count for a small (<1000-line) fixture:
// gutterW floors at gutterMinWidth(4), +1 for the trailing gap.
const selTestGutter = gutterMinWidth + 1

// loadSelFixture loads plain (non-lexed) lines into a fresh test preview with the
// match on line 1 so the viewport starts at YOffset 0.
func loadSelFixture(lines ...string) Preview {
	p := newTestPreview()
	p.Load(preview.PreviewLoadedMsg{
		Epoch:      1,
		Lines:      lines,
		LineNumber: 1,
		Submatches: []search.ByteRange{{Start: 0, End: 1}},
		Lexed:      false,
	})
	return p
}

// TestSelectionDragExtract: a drag from line 0 cell 0 to line 1 cell 3 selects
// the first line plus the first three cells of the second, joined with \n.
func TestSelectionDragExtract(t *testing.T) {
	p := loadSelFixture("alpha", "bravo", "charlie")

	p.StartSelectionAt(selTestGutter, 0)
	if !p.SelectionActive() {
		t.Fatalf("a left press over content must begin an active drag")
	}
	p.ExtendSelectionTo(selTestGutter+3, 1)
	p.EndSelection()

	if p.SelectionActive() {
		t.Fatalf("EndSelection must finish the drag")
	}
	if !p.HasSelection() {
		t.Fatalf("a dragged range must persist as a selection after release")
	}
	if got, want := p.SelectedText(), "alpha\nbra"; got != want {
		t.Fatalf("SelectedText = %q, want %q", got, want)
	}
}

// TestSelectionReverseDrag: dragging upward/backward (head before anchor) must
// extract the same text as the forward drag — endpoints are document-ordered.
func TestSelectionReverseDrag(t *testing.T) {
	p := loadSelFixture("alpha", "bravo", "charlie")

	p.StartSelectionAt(selTestGutter+3, 1) // anchor: line 1, cell 3
	p.ExtendSelectionTo(selTestGutter, 0)  // head: line 0, cell 0
	p.EndSelection()

	if got, want := p.SelectedText(), "alpha\nbra"; got != want {
		t.Fatalf("reverse drag SelectedText = %q, want %q", got, want)
	}
}

// TestSelectionPlainClickIsEmpty: press + release with no motion selects nothing
// (anchor == head), so Ctrl+Shift+C has nothing to copy.
func TestSelectionPlainClickIsEmpty(t *testing.T) {
	p := loadSelFixture("alpha")
	p.StartSelectionAt(selTestGutter+2, 0)
	p.EndSelection()

	if p.HasSelection() {
		t.Fatalf("a click without a drag must not create a selection")
	}
	if got := p.SelectedText(); got != "" {
		t.Fatalf("empty selection must extract no text; got %q", got)
	}
}

// TestSelectionTabExpansion (WR-02 parity): on a tab-indented line the selection
// lives in the SAME tab-expanded cell space as the painter, so selecting the
// cells where "foo" renders extracts "foo", not the tab.
func TestSelectionTabExpansion(t *testing.T) {
	p := loadSelFixture("\tfoo")

	p.StartSelectionAt(selTestGutter+tabWidth, 0)
	p.ExtendSelectionTo(selTestGutter+tabWidth+3, 0)
	p.EndSelection()

	if got, want := p.SelectedText(), "foo"; got != want {
		t.Fatalf("tab-line SelectedText = %q, want %q", got, want)
	}
}

// TestSelectionMultibyte: cell→text slicing must respect rune boundaries — cells
// [1,3) of "héllo" are "él" (é is 2 bytes, 1 cell).
func TestSelectionMultibyte(t *testing.T) {
	p := loadSelFixture("héllo")

	p.StartSelectionAt(selTestGutter+1, 0)
	p.ExtendSelectionTo(selTestGutter+3, 0)
	p.EndSelection()

	if got, want := p.SelectedText(), "él"; got != want {
		t.Fatalf("multibyte SelectedText = %q, want %q", got, want)
	}
}

// TestSelectionScrollOffset: with the viewport scrolled (center-on-match), the
// hit-test must add YOffset so localY 0 selects the top VISIBLE line.
func TestSelectionScrollOffset(t *testing.T) {
	p := newTestPreview() // inner H = 20
	p.Load(preview.PreviewLoadedMsg{
		Epoch: 1, Lines: mkLines(100), LineNumber: 50, Lexed: false,
	})
	wantTop := p.YOffset() // 49 - 20/2 = 39
	if wantTop == 0 {
		t.Fatalf("fixture must scroll the viewport (YOffset > 0)")
	}

	p.StartSelectionAt(selTestGutter, 0)
	p.ExtendSelectionTo(selTestGutter+4, 0)
	p.EndSelection()

	// mkLines rows all read "line content row"; the point is the LINE index, so
	// assert via the selection endpoints' extraction being the visible top row.
	if got, want := p.SelectedText(), "line"; got != want {
		t.Fatalf("scrolled SelectedText = %q, want %q", got, want)
	}
	if _, ok := p.lineCellAt(selTestGutter, 0, false); !ok {
		t.Fatalf("localY 0 must hit-test a content line while scrolled")
	}
	if pos, _ := p.lineCellAt(selTestGutter, 0, false); pos.Line != wantTop {
		t.Fatalf("localY 0 must map to the top visible line %d; got %d", wantTop, pos.Line)
	}
}

// TestSelectionNoticeRowShift: a degrade notice occupies the first body row, so
// content hit-testing shifts down one row — localY 1 is content line 0, and the
// notice row itself (localY 0) cannot anchor a selection.
func TestSelectionNoticeRowShift(t *testing.T) {
	p := newTestPreview()
	p.Load(preview.PreviewLoadedMsg{
		Epoch: 1, Lines: []string{"alpha", "bravo"}, LineNumber: 1,
		Notice: "Preview truncated", Lexed: false,
	})

	p.StartSelectionAt(selTestGutter, 0) // the notice row — must NOT anchor
	if p.SelectionActive() {
		t.Fatalf("a press on the notice row must not begin a selection")
	}

	p.StartSelectionAt(selTestGutter, 1) // first content row → line 0
	p.ExtendSelectionTo(selTestGutter+5, 1)
	p.EndSelection()
	if got, want := p.SelectedText(), "alpha"; got != want {
		t.Fatalf("notice-shifted SelectedText = %q, want %q", got, want)
	}
}

// TestSelectionDragClampsPastEdges: extending past the last line clamps to it
// (the drag keeps selecting at the pane edge instead of dying).
func TestSelectionDragClampsPastEdges(t *testing.T) {
	p := loadSelFixture("alpha", "bravo")

	p.StartSelectionAt(selTestGutter, 0)
	p.ExtendSelectionTo(selTestGutter+2, 15) // far below the 2 content lines
	p.EndSelection()

	if got, want := p.SelectedText(), "alpha\nbr"; got != want {
		t.Fatalf("clamped drag SelectedText = %q, want %q", got, want)
	}
}

// TestSelectionClearedOnLoadAndClear: reloading content (a new open) and an
// explicit ClearSelection both discard the selection.
func TestSelectionClearedOnLoadAndClear(t *testing.T) {
	p := loadSelFixture("alpha", "bravo")
	p.StartSelectionAt(selTestGutter, 0)
	p.ExtendSelectionTo(selTestGutter+3, 0)
	p.EndSelection()
	if !p.HasSelection() {
		t.Fatalf("setup: selection expected")
	}

	p.ClearSelection()
	if p.HasSelection() {
		t.Fatalf("ClearSelection must discard the selection")
	}

	p.StartSelectionAt(selTestGutter, 0)
	p.ExtendSelectionTo(selTestGutter+3, 0)
	p.EndSelection()
	p.Load(preview.PreviewLoadedMsg{Epoch: 2, Lines: []string{"new"}, LineNumber: 1, Lexed: false})
	if p.HasSelection() {
		t.Fatalf("loading new content must discard the stale selection")
	}
}

// TestSelectionPaintsSelectionBlock: the selected span must render under the
// SelectionBlock background — including where it crosses the active match block
// (selection wins where they overlap).
func TestSelectionPaintsSelectionBlock(t *testing.T) {
	p := loadSelFixture("alpha match line")

	p.StartSelectionAt(selTestGutter, 0)
	p.ExtendSelectionTo(selTestGutter+9, 0) // covers the [0,1) active submatch too
	p.EndSelection()

	s := theme.NewStyles(theme.Miami1984())
	selBg := ansiBgOf(s.SelectionBlock.Render(" "))
	out := p.View(true)
	if !strings.Contains(out, selBg) {
		t.Fatalf("selected span must paint the SelectionBlock background;\nwant SGR %q in:\n%q", selBg, out)
	}
}
