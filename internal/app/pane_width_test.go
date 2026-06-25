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

// renderedWidth returns the widest visual line of a rendered block.
func renderedWidth(s string) int {
	mx := 0
	for _, ln := range strings.Split(s, "\n") {
		if w := ansi.StringWidth(ln); w > mx {
			mx = w
		}
	}
	return mx
}

// TestResultsPaneWidthAlignsLeftColumn asserts the results pane renders at exactly
// the reserved left-column width — the SAME outer width as the search bar above it
// — so their right borders line up, and the preview pane fills the reserved right
// column so its borders meet the left column with no ~2-cell gap (FIX B). Before
// the fix every bordered pane rendered 2 cells narrower than its reserved column
// because the border was subtracted twice (once in computeLayout, once by
// lipgloss .Width, which is already border-inclusive in v2).
func TestResultsPaneWidthAlignsLeftColumn(t *testing.T) {
	const w, h = 120, 40
	m := New(theme.NewStyles(theme.Miami1984()), workspace.Workspace{Folders: []string{"."}}, t.TempDir(), false)
	m.startSearchFn = func(_ context.Context, _ int, _ []string) tea.Cmd { return nil }
	m.saveFn = func(_ string, _ workspace.Workspace) error { return nil }
	mm, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m = mm.(Model)

	// Populate a result set incl. a file-header band (D-19) and a long line, so the
	// header-fill width and row truncation are exercised.
	m.results.Reset()
	m.results.AddBegin("internal/panes/results.go")
	m.results.AddMatches([]search.Match{
		{Path: "internal/panes/results.go", LineNumber: 12, Line: strings.Repeat("longline ", 30), Submatches: []search.ByteRange{{Start: 0, End: 4}}},
	})
	m.results.Finish(1)

	lay := computeLayout(m.width, m.height, m.leftPct)

	sbW := renderedWidth(m.searchbar.View(false))
	resW := renderedWidth(m.results.View(false))
	prevW := renderedWidth(m.preview.View(false))

	if resW != lay.LeftWidth {
		t.Fatalf("results pane width = %d, want reserved LeftWidth %d (right border misaligned)", resW, lay.LeftWidth)
	}
	if sbW != lay.LeftWidth {
		t.Fatalf("search bar width = %d, want reserved LeftWidth %d", sbW, lay.LeftWidth)
	}
	if resW != sbW {
		t.Fatalf("results pane (%d) must match the search bar width (%d) so their right borders align", resW, sbW)
	}
	if prevW != lay.RightWidth {
		t.Fatalf("preview pane width = %d, want reserved RightWidth %d (left border misaligned with results)", prevW, lay.RightWidth)
	}
	// The two columns together must exactly fill the terminal width (no gap, no overflow).
	if resW+prevW != w {
		t.Fatalf("left (%d) + right (%d) columns = %d, want terminal width %d", resW, prevW, resW+prevW, w)
	}
}

// TestFileHeaderBandFillsPaneWidth asserts the D-19 file-header band fills exactly
// the inner content width (no 2-cell overflow/underflow that would push the band
// past the pane border).
func TestFileHeaderBandFillsPaneWidth(t *testing.T) {
	const w, h = 100, 30
	m := New(theme.NewStyles(theme.Miami1984()), workspace.Workspace{Folders: []string{"."}}, t.TempDir(), false)
	m.startSearchFn = func(_ context.Context, _ int, _ []string) tea.Cmd { return nil }
	m.saveFn = func(_ string, _ workspace.Workspace) error { return nil }
	mm, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m = mm.(Model)

	m.results.Reset()
	m.results.AddBegin("a.go")
	m.results.AddMatches([]search.Match{
		{Path: "a.go", LineNumber: 1, Line: "match here", Submatches: []search.ByteRange{{Start: 0, End: 5}}},
	})
	m.results.Finish(1)

	res := m.results.View(false)
	lines := strings.Split(res, "\n")
	// Every rendered line (border, header band, rows, padding) must be the SAME width
	// — a file-header band that over/underfills by 2 shows as a ragged line.
	width := renderedWidth(res)
	for i, ln := range lines {
		if lw := ansi.StringWidth(ln); lw != width {
			t.Fatalf("results line %d width %d != pane width %d (ragged edge — header band misfill):\n%q", i, lw, width, ansi.Strip(ln))
		}
	}
}
