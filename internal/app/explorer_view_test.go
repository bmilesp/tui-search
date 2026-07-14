package app

import (
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/explorer"
	"tui-search/internal/panes"
)

// Wave 3 tests for wiring the file-explorer into the app root as a second view-mode
// of the results-pane region (Plan 05.1-03). They drive the root Model directly (the
// dominant pure-state pattern used by scope_test.go / routing_test.go — the model
// state is directly assertable, so no teatest harness is needed) asserting:
//   - the app launches in explorer view and Ctrl+E toggles focus-independently (D-01/D-03),
//   - toggling is view-only — results + tree state survive a Ctrl+E round-trip (D-04),
//   - reRootTree keeps the tree root in lockstep with the scope selector and its
//     treeEpoch bump drops a stale in-flight DirListedMsg (D-05/D-08).

// ctrlE is the focus-independent Ctrl+E explorer-toggle chord (Text-bearing so the
// test also exercises the isCtrlChord Text-resilient matcher — T-51-06).
func ctrlE() tea.KeyPressMsg { return tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl, Text: "e"} }

// TestViewModeToggle (D-01/D-03/D-02): the app launches painting the explorer; Ctrl+E
// flips explorer↔results focus-independently (even with a focused text field, where the
// chord must never leak in as literal text); and typing a query char forces results.
func TestViewModeToggle(t *testing.T) {
	m := newRoutingModel(t)

	// D-01: launches in explorer view.
	if m.viewMode != viewExplorer {
		t.Fatalf("app must launch in explorer view (D-01); got viewMode=%d", m.viewMode)
	}

	// D-03: Ctrl+E from a FOCUSED search bar (a text field) toggles the view AND never
	// leaks into the query — the isCtrlChord matcher wins before input forwarding (T-51-06).
	m.focus = FocusSearchBar
	qBefore := m.searchbar.Query()
	m = stepKey(m, ctrlE())
	if m.viewMode != viewResults {
		t.Fatalf("ctrl+e should switch explorer→results; got viewMode=%d", m.viewMode)
	}
	if m.searchbar.Query() != qBefore {
		t.Fatalf("ctrl+e must not leak into the focused query field (D-03/T-51-06); query=%q", m.searchbar.Query())
	}

	// Ctrl+E again returns to explorer.
	m = stepKey(m, ctrlE())
	if m.viewMode != viewExplorer {
		t.Fatalf("ctrl+e again should return results→explorer; got viewMode=%d", m.viewMode)
	}

	// Focus-independent: the same chord toggles from the results pane too.
	m.focus = FocusResults
	m = stepKey(m, ctrlE())
	if m.viewMode != viewResults {
		t.Fatalf("ctrl+e from results focus should toggle to results view; got viewMode=%d", m.viewMode)
	}

	// D-02: typing a character into the query field forces results view.
	m.viewMode = viewExplorer
	m.focus = FocusSearchBar
	m.searchbar.SetSubFocusForTest(panes.SubQuery)
	m = stepKey(m, tea.KeyPressMsg{Code: 'a', Text: "a"})
	if m.viewMode != viewResults {
		t.Fatalf("typing in the query field must force results view (D-02); got viewMode=%d", m.viewMode)
	}
}

