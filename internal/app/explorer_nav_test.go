package app

import (
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/explorer"
	"tui-search/internal/replace"
	"tui-search/internal/search"
)

// Wave 4 tests for the interactive file-explorer input layer (Plan 05.1-04): VS Code
// arrow-key navigation + lazy expand in the FocusResults arm (Task 1), and the
// openPlainFile top-of-file/plain preview seam (Task 2). They drive the root Model
// directly (the dominant pure-state pattern used by explorer_view_test.go /
// routing_test.go) — the tree cursor/selection and the previewEpoch/selected fields
// are directly assertable, so no teatest harness is needed.

func treeDownKey() tea.KeyPressMsg  { return tea.KeyPressMsg{Code: tea.KeyDown} }
func treeUpKey() tea.KeyPressMsg    { return tea.KeyPressMsg{Code: tea.KeyUp} }
func treeRightKey() tea.KeyPressMsg { return tea.KeyPressMsg{Code: tea.KeyRight} }
func treeLeftKey() tea.KeyPressMsg  { return tea.KeyPressMsg{Code: tea.KeyLeft} }
func treeEnterKey() tea.KeyPressMsg { return tea.KeyPressMsg{Code: tea.KeyEnter} }

// TestTreeNav (D-07/D-08): with the results pane focused and the app in explorer view,
// bare ↑/↓ move the tree cursor, → expands a collapsed dir (firing the off-loop
// ListDirCmd) and steps into an already-expanded dir, and ← collapses an expanded dir
// or jumps to the parent. Results-mode navigation is untouched.
func TestTreeNav(t *testing.T) {
	m := newRoutingModel(t) // rooted at "." in explorer view
	m.focus = FocusResults

	// Seed one level under the root: a collapsed dir + a file.
	m.tree.InsertChildren(".", []explorer.Child{
		{Name: "dir1", IsDir: true},
		{Name: "file1.go", IsDir: false},
	}, m.treeEpoch)

	dir1 := filepath.Join(".", "dir1")
	file1 := filepath.Join(".", "file1.go")

	// ↓ moves the cursor from the root onto the first child (dir1).
	m = stepKey(m, treeDownKey())
	if p, isDir, ok := m.tree.Selected(); !ok || p != dir1 || !isDir {
		t.Fatalf("↓ should select dir1; got path=%q isDir=%v ok=%v", p, isDir, ok)
	}

	// ↓ again → file1; ↑ back to dir1.
	m = stepKey(m, treeDownKey())
	if p, _, ok := m.tree.Selected(); !ok || p != file1 {
		t.Fatalf("↓↓ should select file1; got path=%q ok=%v", p, ok)
	}
	m = stepKey(m, treeUpKey())
	if p, _, ok := m.tree.Selected(); !ok || p != dir1 {
		t.Fatalf("↑ should return to dir1; got path=%q ok=%v", p, ok)
	}

	// → on the collapsed dir1 expands it AND returns a non-nil ListDirCmd (D-08: the
	// off-loop directory read fires on every expand).
	mm, cmd := m.Update(treeRightKey())
	m = mm.(Model)
	if cmd == nil {
		t.Fatalf("→ on a collapsed dir must fire the off-loop ListDirCmd (D-08)")
	}
	if _, _, expanded, ok := m.tree.CursorRow(); !ok || !expanded {
		t.Fatalf("→ must expand the collapsed dir; expanded=%v ok=%v", expanded, ok)
	}

	// Children arrive off-loop; simulate the insert stamped with the current treeEpoch.
	m.tree.InsertChildren(dir1, []explorer.Child{{Name: "leaf.go", IsDir: false}}, m.treeEpoch)
	leaf := filepath.Join(dir1, "leaf.go")

	// → on the now-expanded dir1 steps the cursor to its first child (leaf.go).
	m = stepKey(m, treeRightKey())
	if p, _, ok := m.tree.Selected(); !ok || p != leaf {
		t.Fatalf("→ on an expanded dir should step to its first child %q; got %q ok=%v", leaf, p, ok)
	}

	// ← on a file jumps the cursor to the parent dir (dir1).
	m = stepKey(m, treeLeftKey())
	if p, isDir, ok := m.tree.Selected(); !ok || p != dir1 || !isDir {
		t.Fatalf("← on a file should jump to the parent dir %q; got %q isDir=%v ok=%v", dir1, p, isDir, ok)
	}

	// ← on the expanded dir1 collapses it (its subtree is hidden).
	m = stepKey(m, treeLeftKey())
	if _, _, expanded, ok := m.tree.CursorRow(); !ok || expanded {
		t.Fatalf("← on an expanded dir should collapse it; expanded=%v ok=%v", expanded, ok)
	}
	if p, _, ok := m.tree.Selected(); !ok || p != dir1 {
		t.Fatalf("after collapse the cursor should stay on dir1; got %q ok=%v", p, ok)
	}

	// Results-mode nav is unaffected: switching to results view routes ↓ to the results
	// cursor, NOT the tree cursor.
	m.results.Reset()
	m.results.AddBegin("/x/a.go")
	m.results.AddMatches([]search.Match{
		{Path: "/x/a.go", LineNumber: 1, Line: "one", Submatches: []search.ByteRange{{Start: 0, End: 1}}},
		{Path: "/x/a.go", LineNumber: 2, Line: "two", Submatches: []search.ByteRange{{Start: 0, End: 1}}},
	})
	m.results.Finish(2)
	m.viewMode = viewResults
	treeSelBefore, _, _ := m.tree.Selected()
	resSelBefore, _ := m.results.SelectedMatch()
	m = stepKey(m, treeDownKey())
	if p, _, _ := m.tree.Selected(); p != treeSelBefore {
		t.Fatalf("results-mode ↓ must NOT move the tree cursor (D-07); tree moved %q→%q", treeSelBefore, p)
	}
	if resSelAfter, _ := m.results.SelectedMatch(); resSelAfter.LineNumber == resSelBefore.LineNumber {
		t.Fatalf("results-mode ↓ should move the results cursor; stayed at line %d", resSelBefore.LineNumber)
	}
}

