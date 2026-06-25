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

// TestContextWindowFixed asserts the context window is a FIXED 75% of the pane
// width — 25% narrower than the pane (D-17 AMENDED) — NOT user-adjustable — and is
// floored on a tiny pane so it never collapses below a readable span.
func TestContextWindowFixed(t *testing.T) {
	r := NewResults(theme.NewStyles(theme.Miami1984()))

	// 75% of an 80-cell pane is 60 cells.
	r.SetWidth(80)
	if got, want := r.contextWindowWidth(), 80*contextPctNum/contextPctDen; got != want {
		t.Fatalf("context window should be a fixed 75%% of the pane (%d); got %d", want, got)
	}

	// 75% of a 200-cell pane is 150 cells — it tracks the pane width, fixed fraction.
	r.SetWidth(200)
	if got, want := r.contextWindowWidth(), 200*contextPctNum/contextPctDen; got != want {
		t.Fatalf("context window should track 75%% of the pane (%d); got %d", want, got)
	}

	// On a tiny pane the fraction would fall below the floor — it clamps up.
	r.SetWidth(4)
	if got := r.contextWindowWidth(); got < contextFloor {
		t.Fatalf("context window should clamp at the floor %d on a tiny pane; got %d", contextFloor, got)
	}
}

// TestMatchStaysVisible asserts that when the matched span begins past the
// truncation point of a long line, the rendered window centers on the match so the
// matched/replacement bytes remain visible (with a leading ellipsis when clipped on
// the left).
func TestMatchStaysVisible(t *testing.T) {
	path := "/tmp/far.go"
	// A long prefix of filler, then the match "NEEDLE" far past the pane width. The
	// pane is wide enough that its FIXED 25% context window (D-17 AMENDED) can hold
	// the matched span + its replacement; the assertion is that the match-centered
	// window keeps that span visible even though it begins far past the pane width.
	prefix := strings.Repeat("x", 200)
	line := prefix + "NEEDLE" + strings.Repeat("y", 50)
	start := len(prefix)
	m := search.Match{Path: path, LineNumber: 7, Line: line, Submatches: []search.ByteRange{{Start: start, End: start + 6}}}
	r := ctxResults(t, 120, path, []search.Match{m})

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
