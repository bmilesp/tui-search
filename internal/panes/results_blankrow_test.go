package panes

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"tui-search/internal/search"
)

// TestNoSpuriousBlankRowInBody asserts the results body render never emits a
// spurious blank line BETWEEN content rows (FIX A): the D-18 empty-replacement
// path and the D-19 file-header band must each produce exactly one non-empty
// visual line per visible row, with no phantom empty row inflating the pane (which
// is what pushed the menu/status bar off the bottom of the screen).
func TestNoSpuriousBlankRowInBody(t *testing.T) {
	r := newTestResults() // width 80, height 20
	r.AddBegin("a.go")
	r.AddMatches([]search.Match{
		{Path: "a.go", LineNumber: 1, Line: "alpha", Submatches: []search.ByteRange{{Start: 0, End: 5}}},
		{Path: "a.go", LineNumber: 2, Line: "beta", Submatches: []search.ByteRange{{Start: 0, End: 4}}},
	})
	r.AddBegin("b.go")
	r.AddMatches([]search.Match{
		{Path: "b.go", LineNumber: 7, Line: "gamma", Submatches: []search.ByteRange{{Start: 0, End: 5}}},
	})
	r.Finish(3)

	_, body, _ := computeResultsLayout(r.height, r.truncated)
	out := r.renderBody(body)
	lines := strings.Split(out, "\n")

	// 2 file headers + 3 match rows = 5 visible rows, all within the viewport.
	if len(lines) != 5 {
		t.Fatalf("body rendered %d lines, want exactly 5 visible rows (no stray blank row); got:\n%q", len(lines), out)
	}
	for i, ln := range lines {
		if strings.TrimSpace(ansi.Strip(ln)) == "" {
			t.Fatalf("body line %d is spuriously blank (stray row inflates the pane):\n%q", i, out)
		}
	}
}