// TestTreeOpenPreview (D-10/D-11/D-12): opening a file from the tree previews it from
// the TOP (line 1) with NO match highlight, via openPlainFile — and does so even while
// a replacement is pending, so the D-30 replaced preview never engages (the plain
// on-disk file is always shown). Ctrl+O then opens the same tree-selected file.
func TestTreeOpenPreview(t *testing.T) {
	m := newRoutingModel(t) // rooted at "." in explorer view
	m.focus = FocusResults

	// A pending replacement + a derive for the target file: the D-30 replaced preview
	// MUST NOT engage on a tree open (D-11) — tree-open reads the plain on-disk file.
	m.searchbar.SetReplacement("REPL")
	file := filepath.Join(".", "file1.go")
	m.latestEdits = []replace.FileEdits{{Path: file}}

	// Seed the tree with the file and select it.
	m.tree.InsertChildren(".", []explorer.Child{{Name: "file1.go", IsDir: false}}, m.treeEpoch)
	m = stepKey(m, treeDownKey()) // cursor from root onto file1.go
	if p, isDir, ok := m.tree.Selected(); !ok || p != file || isDir {
		t.Fatalf("precondition: file1.go must be selected; got %q isDir=%v ok=%v", p, isDir, ok)
	}

	epochBefore := m.previewEpoch
	mm, cmd := m.Update(treeEnterKey())
	m = mm.(Model)
	if cmd == nil {
		t.Fatalf("Enter on a tree file must emit a preview-load Cmd")
	}
	if !m.hasSelected || m.selected.Path != file {
		t.Fatalf("tree open must select %q; selected=%+v ok=%v", file, m.selected, m.hasSelected)
	}
	if m.selected.LineNumber != 1 {
		t.Fatalf("tree open must preview from line 1 (top of file, D-10); LineNumber=%d", m.selected.LineNumber)
	}
	if m.selected.Submatches != nil {
		t.Fatalf("tree open must have NO match highlight (nil Submatches, D-10); got %v", m.selected.Submatches)
	}
	if m.previewEpoch <= epochBefore {
		t.Fatalf("tree open must bump previewEpoch: %d→%d", epochBefore, m.previewEpoch)
	}

	// Ctrl+O opens the tree-selected file via the existing openSelected (m.selected set) — D-12.
	var opened string
	m.openFileFn = func(p string) error { opened = p; return nil }
	_, ocmd := m.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	if ocmd == nil {
		t.Fatalf("ctrl+o after a tree open must emit an open Cmd (D-12)")
	}
	ocmd() // run the off-loop opener
	if opened != file {
		t.Fatalf("ctrl+o must open the tree-selected file %q; opened %q (D-12)", file, opened)
	}
}
