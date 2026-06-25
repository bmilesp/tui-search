package panes

import (
	"strings"
	"testing"

	udiff "github.com/aymanbagabas/go-udiff"

	"tui-search/internal/replace"
	"tui-search/internal/search"
	"tui-search/internal/theme"
)

// Wave 2 RED tests for the inline [old][new] diff render in the results pane
// (plan 05-02 Task 2 / D-07/D-08). They pin: zero-cell old↔new adjacency, the
// multi-match-per-line walk, the non-diff fallback to HighlightLine, and that
// collapse (D-08) leaves diff data untouched.

// diffResults builds a results pane seeded with one file group and the given
// match rows, sized wide so substring assertions stay contiguous.
func diffResults(t *testing.T, path string, matches []search.Match) Results {
	t.Helper()
	s := theme.NewStyles(theme.Miami1984())
	r := NewResults(s)
	r.SetWidth(80)
	r.SetHeight(20)
	r.Reset()
	r.AddBegin(path)
	r.AddMatches(matches)
	r.Finish(len(matches))
	return r
}

// renderRowAt renders the match row at the given visible cursor index.
func renderRowAt(r *Results, cursor int) string {
	r.cursor = cursor
	vis := r.visibleRows()
	row := r.rows[vis[cursor]]
	return r.renderRow(row, false, r.width)
}

// TestInlineDiffZeroGap verifies a single-span match renders muted-prefix +
// diffOld(matched) + diffNew(replacement) + muted-suffix with ZERO cells between
// old and new (UI-SPEC tight=0). We assert the visible glyphs appear in order and
// that the replacement immediately follows the matched text with no separator.
func TestInlineDiffZeroGap(t *testing.T) {
	path := "/tmp/a.go"
	m := search.Match{
		Path:       path,
		LineNumber: 1,
		Line:       "foo bar baz",
		Submatches: []search.ByteRange{{Start: 4, End: 7}}, // "bar"
	}
	r := diffResults(t, path, []search.Match{m})
	// Edits are whole-file offsets; with a single line the line starts at 0, so
	// the edit replaces bytes 4..7 ("bar") with "QUX".
	r.SetDiff([]replace.FileEdits{{
		Path:  path,
		Edits: []udiff.Edit{{Start: 4, End: 7, New: "QUX"}},
	}})

	out := renderRowAt(&r, 1) // cursor 0 is the file header; 1 is the match row
	plain := stripSGR(out)

	// old "bar" and new "QUX" both visible, adjacent (no cell between them).
	if !strings.Contains(plain, "barQUX") {
		t.Fatalf("expected old↔new adjacency 'barQUX' (zero gap); got plain=%q\nraw=%q", plain, out)
	}
	// surrounding context preserved.
	if !strings.Contains(plain, "foo ") || !strings.Contains(plain, " baz") {
		t.Fatalf("expected muted context 'foo '…' baz'; got %q", plain)
	}
}

// TestInlineDiffMultiSpan verifies two matches on one line each emit their own
// old/new pair left-to-right.
func TestInlineDiffMultiSpan(t *testing.T) {
	path := "/tmp/b.go"
	m := search.Match{
		Path:       path,
		LineNumber: 1,
		Line:       "ab xx cd xx ef",
		Submatches: []search.ByteRange{{Start: 3, End: 5}, {Start: 9, End: 11}}, // both "xx"
	}
	r := diffResults(t, path, []search.Match{m})
	r.SetDiff([]replace.FileEdits{{
		Path: path,
		Edits: []udiff.Edit{
			{Start: 3, End: 5, New: "YY"},
			{Start: 9, End: 11, New: "ZZ"},
		},
	}})

	out := renderRowAt(&r, 1)
	plain := stripSGR(out)
	if !strings.Contains(plain, "xxYY") || !strings.Contains(plain, "xxZZ") {
		t.Fatalf("expected both spans 'xxYY' and 'xxZZ'; got %q", plain)
	}
	if strings.Index(plain, "xxYY") >= strings.Index(plain, "xxZZ") {
		t.Fatalf("spans should render left-to-right; got %q", plain)
	}
}

// TestInlineDiffFallback verifies that without diff data the match row still uses
// the Phase 2 HighlightLine render (the matched text present, no replacement).
func TestInlineDiffFallback(t *testing.T) {
	path := "/tmp/c.go"
	m := search.Match{
		Path:       path,
		LineNumber: 1,
		Line:       "alpha beta",
		Submatches: []search.ByteRange{{Start: 6, End: 10}}, // "beta"
	}
	r := diffResults(t, path, []search.Match{m})
	// No SetDiff call.
	out := renderRowAt(&r, 1)
	plain := stripSGR(out)
	if !strings.Contains(plain, "alpha beta") {
		t.Fatalf("non-diff row should render the plain line via HighlightLine; got %q", plain)
	}
}

// TestSetDiffSurvivesCollapse verifies collapse (D-08) does not drop the diff
// data: after collapsing and re-expanding, the inline diff still renders.
func TestSetDiffSurvivesCollapse(t *testing.T) {
	path := "/tmp/d.go"
	m := search.Match{
		Path:       path,
		LineNumber: 1,
		Line:       "one two",
		Submatches: []search.ByteRange{{Start: 4, End: 7}}, // "two"
	}
	r := diffResults(t, path, []search.Match{m})
	r.SetDiff([]replace.FileEdits{{
		Path:  path,
		Edits: []udiff.Edit{{Start: 4, End: 7, New: "SIX"}},
	}})

	r.Home()           // cursor on the file header
	r.ToggleCollapse() // collapse
	r.ToggleCollapse() // expand again

	out := renderRowAt(&r, 1)
	plain := stripSGR(out)
	if !strings.Contains(plain, "twoSIX") {
		t.Fatalf("collapse/expand should not drop diff data; got %q", plain)
	}
}

// stripSGR removes ANSI SGR escape sequences so substring assertions test the
// visible glyph stream only.
func stripSGR(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b { // ESC
			// skip until the terminating 'm' of a CSI SGR sequence.
			j := i + 1
			for j < len(s) && s[j] != 'm' {
				j++
			}
			if j < len(s) {
				i = j + 1
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}