// TestToggleViewOnly (D-04): a Ctrl+E round-trip is view-only — the results rows/cursor
// AND the tree's expansion/selection are all preserved (nothing recomputed or cleared).
func TestToggleViewOnly(t *testing.T) {
	m := newRoutingModel(t) // rooted at "." (the single workspace folder)

	// Seed results and move the cursor onto a match row.
	seedOneMatch(&m, "/x/a.go", "alpha")
	m.results.MoveDown()
	selBefore, okBefore := m.results.SelectedMatch()
	if !okBefore {
		t.Fatalf("precondition: a results row must be selected")
	}

	// Seed tree expansion state: insert children under the root, then select one.
	m.tree.InsertChildren(".", []explorer.Child{
		{Name: "sub", IsDir: true},
		{Name: "f.go", IsDir: false},
	}, m.treeEpoch)
	m.tree.MoveDown() // cursor from root onto the first child ("sub")
	treePathBefore, treeDirBefore, treeOKBefore := m.tree.Selected()
	if !treeOKBefore {
		t.Fatalf("precondition: a tree row must be selected after seeding children")
	}

	// Ctrl+E to results, then Ctrl+E back to explorer — a pure state flip.
	m = stepKey(m, ctrlE())
	m = stepKey(m, ctrlE())

	// Results selection preserved (Match has slice fields — compare by identity fields).
	selAfter, okAfter := m.results.SelectedMatch()
	if okBefore != okAfter || selBefore.Path != selAfter.Path || selBefore.LineNumber != selAfter.LineNumber {
		t.Fatalf("results selection must survive a Ctrl+E round-trip (D-04): before=%v/%q after=%v/%q",
			okBefore, selBefore.Path, okAfter, selAfter.Path)
	}

	// Tree expansion/selection preserved.
	treePathAfter, treeDirAfter, treeOKAfter := m.tree.Selected()
	if treeOKBefore != treeOKAfter || treePathBefore != treePathAfter || treeDirBefore != treeDirAfter {
		t.Fatalf("tree selection must survive a Ctrl+E round-trip (D-04): before=%q after=%q",
			treePathBefore, treePathAfter)
	}
}

// TestTreeReRoot (D-05/D-08): the tree launches rooted at the selected scope; cycling the
// scope re-roots it to the newly-selected folder and bumps treeEpoch so a stale in-flight
// DirListedMsg (old epoch) is dropped while a current-epoch one inserts under the new root.
func TestTreeReRoot(t *testing.T) {
	a, b := seedTwoFolders(t)
	d := newScopeDriver(t, []string{a, b})

	// Launched rooted at the first folder a (D-05 launch re-root).
	if path, _, ok := d.m.tree.Selected(); !ok || path != a {
		t.Fatalf("tree must launch rooted at the first folder %q; got %q ok=%v (D-05)", a, path, ok)
	}

	// A prior expand-load populated the old root.
	d.m.tree.InsertChildren(a, []explorer.Child{{Name: "old", IsDir: true}}, d.m.treeEpoch)
	epochBefore := d.m.treeEpoch

	// Cycle the scope selector → re-roots the tree to b and bumps treeEpoch.
	d.m.focus = FocusSearchBar
	d.m.searchbar.SetSubFocusForTest(panes.SubFolderScope)
	d.step(scopeCycleKey())

	if path, _, ok := d.m.tree.Selected(); !ok || path != b {
		t.Fatalf("cycling the scope must re-root the tree to %q; got %q ok=%v (D-05)", b, path, ok)
	}
	if d.m.treeEpoch <= epochBefore {
		t.Fatalf("re-root must bump treeEpoch: %d→%d (D-05)", epochBefore, d.m.treeEpoch)
	}

	// A stale DirListedMsg stamped with the OLD treeEpoch is dropped by the Update guard.
	d.step(explorer.DirListedMsg{Epoch: epochBefore, Path: b, Entries: []explorer.Child{{Name: "stale", IsDir: false}}})
	d.m.tree.MoveDown() // only the root is visible → cursor stays on the root
	if p, _, _ := d.m.tree.Selected(); p != b {
		t.Fatalf("a stale-epoch DirListedMsg must be dropped (tree unchanged); selected=%q want root %q (D-08)", p, b)
	}

	// A current-epoch DirListedMsg inserts children under the new root.
	d.step(explorer.DirListedMsg{Epoch: d.m.treeEpoch, Path: b, Entries: []explorer.Child{{Name: "fresh", IsDir: false}}})
	d.m.tree.MoveDown() // from the root onto the inserted child
	if p, _, _ := d.m.tree.Selected(); filepath.Base(p) != "fresh" {
		t.Fatalf("a current-epoch DirListedMsg should insert 'fresh' under the new root; selected=%q (D-08)", p)
	}
}
