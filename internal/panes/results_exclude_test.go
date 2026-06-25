package panes

import (
	"strings"
	"testing"

	udiff "github.com/aymanbagabas/go-udiff"

	"tui-search/internal/replace"
	"tui-search/internal/search"
)

// Wave 3 RED tests for per-match / per-file exclude in the results pane
// (plan 05-03 Task 2 / RPL-04 / D-09). They pin: opt-out default (every fresh
// match row included), ExcludeMatch / ExcludeFile toggling, excluded rows staying
// VISIBLE rendered struck+faint via the injected DiffExcluded style, the
// included-only edit projection dropping excluded matches, and collapse staying
// independent of inclusion.

// excludeResults builds a two-file results pane (file A: 2 matches, file B: 1
// match) so the per-file walk-to-header behavior can be exercised distinctly from
// the per-match toggle.
func excludeResults(t *testing.T) (Results, []replace.FileEdits) {
	t.Helper()
	mA1 := search.Match{Path: "/a.go", LineNumber: 1, Line: "foo one", Submatches: []search.ByteRange{{Start: 0, End: 3}}}
	mA2 := search.Match{Path: "/a.go", LineNumber: 2, Line: "foo two", Submatches: []search.ByteRange{{Start: 0, End: 3}}}
	mB1 := search.Match{Path: "/b.go", LineNumber: 1, Line: "foo three", Submatches: []search.ByteRange{{Start: 0, End: 3}}}

	r := diffResults(t, "/a.go", nil) // reuse the Reset()+styles helper; we re-seed below
	r.Reset()
	r.AddBegin("/a.go")
	r.AddMatches([]search.Match{mA1, mA2})
	r.AddBegin("/b.go")
	r.AddMatches([]search.Match{mB1})
	r.Finish(3)

	perFile := []replace.FileEdits{
		{Path: "/a.go", Edits: []udiff.Edit{{Start: 0, End: 3, New: "X"}, {Start: 8, End: 11, New: "X"}}},
		{Path: "/b.go", Edits: []udiff.Edit{{Start: 0, End: 3, New: "X"}}},
	}
	return r, perFile
}

// TestExcludeDefaultIncluded asserts every fresh match row is included==true
// (opt-out, D-09): the included projection over a virgin set returns ALL files'
// edits.
func TestExcludeDefaultIncluded(t *testing.T) {
	r, perFile := excludeResults(t)
	got := r.IncludedFileEdits(perFile)
	if len(got) != 2 {
		t.Fatalf("default opt-out: expected all 2 files included; got %d", len(got))
	}
	total := 0
	for _, fe := range got {
		total += len(fe.Edits)
	}
	if total != 3 {
		t.Fatalf("default opt-out: expected all 3 edits included; got %d", total)
	}
}

// TestExcludeMatchDropsEdit asserts excluding ONE match row drops exactly its edit
// from the included projection while leaving the row VISIBLE (RPL-04 / D-09).
func TestExcludeMatchDropsEdit(t *testing.T) {
	r, perFile := excludeResults(t)

	// Cursor layout (visible): 0=fileA header, 1=mA1, 2=mA2, 3=fileB header, 4=mB1.
	visBefore := len(r.visibleRows())
	r.cursor = 1 // mA1
	r.ExcludeMatch()

	// Row stays visible (NOT removed like collapse).
	if got := len(r.visibleRows()); got != visBefore {
		t.Fatalf("excluded row must stay visible: visible before=%d after=%d", visBefore, got)
	}

	got := r.IncludedFileEdits(perFile)
	total := 0
	for _, fe := range got {
		total += len(fe.Edits)
	}
	if total != 2 {
		t.Fatalf("excluding one match must drop exactly one edit: expected 2 remaining, got %d", total)
	}
}

// TestExcludeFileDropsWholeFile asserts X excludes every match under the focused
// file (walk-to-header like ToggleCollapse): file A's two edits vanish from the
// projection, file B's remain.
func TestExcludeFileDropsWholeFile(t *testing.T) {
	r, perFile := excludeResults(t)

	r.cursor = 2 // mA2 — a match row under file A; X must flip the whole file
	r.ExcludeFile()

	got := r.IncludedFileEdits(perFile)
	for _, fe := range got {
		if fe.Path == "/a.go" {
			t.Fatalf("ExcludeFile must drop all of file A's edits; still present: %v", fe.Edits)
		}
	}
	// File B untouched.
	bTotal := 0
	for _, fe := range got {
		if fe.Path == "/b.go" {
			bTotal += len(fe.Edits)
		}
	}
	if bTotal != 1 {
		t.Fatalf("ExcludeFile must leave the other file intact: file B edits=%d want 1", bTotal)
	}
}

// TestExcludedRowRendersStruck asserts an excluded match row renders DIFFERENTLY
// from its included form (the injected DiffExcluded strikethrough+faint style is
// applied) while staying visible with its text — consumed from Styles, never a raw
// literal (SC-5).
func TestExcludedRowRendersStruck(t *testing.T) {
	r, _ := excludeResults(t)

	// The included render first (cursor 1 = mA1, unselected).
	included := renderRowAt(&r, 1)

	r.cursor = 1
	r.ExcludeMatch()
	excluded := renderRowAt(&r, 1)

	if excluded == included {
		t.Fatalf("excluded row must render differently (struck+faint) from included; both=%q", included)
	}
	// Strikethrough is SGR 9; lipgloss emits it inside an escape run.
	if !strings.Contains(excluded, "\x1b[9") && !strings.Contains(excluded, ";9") {
		t.Fatalf("excluded row should carry the strikethrough SGR; got %q", excluded)
	}
	if !strings.Contains(stripSGR(excluded), "foo one") {
		t.Fatalf("excluded row must stay visible with its text; got %q", stripSGR(excluded))
	}
}

// TestCollapseIndependentOfInclude asserts collapsing a file does NOT change
// inclusion (D-08 vs D-09 are separate affordances).
func TestCollapseIndependentOfInclude(t *testing.T) {
	r, perFile := excludeResults(t)

	r.cursor = 0 // file A header
	r.ToggleCollapse()

	// Collapse hid A's match rows but inclusion is unchanged: all edits still
	// projected.
	got := r.IncludedFileEdits(perFile)
	total := 0
	for _, fe := range got {
		total += len(fe.Edits)
	}
	if total != 3 {
		t.Fatalf("collapse must not change inclusion: expected 3 edits, got %d", total)
	}
}
