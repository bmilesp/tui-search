package app

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"tui-search/internal/search"
	"tui-search/internal/theme"
	"tui-search/internal/workspace"
)

// newOverflowModel builds a sized Model with no-op search/save seams, ready for
// View() composition assertions (FIX A — the composed app View must equal the
// terminal height exactly, so the menu/status bar is always visible).
func newOverflowModel(t *testing.T, w, h int) Model {
	t.Helper()
	m := New(theme.NewStyles(theme.Miami1984()), workspace.Workspace{Folders: []string{"."}}, t.TempDir(), false)
	m.startSearchFn = func(_ context.Context, _ int, _ []string) tea.Cmd { return nil }
	m.saveFn = func(_ string, _ workspace.Workspace) error { return nil }
	mm, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return mm.(Model)
}

// viewLines returns the rendered View content split into visual lines.
func viewLines(m Model) []string {
	return strings.Split(m.View().Content, "\n")
}

// TestViewHeightFitsTerminalEmptyReplacement asserts the composed app View is
// EXACTLY the terminal height (no vertical overflow) when the permanent replace row
// is present but the replacement is empty (D-18 plain-results state) — the
// menu/status bar must never be pushed off the bottom (FIX A).
func TestViewHeightFitsTerminalEmptyReplacement(t *testing.T) {
	const w, h = 120, 40
	m := newOverflowModel(t, w, h)

	// Populate a multi-file result set; the permanent replace row holds an EMPTY
	// replacement (D-18: plain search rows, no diff).
	m.results.Reset()
	m.results.AddBegin("a.go")
	m.results.AddMatches([]search.Match{
		{Path: "a.go", LineNumber: 1, Line: "alpha match one", Submatches: []search.ByteRange{{Start: 0, End: 5}}},
		{Path: "a.go", LineNumber: 2, Line: "alpha match two", Submatches: []search.ByteRange{{Start: 0, End: 5}}},
	})
	m.results.AddBegin("b.go")
	m.results.AddMatches([]search.Match{
		{Path: "b.go", LineNumber: 9, Line: "beta match three", Submatches: []search.ByteRange{{Start: 0, End: 4}}},
	})
	m.results.Finish(3)
	mm, _ := m.focusReplace()
	m = mm.(Model)

	lines := viewLines(m)
	if len(lines) != h {
		t.Fatalf("empty-replacement View height = %d lines, want exactly terminal height %d (overflow pushes the menu off screen)", len(lines), h)
	}
	// No line may exceed the terminal width either.
	for i, ln := range lines {
		if wcells := ansi.StringWidth(ln); wcells > w {
			t.Fatalf("line %d width %d exceeds terminal width %d", i, wcells, w)
		}
	}
}

// TestViewHeightFitsTerminalPopulated asserts the same exact-height invariant for
// a populated multi-file results state with a live diff and a status message set
// (the status notice must fit WITHIN the frame, never add an overflow row).
func TestViewHeightFitsTerminalPopulated(t *testing.T) {
	const w, h = 100, 30
	m := newOverflowModel(t, w, h)

	m.results.Reset()
	m.results.AddBegin("a.go")
	rows := make([]search.Match, 50) // far more rows than the viewport
	for i := range rows {
		rows[i] = search.Match{Path: "a.go", LineNumber: i + 1, Line: "needle in a long line of content here", Submatches: []search.ByteRange{{Start: 0, End: 6}}}
	}
	m.results.AddMatches(rows)
	m.results.Finish(50)
	m.statusMsg = "replaced 3 files · ctrl+z to undo"

	lines := viewLines(m)
	if len(lines) != h {
		t.Fatalf("populated View height = %d lines, want exactly terminal height %d", len(lines), h)
	}
}

// (The no-spurious-blank-row assertion lives in the panes package — see
// results_blankrow_test.go — where the results body render is directly reachable.)
