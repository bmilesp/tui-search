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

// TestQueryClearedReturnsToExplorer (symmetric counterpart to D-02): D-02 auto-switches
// to the results view when the user types a query; the reverse must also hold — when the
// query transitions from non-empty to EMPTY via editing the query field (deleting the last
// character), the view auto-switches BACK to the explorer tree. Deleting to a still-non-empty
// query must NOT switch (that would fight D-02's typing→results rule), and the auto-switch is
// view-only: it must preserve BOTH the results and tree state (D-04).
func TestQueryClearedReturnsToExplorer(t *testing.T) {
	m := newRoutingModel(t) // rooted at "." (the single workspace folder)
	m.focus = FocusSearchBar
	m.searchbar.SetSubFocusForTest(panes.SubQuery)

	// Seed a two-char query and force the results view — the state D-02 typing produces.
	m.searchbar.SetQuery("fo")
	m.viewMode = viewResults

	// Seed results + tree state so the auto-switch can be asserted to preserve both (D-04).
	seedOneMatch(&m, "/x/a.go", "foo")
	m.results.MoveDown()
	selBefore, okBefore := m.results.SelectedMatch()
	if !okBefore {
		t.Fatalf("precondition: a results row must be selected")
	}
	m.tree.InsertChildren(".", []explorer.Child{{Name: "sub", IsDir: true}}, m.treeEpoch)
	m.tree.MoveDown() // cursor from root onto the first child ("sub")
	treePathBefore, treeDirBefore, treeOKBefore := m.tree.Selected()
	if !treeOKBefore {
		t.Fatalf("precondition: a tree row must be selected after seeding children")
	}

	// First backspace: query "fo" → "f" (still non-empty). Must NOT switch views (D-02 stands).
	m = stepKey(m, tea.KeyPressMsg{Code: tea.KeyBackspace})
	if m.searchbar.Query() != "f" {
		t.Fatalf("precondition: first backspace should leave query %q; got %q", "f", m.searchbar.Query())
	}
	if m.viewMode != viewResults {
		t.Fatalf("deleting to a still-non-empty query must NOT switch views (stays results); got viewMode=%d", m.viewMode)
	}

	// Second backspace: query "f" → "" (empty). Must auto-switch back to the explorer view.
	m = stepKey(m, tea.KeyPressMsg{Code: tea.KeyBackspace})
	if m.searchbar.Query() != "" {
		t.Fatalf("precondition: second backspace should clear the query; got %q", m.searchbar.Query())
	}
	if m.viewMode != viewExplorer {
		t.Fatalf("clearing the query (non-empty→empty) must auto-switch back to explorer; got viewMode=%d", m.viewMode)
	}

	// State preservation (D-04): the auto-switch is view-only — results selection survives.
	selAfter, okAfter := m.results.SelectedMatch()
	if okBefore != okAfter || selBefore.Path != selAfter.Path || selBefore.LineNumber != selAfter.LineNumber {
		t.Fatalf("results state must survive the query-cleared auto-switch (D-04): before=%q after=%q",
			selBefore.Path, selAfter.Path)
	}
	// ... and the tree expansion/selection survives too.
	treePathAfter, treeDirAfter, treeOKAfter := m.tree.Selected()
	if treeOKBefore != treeOKAfter || treePathBefore != treePathAfter || treeDirBefore != treeDirAfter {
		t.Fatalf("tree state must survive the query-cleared auto-switch (D-04): before=%q after=%q",
			treePathBefore, treePathAfter)
	}
}

// TestQueryClearedInExplorerIsNoOp: when the tree is ALREADY the active view, an empty-query
// edit is a no-op — the auto-switch must not fight a manual Ctrl+E back to the explorer, nor
// toggle anything. Editing the (already empty) query while in explorer view stays in explorer.
func TestQueryClearedInExplorerIsNoOp(t *testing.T) {
	m := newRoutingModel(t)
	m.focus = FocusSearchBar
	m.searchbar.SetSubFocusForTest(panes.SubQuery)

	// Single-char query, but already in explorer view (e.g. the user pressed Ctrl+E back).
	m.searchbar.SetQuery("f")
	m.viewMode = viewExplorer

	// Backspace to empty while in explorer: a no-op — the view stays explorer.
	m = stepKey(m, tea.KeyPressMsg{Code: tea.KeyBackspace})
	if m.searchbar.Query() != "" {
		t.Fatalf("precondition: backspace should clear the one-char query; got %q", m.searchbar.Query())
	}
	if m.viewMode != viewExplorer {
		t.Fatalf("an empty-query edit while already in explorer must be a no-op; got viewMode=%d", m.viewMode)
	}
}

// TestBackspaceOnEmptyQueryKeepsExplorer (05.1-04 checkpoint defect): the query→view rule
// is STATELESS on every query-field edit — query empty after the edit ⇒ explorer, non-empty
// ⇒ results. The prior implementation only switched to explorer on the non-empty→empty
// TRANSITION, so an EXTRA backspace on an already-empty query (empty→empty) fell through to
// the results branch and bounced the view back to results. This asserts that ANY number of
// backspaces on an empty query keeps (or returns to) the explorer view.
func TestBackspaceOnEmptyQueryKeepsExplorer(t *testing.T) {
	m := newRoutingModel(t) // rooted at "." (the single workspace folder)
	m.focus = FocusSearchBar
	m.searchbar.SetSubFocusForTest(panes.SubQuery)

	// Seed a one-char query and force the results view — the state D-02 typing produces.
	m.searchbar.SetQuery("f")
	m.viewMode = viewResults

	// First backspace clears the query (non-empty→empty) → auto-switch to explorer.
	m = stepKey(m, tea.KeyPressMsg{Code: tea.KeyBackspace})
	if m.searchbar.Query() != "" {
		t.Fatalf("precondition: backspace should clear the one-char query; got %q", m.searchbar.Query())
	}
	if m.viewMode != viewExplorer {
		t.Fatalf("clearing the query must auto-switch to explorer; got viewMode=%d", m.viewMode)
	}

	// Every SUBSEQUENT backspace on the already-empty query (empty→empty) must KEEP the
	// explorer view — the reported defect bounced it back to results on the extra keypress.
	for i := 0; i < 5; i++ {
		m = stepKey(m, tea.KeyPressMsg{Code: tea.KeyBackspace})
		if m.searchbar.Query() != "" {
			t.Fatalf("query must stay empty after extra backspace #%d; got %q", i+1, m.searchbar.Query())
		}
		if m.viewMode != viewExplorer {
			t.Fatalf("extra backspace #%d on an empty query must keep the explorer view; got viewMode=%d", i+1, m.viewMode)
		}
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
