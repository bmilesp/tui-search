package app

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/explorer"
	"tui-search/internal/panes"
	"tui-search/internal/theme"
	"tui-search/internal/workspace"
)

// Regression tests for the user-reported defect (05.1-04 checkpoint): "when i select a
// folder and have no search/replace input it doesn't list the files and folders."
//
// Root cause: reRootTree() SetRoot()s the scoped folder as an EXPANDED root row but
// dispatched NO explorer.ListDirCmd — so the root's children were never loaded until the
// user manually re-expanded. The tree launched (and re-rooted on every scope change)
// showing only an empty expanded root. These tests drive Model directly (the dominant
// pure-state pattern) and execute the dispatched Cmd to assert the off-loop root listing
// actually fires and populates the tree — with an EMPTY query, exactly the bug scenario.

// drainForDirListed runs cmd (unwrapping a tea.Batch) and returns the first
// explorer.DirListedMsg it yields, failing if none is produced.
func drainForDirListed(t *testing.T, cmd tea.Cmd) explorer.DirListedMsg {
	t.Helper()
	if cmd == nil {
		t.Fatalf("expected a non-nil Cmd dispatching the root listing, got nil")
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			if c == nil {
				continue
			}
			if dl, ok := c().(explorer.DirListedMsg); ok {
				return dl
			}
		}
		t.Fatalf("no explorer.DirListedMsg found in the dispatched batch")
	}
	if dl, ok := msg.(explorer.DirListedMsg); ok {
		return dl
	}
	t.Fatalf("dispatched Cmd did not yield a DirListedMsg; got %T", msg)
	return explorer.DirListedMsg{}
}

// TestExplorerLaunchListsRoot: launching in explorer view with folders and an EMPTY query
// must dispatch the scoped root's directory listing (Init), and delivering that listing
// must populate the tree with the folder's files — the exact reported scenario.
func TestExplorerLaunchListsRoot(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := New(theme.NewStyles(theme.Miami1984()), workspace.Workspace{Folders: []string{dir}}, t.TempDir(), false)
	mm, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = mm.(Model)

	// Precondition: empty query, explorer view, rooted at the scoped folder (the bug case).
	if m.searchbar.Query() != "" {
		t.Fatalf("precondition: query must be empty for the reported scenario; got %q", m.searchbar.Query())
	}
	if m.viewMode != viewExplorer {
		t.Fatalf("precondition: app must launch in explorer view (D-01)")
	}
	if p, _, ok := m.tree.Selected(); !ok || p != dir {
		t.Fatalf("precondition: tree must be rooted at %q; got %q ok=%v", dir, p, ok)
	}

	// Init must dispatch the launch listing even with an empty query (D-01/D-05).
	dl := drainForDirListed(t, m.Init())
	if dl.Path != dir {
		t.Fatalf("launch listing must target the scoped root %q; got %q", dir, dl.Path)
	}
	if dl.Epoch != m.treeEpoch {
		t.Fatalf("launch listing must be stamped with the current treeEpoch %d; got %d", m.treeEpoch, dl.Epoch)
	}

	// Delivering the listing populates the tree with the root's file (VS Code parity).
	mm, _ = m.Update(dl)
	m = mm.(Model)
	m.tree.MoveDown() // from the root onto the first listed child
	if p, _, ok := m.tree.Selected(); !ok || filepath.Base(p) != "hello.go" {
		t.Fatalf("after the launch listing the tree must show the root's files; selected=%q ok=%v", p, ok)
	}
}

// TestExplorerCycleScopeListsNewRoot: cycling the scope selector re-roots the tree AND
// dispatches the new folder's listing (not just an empty expanded root), with an EMPTY
// query — so selecting a folder always lists its files/folders.
func TestExplorerCycleScopeListsNewRoot(t *testing.T) {
	a := t.TempDir()
	b := t.TempDir()
	if err := os.WriteFile(filepath.Join(b, "inb.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := New(theme.NewStyles(theme.Miami1984()), workspace.Workspace{Folders: []string{a, b}}, t.TempDir(), false)
	mm, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = mm.(Model)

	// Focus the scope selector and cycle from folder a to folder b.
	m.focus = FocusSearchBar
	m.searchbar.SetSubFocusForTest(panes.SubFolderScope)
	mm, cmd := m.Update(scopeCycleKey())
	m = mm.(Model)

	if p, _, ok := m.tree.Selected(); !ok || p != b {
		t.Fatalf("cycling the scope must re-root the tree to %q; got %q ok=%v", b, p, ok)
	}

	// The re-root must dispatch the new scope's listing (the bug: it dispatched nothing).
	dl := drainForDirListed(t, cmd)
	if dl.Path != b {
		t.Fatalf("cycle-scope listing must target the new root %q; got %q", b, dl.Path)
	}

	mm, _ = m.Update(dl)
	m = mm.(Model)
	m.tree.MoveDown()
	if p, _, ok := m.tree.Selected(); !ok || filepath.Base(p) != "inb.txt" {
		t.Fatalf("after the cycle-scope listing the tree must show %q's files; selected=%q ok=%v", b, p, ok)
	}
}
