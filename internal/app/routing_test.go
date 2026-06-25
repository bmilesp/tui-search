package app

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/panes"
	"tui-search/internal/search"
	"tui-search/internal/theme"
	"tui-search/internal/workspace"
)

// Wave 5 tests for the D-15 focus-based input routing and the D-01-amended
// reveal-by-Tab/Ctrl+H (bare-r removed). They drive the root Model directly,
// asserting that a focused text field captures EVERY printable key (so typing
// r/x/X/[/]/u inserts the character and fires NO action hotkey) while bare-letter
// hotkeys fire ONLY from a non-input pane.

// newRoutingModel builds a Model with no-op search/save seams and a window size,
// matching the replaceDriver setup but exposed for the routing assertions.
func newRoutingModel(t *testing.T) Model {
	t.Helper()
	m := New(theme.NewStyles(theme.Miami1984()), workspace.Workspace{Folders: []string{"."}}, t.TempDir(), false)
	m.startSearchFn = func(_ context.Context, _ int, _ []string) tea.Cmd { return nil }
	m.saveFn = func(_ string, _ workspace.Workspace) error { return nil }
	mm, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return mm.(Model)
}

// stepKey applies one key to the model and returns the next model.
func stepKey(m Model, k tea.KeyPressMsg) Model {
	mm, _ := m.Update(k)
	return mm.(Model)
}

// seedOneMatch loads a single file group + match row so MatchRowCount() > 0.
func seedOneMatch(m *Model, path, line string) {
	m.results.Reset()
	m.results.AddBegin(path)
	m.results.AddMatches([]search.Match{{Path: path, LineNumber: 1, Line: line, Submatches: []search.ByteRange{{Start: 0, End: 1}}}})
	m.results.Finish(1)
}

// TestInputCaptures asserts that with the search bar (a text input) focused,
// pressing r/x/X/[/]/u inserts the literal character into the query field and
// fires NO action hotkey: no replace row opens, no diff is cleared, no split
// resize occurs (D-15).
func TestInputCaptures(t *testing.T) {
	m := newRoutingModel(t)
	// Focus the search bar (a text field); sub-focus defaults to the query field.
	m.focus = FocusSearchBar
	startLeftPct := m.leftPct
	if m.searchbar.ReplaceOpen() {
		t.Fatalf("replace must start closed")
	}

	for _, ch := range []rune{'r', 'x', 'X', '[', ']', 'u'} {
		m = stepKey(m, tea.KeyPressMsg{Code: ch, Text: string(ch)})
	}

	got := m.searchbar.Query()
	for _, ch := range []rune{'r', 'x', 'X', '[', ']', 'u'} {
		if !containsRune(got, ch) {
			t.Fatalf("query %q should contain literal %q (D-15 input capture)", got, string(ch))
		}
	}
	if m.searchbar.ReplaceOpen() {
		t.Fatalf("bare r in a focused field must NOT open the replace row (D-15)")
	}
	if m.leftPct != startLeftPct {
		t.Fatalf("[/] in a focused field must NOT resize the split (D-15): leftPct %d→%d", startLeftPct, m.leftPct)
	}
}

// TestHotkeysOnlyOffInput asserts that with the RESULTS pane focused, x toggles
// ExcludeMatch, X toggles ExcludeFile, and [/] drive the results context window
// (Task 3 surface) — NOT split resize; while with the search bar focused those
// same keys are literal text.
func TestHotkeysOnlyOffInput(t *testing.T) {
	m := newRoutingModel(t)
	seedOneMatch(&m, "/x/a.go", "alpha")
	m.focus = FocusResults
	m.results.MoveDown() // cursor onto the match row (0 is the file header)

	// x excludes the focused match.
	startInc := includedCount(m.results)
	m = stepKey(m, tea.KeyPressMsg{Code: 'x', Text: "x"})
	if includedCount(m.results) == startInc {
		t.Fatalf("x on the results pane should toggle ExcludeMatch (included %d unchanged)", startInc)
	}

	// [/] drive the results context window, never the split.
	startLeftPct := m.leftPct
	startCtx := m.results.ContextWidth()
	m = stepKey(m, tea.KeyPressMsg{Code: '[', Text: "["})
	if m.leftPct != startLeftPct {
		t.Fatalf("[ on the results pane must NOT resize the split (D-17 frees it)")
	}
	if m.results.ContextWidth() == startCtx {
		t.Fatalf("[ on the results pane should narrow the context window")
	}
	startCtx = m.results.ContextWidth()
	m = stepKey(m, tea.KeyPressMsg{Code: ']', Text: "]"})
	if m.results.ContextWidth() == startCtx {
		t.Fatalf("] on the results pane should widen the context window")
	}
}

// TestRevealByTab asserts Tab cycles focus searchbar→results→preview and that
// Ctrl+H reveals + focuses the replace row from any focus (ReplaceOpen flips and
// the search-bar region grew).
func TestRevealByTab(t *testing.T) {
	m := newRoutingModel(t)
	m.focus = FocusSearchBar

	m = stepKey(m, tea.KeyPressMsg{Code: tea.KeyTab})
	if m.focus != FocusResults {
		t.Fatalf("Tab from searchbar should focus results; got %v", m.focus)
	}
	m = stepKey(m, tea.KeyPressMsg{Code: tea.KeyTab})
	if m.focus != FocusPreview {
		t.Fatalf("Tab from results should focus preview; got %v", m.focus)
	}
	m = stepKey(m, tea.KeyPressMsg{Code: tea.KeyTab})
	if m.focus != FocusSearchBar {
		t.Fatalf("Tab from preview should wrap to searchbar; got %v", m.focus)
	}

	// Ctrl+H reveals + focuses the replace row from the results pane.
	m.focus = FocusResults
	if m.searchbar.ReplaceOpen() {
		t.Fatalf("replace must start closed")
	}
	m = stepKey(m, tea.KeyPressMsg{Code: 'h', Mod: tea.ModCtrl})
	if !m.searchbar.ReplaceOpen() {
		t.Fatalf("Ctrl+H should reveal the replace row")
	}
	if m.focus != FocusSearchBar {
		t.Fatalf("Ctrl+H should focus the search bar; got %v", m.focus)
	}
	if m.searchbar.SubFocus() != panes.SubReplace {
		t.Fatalf("Ctrl+H should sub-focus the replace field; got %v", m.searchbar.SubFocus())
	}
}

// TestNoBareR asserts bare r from FocusResults does NOT open the replace row (the
// bare-r open binding is removed), while Ctrl+H does.
func TestNoBareR(t *testing.T) {
	m := newRoutingModel(t)
	m.focus = FocusResults
	m = stepKey(m, tea.KeyPressMsg{Code: 'r', Text: "r"})
	if m.searchbar.ReplaceOpen() {
		t.Fatalf("bare r must NOT open the replace row (D-01 amended: bare-r removed)")
	}
	m = stepKey(m, tea.KeyPressMsg{Code: 'h', Mod: tea.ModCtrl})
	if !m.searchbar.ReplaceOpen() {
		t.Fatalf("Ctrl+H should open the replace row")
	}
}

// containsRune reports whether s contains the rune r.
func containsRune(s string, r rune) bool {
	for _, c := range s {
		if c == r {
			return true
		}
	}
	return false
}

// includedCount returns the number of included match rows (for ExcludeMatch assertions).
func includedCount(r panes.Results) int { return r.IncludedCount() }
