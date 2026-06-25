package panes

import (
	"strings"
	"testing"

	udiff "github.com/aymanbagabas/go-udiff"

	"tui-search/internal/replace"
	"tui-search/internal/search"
	"tui-search/internal/theme"
)

// Wave 5 RED tests for D-17 single-line results: a line-number gutter prefix on
// every match/diff row, no-wrap ellipsis truncation, the [ / ] context window
// (WidenContext/NarrowContext), and a match-centered window that keeps the matched
// span visible when it falls past the truncation point. The existing inline-diff
// adjacency tests (results_diff_test.go) must stay GREEN (DiffComposes).

// ctxResults builds a results pane seeded with one file group + match rows at the
// given width so the windowing math is exercised deterministically.
func ctxResults(t *testing.T, width int, path string, matches []search.Match) Results {
	t.Helper()
	s := theme.NewStyles(theme.Miami1984())
	r := NewResults(s)
	r.SetWidth(width)
	r.SetHeight(20)
	r.Reset()
	r.AddBegin(path)
	r.AddMatches(matches)
	r.Finish(len(matches))
	return r
}

// TestLineNumberPrefix asserts a rendered match row begins with the match's
// LineNumber (via the injected Gutter style) for both a plain search row and a
// diff row.
func TestLineNumberPrefix(t *testing.T) {
	path := "/tmp/p.go"
	m := search.Match{Path: path, LineNumber: 42, Line: "foo bar baz", Submatches: []search.ByteRange{{Start: 4, End: 7}}}
	r := ctxResults(t, 80, path, []search.Match{m})

	// Plain (no diff) row.
	out := renderRowAt(&r, 1)
	if !strings.Contains(stripSGR(out), "42") {
		t.Fatalf("plain match row should carry the line number 42; got %q", stripSGR(out))
	}

	// Diff row.
	r.SetDiff([]replace.FileEdits{{Path: path, Edits: []udiff.Edit{{Start: 4, End: 7, New: "QUX"}}}})
	out = renderRowAt(&r, 1)
	plain := stripSGR(out)
	if !strings.Contains(plain, "42") {
		t.Fatalf("diff match row should carry the line number 42; got %q", plain)
	}
	if !strings.Contains(plain, "barQUX") {
		t.Fatalf("diff row should still compose the zero-gap inline diff; got %q", plain)
	}
}

// TestNoWrapEllipsis asserts a long line renders on exactly ONE visual line ending
// in the ellipsis, with no embedded newline.
func TestNoWrapEllipsis(t *testing.T) {
	path := "/tmp/long.go"
	long := strings.Repeat("abcdefghij ", 40) // ~440 cells, far wider than the pane
	m := search.Match{Path: path, LineNumber: 1, Line: long, Submatches: []search.ByteRange{{Start: 0, End: 3}}}
	r := ctxResults(t, 40, path, []search.Match{m})

	out := renderRowAt(&r, 1)
	if strings.Contains(out, "\n") {
		t.Fatalf("a long row must render on ONE line (no newline); got %q", out)
	}
	plain := stripSGR(out)
	if !strings.Contains(plain, "…") {
		t.Fatalf("a truncated long row should end with an ellipsis; got %q", plain)
	}
}

// TestContextWindow asserts WidenContext grows and NarrowContext shrinks the
// visible content, clamped to a floor.
func TestContextWindow(t *testing.T) {
	r := NewResults(theme.NewStyles(theme.Miami1984()))
	r.SetWidth(80)

	if r.ContextWidth() != 0 {
		t.Fatalf("context width should default to 0 (full pane); got %d", r.ContextWidth())
	}
	r.NarrowContext()
	narrowed := r.ContextWidth()
	if narrowed == 0 || narrowed >= 80 {
		t.Fatalf("NarrowContext should set an explicit width below the full pane; got %d", narrowed)
	}
	r.WidenContext()
	if r.ContextWidth() <= narrowed {
		t.Fatalf("WidenContext should grow the window above %d; got %d", narrowed, r.ContextWidth())
	}

	// Floor: many narrows clamp, never collapsing to <= 0.
	for i := 0; i < 50; i++ {
		r.NarrowContext()
	}
	if r.ContextWidth() < contextFloor {
		t.Fatalf("NarrowContext should clamp at the floor %d; got %d", contextFloor, r.ContextWidth())
	}
}

// TestMatchStaysVisible asserts that when the matched span begins past the
// truncation point of a long line, the rendered window centers on the match so the
// matched/replacement bytes remain visible (with a leading ellipsis when clipped on
// the left).
func TestMatchStaysVisible(t *testing.T) {
	path := "/tmp/far.go"
	// A long prefix of filler, then the match "NEEDLE" far past the pane width.
	prefix := strings.Repeat("x", 200)
	line := prefix + "NEEDLE" + strings.Repeat("y", 50)
	start := len(prefix)
	m := search.Match{Path: path, LineNumber: 7, Line: line, Submatches: []search.ByteRange{{Start: start, End: start + 6}}}
	r := ctxResults(t, 40, path, []search.Match{m})

	// Plain (highlight) row: the matched span must survive the window.
	out := renderRowAt(&r, 1)
	plain := stripSGR(out)
	if !strings.Contains(plain, "NEEDLE") {
		t.Fatalf("match past the truncation point must stay visible (highlight row); got %q", plain)
	}
	if !strings.Contains(plain, "…") {
		t.Fatalf("a left-clipped window should show a leading ellipsis; got %q", plain)
	}

	// Diff row: the matched span and replacement must both survive the window.
	r.SetDiff([]replace.FileEdits{{Path: path, Edits: []udiff.Edit{{Start: start, End: start + 6, New: "THREAD"}}}})
	out = renderRowAt(&r, 1)
	plain = stripSGR(out)
	if !strings.Contains(plain, "NEEDLE") || !strings.Contains(plain, "THREAD") {
		t.Fatalf("match-centered diff window should keep [old][new] visible; got %q", plain)
	}
}
