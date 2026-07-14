package panes

import (
	"testing"

	"tui-search/internal/explorer"
	"tui-search/internal/theme"
)

// Wave 2 (Plan 05.1-02) pure-model tests for the file-explorer Tree — mirroring the
// results_select_test.go pure-model discipline (no teatest; the Tree is a pure
// model). They pin D-07 navigation/collapse over visibleRows(), D-06 lazy child
// insertion with stale-epoch drop, and the Selected() accessor.

func newTree(t *testing.T) Tree {
	t.Helper()
	tr := NewTree(theme.NewStyles(theme.Miami1984()))
	tr.SetWidth(40)
	tr.SetHeight(20)
	return tr
}

// rowVisible reports whether a row with the given path is in the visible projection.
func rowVisible(tr Tree, path string) bool {
	for _, idx := range tr.visibleRows() {
		if tr.rows[idx].path == path {
			return true
		}
	}
	return false
}

// TestTreeNav drives the D-07 nav/expand/collapse cycle over visibleRows(): a root
// with two children, expanding a dir to reveal a depth-2 child, then collapsing to
// hide the whole subtree by depth, with the cursor clamping into range.
func TestTreeNav(t *testing.T) {
	tr := newTree(t)
	tr.SetRoot("/root")
	if got := len(tr.visibleRows()); got != 1 {
		t.Fatalf("fresh root: want 1 visible row, got %d", got)
	}

	tr.InsertChildren("/root", []explorer.Child{{Name: "src", IsDir: true}, {Name: "a.go"}}, 0)
	if got := len(tr.visibleRows()); got != 3 {
		t.Fatalf("after root children: want 3 visible (root, src, a.go), got %d", got)
	}

	// Cursor starts on the root (visible 0); move to src (visible 1, dirs-first order).
	tr.MoveDown()
	if p, isDir, ok := tr.Selected(); !ok || !isDir || p != "/root/src" {
		t.Fatalf("cursor should be on /root/src dir; got %q dir=%v ok=%v", p, isDir, ok)
	}

	// Expand src: loading set, expanded set, a fresh load token returned.
	path, token, ok := tr.Expand(1)
	if !ok || path != "/root/src" {
		t.Fatalf("Expand(1) should expand /root/src; got path=%q ok=%v", path, ok)
	}
	if !tr.rows[1].loading || !tr.rows[1].expanded {
		t.Fatalf("Expand must set loading+expanded on the dir row")
	}

	// Insert its child with the fresh token: the depth-2 row appears; loading clears.
	tr.InsertChildren("/root/src", []explorer.Child{{Name: "x.go"}}, token)
	if got := len(tr.visibleRows()); got != 4 {
		t.Fatalf("after src expand+children: want 4 visible, got %d", got)
	}
	if tr.rows[1].loading {
		t.Fatalf("InsertChildren must clear the parent's loading flag")
	}
	if !rowVisible(tr, "/root/src/x.go") {
		t.Fatalf("depth-2 child /root/src/x.go should be visible while src is expanded")
	}

	// Collapse src: the depth-2 subtree is hidden by depth; sibling a.go stays.
	tr.Collapse(1)
	if got := len(tr.visibleRows()); got != 3 {
		t.Fatalf("after collapse: want 3 visible (x.go hidden), got %d", got)
	}
	if rowVisible(tr, "/root/src/x.go") {
		t.Fatalf("collapsed subtree must hide /root/src/x.go")
	}
	if !rowVisible(tr, "/root/a.go") {
		t.Fatalf("collapsing src must not hide the depth-1 sibling a.go")
	}

	// Cursor stays within [0, len(visible)-1] after the collapse shrinks the list.
	if tr.cursor < 0 || tr.cursor > len(tr.visibleRows())-1 {
		t.Fatalf("cursor %d out of range after collapse (visible=%d)", tr.cursor, len(tr.visibleRows()))
	}
}

// TestTreeSelected pins Selected() over each row kind and the empty-tree case.
func TestTreeSelected(t *testing.T) {
	tr := newTree(t)

	// Empty workspace: no root row → Selected() ok=false, zero visible rows.
	tr.SetRoot("")
	if _, _, ok := tr.Selected(); ok {
		t.Fatalf("empty tree Selected() must return ok=false")
	}
	if got := len(tr.visibleRows()); got != 0 {
		t.Fatalf("empty workspace tree: want 0 visible rows, got %d", got)
	}

	tr.SetRoot("/root")
	tr.InsertChildren("/root", []explorer.Child{{Name: "src", IsDir: true}, {Name: "a.go"}}, 0)

	// Root row (dir).
	if p, isDir, ok := tr.Selected(); !ok || !isDir || p != "/root" {
		t.Fatalf("root Selected() = %q dir=%v ok=%v; want /root dir=true", p, isDir, ok)
	}
	// Move to a file row (root, src, a.go → visible 2 is a.go).
	tr.MoveDown()
	tr.MoveDown()
	if p, isDir, ok := tr.Selected(); !ok || isDir || p != "/root/a.go" {
		t.Fatalf("file Selected() = %q dir=%v ok=%v; want /root/a.go dir=false", p, isDir, ok)
	}
}

// TestTreeStaleEpoch asserts a lazy child insert whose epoch is older than the dir's
// current load token is dropped (D-06 stale-drop), while a current-epoch insert lands.
func TestTreeStaleEpoch(t *testing.T) {
	tr := newTree(t)
	tr.SetRoot("/root")
	tr.InsertChildren("/root", []explorer.Child{{Name: "src", IsDir: true}}, 0)

	_, token, ok := tr.Expand(1)
	if !ok {
		t.Fatalf("Expand(1) on /root/src should succeed")
	}

	// Stale (epoch < current token) → dropped.
	tr.InsertChildren("/root/src", []explorer.Child{{Name: "stale.go"}}, token-1)
	if rowVisible(tr, "/root/src/stale.go") {
		t.Fatalf("stale-epoch InsertChildren must be dropped")
	}

	// Current epoch → accepted.
	tr.InsertChildren("/root/src", []explorer.Child{{Name: "fresh.go"}}, token)
	if !rowVisible(tr, "/root/src/fresh.go") {
		t.Fatalf("current-epoch InsertChildren must be accepted")
	}
}

// TestTreeSelectBodyRow pins the mouse hit-test chain: a click at body-row offset N
// (scroll 0) selects the N-th visible row.
func TestTreeSelectBodyRow(t *testing.T) {
	tr := newTree(t)
	tr.SetRoot("/root")
	tr.InsertChildren("/root", []explorer.Child{{Name: "src", IsDir: true}, {Name: "a.go"}}, 0)

	tr.SelectBodyRow(2) // visible row 2 = a.go
	if p, _, ok := tr.Selected(); !ok || p != "/root/a.go" {
		t.Fatalf("SelectBodyRow(2) should select /root/a.go; got %q ok=%v", p, ok)
	}

	// A click far below the last row clamps to the last row (never panics).
	tr.SelectBodyRow(999)
	if p, _, ok := tr.Selected(); !ok || p != "/root/a.go" {
		t.Fatalf("SelectBodyRow(999) should clamp to the last row /root/a.go; got %q ok=%v", p, ok)
	}
}
