package app

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/preview"
	"tui-search/internal/search"
)

// Preview mouse text-selection + Ctrl+Shift+C copy tests. Geometry for the
// newRoutingModel frame (120×40, leftPct 30): the preview column starts at
// x=36, its border consumes row 0 / col 36, and for a small (<1000-line) file
// the gutter renders 5 cells — so content cell 0 of content line 0 sits at
// frame (42, 1).

// previewContentX is the frame X of the preview's content cell 0 (LeftWidth 36
// + 1 border + 5 gutter cells for a small fixture).
const previewContentX = 36 + 1 + 5

// previewContentY is the frame Y of the preview's first content row (top border).
const previewContentY = 1

// loadAppPreview installs a small plain file into the model's preview pane with
// the match on line 1 (viewport at YOffset 0).
func loadAppPreview(m *Model, lines ...string) {
	m.preview.Load(preview.PreviewLoadedMsg{
		Epoch:      1,
		Lines:      lines,
		LineNumber: 1,
		Submatches: []search.ByteRange{{Start: 0, End: 1}},
		Lexed:      false,
	})
}

// dragPreview presses at (x1,y1), drags to (x2,y2), and releases, all through
// the root Update so the real message routing is exercised.
func dragPreview(m Model, x1, y1, x2, y2 int) Model {
	mm, _ := m.Update(tea.MouseClickMsg{X: x1, Y: y1, Button: tea.MouseLeft})
	m = mm.(Model)
	mm, _ = m.Update(tea.MouseMotionMsg{X: x2, Y: y2, Button: tea.MouseLeft})
	m = mm.(Model)
	mm, _ = m.Update(tea.MouseReleaseMsg{X: x2, Y: y2, Button: tea.MouseLeft})
	return mm.(Model)
}

// ctrlShiftC is the disambiguated copy chord a Kitty-protocol terminal delivers.
func ctrlShiftC() tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl | tea.ModShift}
}

// TestPreviewDragSelectsAndCopies: a click-drag over the preview selects the
// dragged text, focuses the pane, and Ctrl+Shift+C hands exactly that text to
// the copyFn seam (no quit, no leak into a text field).
func TestPreviewDragSelectsAndCopies(t *testing.T) {
	m := newRoutingModel(t)
	var copied []string
	m.copyFn = func(text string) tea.Cmd {
		copied = append(copied, text)
		return nil
	}
	loadAppPreview(&m, "alpha", "bravo")

	// Drag from line 0 cell 0 to line 1 cell 3.
	m = dragPreview(m, previewContentX, previewContentY, previewContentX+3, previewContentY+1)

	if m.focus != FocusPreview {
		t.Fatalf("pressing in the preview must focus it; got %v", m.focus)
	}
	if !m.preview.HasSelection() {
		t.Fatalf("a drag over preview content must create a selection")
	}
	if got, want := m.preview.SelectedText(), "alpha\nbra"; got != want {
		t.Fatalf("selected text = %q, want %q", got, want)
	}

	mm, _ := m.Update(ctrlShiftC())
	m = mm.(Model)
	if len(copied) != 1 || copied[0] != "alpha\nbra" {
		t.Fatalf("ctrl+shift+c must copy the selection through copyFn; got %v", copied)
	}
	if m.statusMsg == "" {
		t.Fatalf("a successful copy must surface a status confirmation")
	}
}

// TestCtrlShiftCWithoutSelectionIsInertNotQuit: with nothing selected the chord
// is consumed (hint status, nil Cmd) — it must NOT fall into the ctrl+c quit
// branch (isCtrlChord ignores the Shift bit) and must not reach a text field.
func TestCtrlShiftCWithoutSelectionIsInertNotQuit(t *testing.T) {
	m := newRoutingModel(t)
	called := false
	m.copyFn = func(string) tea.Cmd { called = true; return nil }
	m.focus = FocusSearchBar
	queryBefore := m.searchbar.Query()

	mm, cmd := m.Update(ctrlShiftC())
	m = mm.(Model)

	if called {
		t.Fatalf("no selection — copyFn must not fire")
	}
	if cmd != nil {
		t.Fatalf("ctrl+shift+c with no selection must be inert (no quit Cmd); got %T", cmd())
	}
	if got := m.searchbar.Query(); got != queryBefore {
		t.Fatalf("the chord must be consumed, never typed into the query; got %q", got)
	}
	if m.statusMsg == "" {
		t.Fatalf("the inert chord should hint how to select text")
	}
}

// TestPlainCtrlCStillQuits: the copy guard must not swallow the unshifted quit
// chord — ctrl+c (no Shift) still returns the flush+quit sequence.
func TestPlainCtrlCStillQuits(t *testing.T) {
	m := newRoutingModel(t)
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatalf("ctrl+c must still quit (flush+quit sequence expected)")
	}
}

