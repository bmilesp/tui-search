package app

import (
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/explorer"
)

// Wave 4 mouse tests for the interactive file-explorer (Plan 05.1-04, Task 3): in
// explorer view a click in the results-pane band hit-tests the TREE (select + focus,
// and open on a file row), and the mouse wheel scrolls the tree — with results-mode
// mouse behavior left unchanged. They drive the root Model directly.

// TestTreeMouse (D-12/D-16): a click in the results band selects the clicked tree row
// and focuses the pane; a file-row click opens the plain file (openPlainFile) while a
// dir-row click toggles the folder open/closed to reveal its contents (same seam as
// Enter); the wheel scrolls the tree in explorer view and the results list in results
// view.
func TestTreeMouse(t *testing.T) {
	m := newRoutingModel(t) // explorer view, rooted at "."
	m.tree.InsertChildren(".", []explorer.Child{
		{Name: "dir1", IsDir: true},
		{Name: "file1.go", IsDir: false},
	}, m.treeEpoch)
	dir1 := filepath.Join(".", "dir1")
	file1 := filepath.Join(".", "file1.go")

	// Click the FILE row (visible index 2 → body offset 2): focus results + select +
	// open the plain file (openPlainFile sets selected/LineNumber:1 + bumps epoch).
	epochBefore := m.previewEpoch
	mm, cmd := m.handleMouse(mouseClick(3, treeBodyTopY+2))
	m = mm.(Model)
	if m.focus != FocusResults {
		t.Fatalf("clicking the tree band should focus the results pane; got %v", m.focus)
	}
	if p, isDir, ok := m.tree.Selected(); !ok || p != file1 || isDir {
		t.Fatalf("click should select file1.go; got %q isDir=%v ok=%v", p, isDir, ok)
	}
	if cmd == nil || m.selected.Path != file1 || m.selected.LineNumber != 1 {
		t.Fatalf("clicking a tree FILE row should openPlainFile; cmd=%v selected=%+v", cmd, m.selected)
	}
	if m.previewEpoch <= epochBefore {
		t.Fatalf("clicking a file must bump previewEpoch: %d→%d", epochBefore, m.previewEpoch)
	}

	// Click the DIR row (visible index 1 → body offset 1): select + focus, and EXPAND
	// the folder to reveal its contents (fires the off-loop ListDirCmd), mirroring Enter.
	mm, cmd = m.handleMouse(mouseClick(3, treeBodyTopY+1))
	m = mm.(Model)
	if p, isDir, ok := m.tree.Selected(); !ok || p != dir1 || !isDir {
		t.Fatalf("click should select dir1; got %q isDir=%v ok=%v", p, isDir, ok)
	}
	if cmd == nil {
		t.Fatalf("clicking a collapsed tree DIR row should expand it and fire ListDirCmd; got nil cmd")
	}
	if _, _, expanded, ok := m.tree.CursorRow(); !ok || !expanded {
		t.Fatalf("clicking a collapsed dir should mark it expanded; expanded=%v ok=%v", expanded, ok)
	}

	// Click the SAME (now-expanded) DIR row again: collapse it, no command.
	mm, cmd = m.handleMouse(mouseClick(3, treeBodyTopY+1))
	m = mm.(Model)
	if _, _, expanded, ok := m.tree.CursorRow(); !ok || expanded {
		t.Fatalf("clicking an expanded dir should collapse it; expanded=%v ok=%v", expanded, ok)
	}
	if cmd != nil {
		t.Fatalf("collapsing a dir on click should fire no command; got cmd=%v", cmd)
	}

	// Wheel-down over the tree band scrolls the tree cursor (explorer view).
	m.tree.SelectVisibleRow(0) // reset cursor to the root
	selBefore, _, _ := m.tree.Selected()
	mm, _ = m.handleMouse(mouseWheel(3, treeBodyTopY, tea.MouseWheelDown))
	m = mm.(Model)
	downPos, _, _ := m.tree.Selected()
	if downPos == selBefore {
		t.Fatalf("wheel-down over the tree should move the tree cursor; stayed at %q", selBefore)
	}
	// Wheel-up moves it back up.
	mm, _ = m.handleMouse(mouseWheel(3, treeBodyTopY, tea.MouseWheelUp))
	m = mm.(Model)
	if p, _, _ := m.tree.Selected(); p == downPos {
		t.Fatalf("wheel-up over the tree should move the tree cursor back up; stayed at %q", downPos)
	}

	// Results-mode mouse is unchanged: in results view the wheel scrolls the results
	// cursor, NOT the tree cursor.
	m.viewMode = viewResults
	seedResultsGroup(&m, "/y/b.go", 5)
	treeSel, _, _ := m.tree.Selected()
	resBefore, _ := m.results.SelectedMatch()
	mm, _ = m.handleMouse(mouseWheel(3, treeBodyTopY, tea.MouseWheelDown))
	m = mm.(Model)
	if p, _, _ := m.tree.Selected(); p != treeSel {
		t.Fatalf("results-mode wheel must NOT move the tree cursor; moved %q→%q", treeSel, p)
	}
	if r, _ := m.results.SelectedMatch(); r.LineNumber == resBefore.LineNumber {
		t.Fatalf("results-mode wheel should scroll the results cursor; stayed at line %d", resBefore.LineNumber)
	}
}