// TestClickOutsidePreviewClearsSelection: a left press in another pane discards
// the preview selection (click-away deselects).
func TestClickOutsidePreviewClearsSelection(t *testing.T) {
	m := newRoutingModel(t)
	loadAppPreview(&m, "alpha", "bravo")
	m = dragPreview(m, previewContentX, previewContentY, previewContentX+4, previewContentY)
	if !m.preview.HasSelection() {
		t.Fatalf("setup: drag must select")
	}

	mm, _ := m.Update(tea.MouseClickMsg{X: 5, Y: 2, Button: tea.MouseLeft}) // search-bar band
	m = mm.(Model)
	if m.preview.HasSelection() {
		t.Fatalf("a left click outside the preview must clear the selection")
	}
}

// TestMotionWithoutPressDoesNotSelect: a stray motion event with no anchored
// drag must not create a selection.
func TestMotionWithoutPressDoesNotSelect(t *testing.T) {
	m := newRoutingModel(t)
	loadAppPreview(&m, "alpha")

	mm, _ := m.Update(tea.MouseMotionMsg{X: previewContentX + 3, Y: previewContentY, Button: tea.MouseLeft})
	m = mm.(Model)
	if m.preview.HasSelection() || m.preview.SelectionActive() {
		t.Fatalf("motion without a press must not select")
	}
}

// TestCopyChordShiftedRuneEncoding: XTerm modifyOtherKeys — the encoding tmux
// extended-keys forwards — reports the SHIFTED rune ('C'), sometimes without the
// Shift bit. Both variants must copy, and neither may quit.
func TestCopyChordShiftedRuneEncoding(t *testing.T) {
	for _, msg := range []tea.KeyPressMsg{
		{Code: 'C', Mod: tea.ModCtrl | tea.ModShift},
		{Code: 'C', Mod: tea.ModCtrl},
		{Code: 'C', Mod: tea.ModCtrl, Text: "C"},
	} {
		m := newRoutingModel(t)
		var copied []string
		m.copyFn = func(text string) tea.Cmd { copied = append(copied, text); return nil }
		loadAppPreview(&m, "alpha")
		m = dragPreview(m, previewContentX, previewContentY, previewContentX+5, previewContentY)

		mm, _ := m.Update(msg)
		m = mm.(Model)
		if len(copied) != 1 || copied[0] != "alpha" {
			t.Fatalf("%v must copy via the shifted-rune encoding; got %v", msg, copied)
		}
	}
}

// TestBareCCopiesOnFocusedPreview: bare `c` with the preview focused and a
// selection present is the terminal-proof copy fallback.
func TestBareCCopiesOnFocusedPreview(t *testing.T) {
	m := newRoutingModel(t)
	var copied []string
	m.copyFn = func(text string) tea.Cmd { copied = append(copied, text); return nil }
	loadAppPreview(&m, "alpha", "bravo")
	m = dragPreview(m, previewContentX, previewContentY, previewContentX+5, previewContentY)
	if m.focus != FocusPreview {
		t.Fatalf("setup: drag must leave the preview focused")
	}

	mm, _ := m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	m = mm.(Model)
	if len(copied) != 1 || copied[0] != "alpha" {
		t.Fatalf("bare c on the focused preview must copy the selection; got %v", copied)
	}
}

// TestBareCWithoutSelectionInertOnPreview: bare `c` on the preview with nothing
// selected must not copy (and must not do anything else).
func TestBareCWithoutSelectionInertOnPreview(t *testing.T) {
	m := newRoutingModel(t)
	called := false
	m.copyFn = func(string) tea.Cmd { called = true; return nil }
	loadAppPreview(&m, "alpha")
	m.focus = FocusPreview

	mm, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	m = mm.(Model)
	if called || cmd != nil {
		t.Fatalf("bare c with no selection must be inert")
	}
}

// TestBareCStaysLiteralInSearchField: with the search bar focused, `c` must keep
// typing into the query — the copy fallback lives ONLY on the preview arm (D-15).
func TestBareCStaysLiteralInSearchField(t *testing.T) {
	m := newRoutingModel(t)
	called := false
	m.copyFn = func(string) tea.Cmd { called = true; return nil }
	loadAppPreview(&m, "alpha", "bravo")
	m = dragPreview(m, previewContentX, previewContentY, previewContentX+5, previewContentY)
	m.focus = FocusSearchBar
	before := m.searchbar.Query()

	m = stepKey(m, tea.KeyPressMsg{Code: 'c', Text: "c"})
	if called {
		t.Fatalf("bare c in a text field must never copy")
	}
	if got, want := m.searchbar.Query(), before+"c"; got != want {
		t.Fatalf("bare c must type literally in the query; got %q want %q", got, want)
	}
}
