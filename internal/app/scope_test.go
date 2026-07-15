package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/panes"
	"tui-search/internal/search"
	"tui-search/internal/theme"
	"tui-search/internal/workspace"
)

// Wave 6 tests for the app wiring of D-20 (modal Tab/delete routing) and D-21
// (scoped search re-run). They drive the root Model directly with the existing spy
// seams: startSearchFn captures the BuildArgs argv (so the scoped path operands are
// asserted with NO real rg), and saveFn spies the immediate save fired on remove.

// scopeDriver wraps a Model whose startSearchFn captures the argv and whose saveFn
// records save invocations.
type scopeDriver struct {
	m        Model
	lastArgs []string
	runs     int
	saves    int
}

func newScopeDriver(t *testing.T, folders []string) *scopeDriver {
	t.Helper()
	d := &scopeDriver{}
	m := New(theme.NewStyles(theme.Miami1984()), workspace.Workspace{Folders: folders}, t.TempDir(), false)
	m.startSearchFn = func(_ context.Context, _ int, args []string) tea.Cmd {
		d.lastArgs = args
		d.runs++
		return nil
	}
	m.saveFn = func(_ string, _ workspace.Workspace) error {
		d.saves++
		return nil
	}
	d.m = m
	d.step(tea.WindowSizeMsg{Width: 120, Height: 40})
	return d
}

func (d *scopeDriver) step(msg tea.Msg) {
	mm, cmd := d.m.Update(msg)
	d.m = mm.(Model)
	// Drain the returned Cmd so spy seams (saveFn via saveNow) fire synchronously.
	for cmd != nil {
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				if c != nil {
					c()
				}
			}
			cmd = nil
			continue
		}
		mm, cmd = d.m.Update(msg)
		d.m = mm.(Model)
	}
}

// fireSearchDebounce delivers the live searchDebounceMsg for the current searchToken,
// simulating the ~250ms idle tick D-27 arms on a scope change. The debounced run flows
// through afterControlChange → launchSearch, so the captured argv reflects the post-
// change scope exactly as an Enter would (T-05-27).
func (d *scopeDriver) fireSearchDebounce() {
	d.step(searchDebounceMsg{token: d.m.searchToken})
}

// argvHasPath reports whether the captured argv contains the given path operand.
func argvHasPath(args []string, p string) bool {
	for _, a := range args {
		if a == p {
			return true
		}
	}
	return false
}

// seedTwoFolders makes two real temp dirs (so AddCurrent/RemoveSelected validate)
// and returns their absolute paths.
func seedTwoFolders(t *testing.T) (string, string) {
	t.Helper()
	a := t.TempDir()
	b := t.TempDir()
	return a, b
}

// TestModalDeleteConfirmFlow (D-20 REDESIGNED): on a folder row, `d` starts a y/n
// confirm and removes NOTHING until `y`; `y` removes the selected folder AND reseeds
// m.paths AND fires an immediate save. On the add row, `d` types literally and never
// deletes — the destructive path can never fire mid-type (T-05-13-DEL).
func TestModalDeleteConfirmFlow(t *testing.T) {
	a, b := seedTwoFolders(t)
	d := newScopeDriver(t, []string{a, b})

	// Open the folders modal (Ctrl+F, focus-independent per D-29). The cursor opens
	// on the first FOLDER row.
	d.m.focus = FocusResults
	d.step(tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl})
	if d.m.modal != modalFolders {
		t.Fatalf("Ctrl+F should open the folders modal; got modal=%v", d.m.modal)
	}
	if d.m.foldersModal.AddRowSelected() {
		t.Fatalf("the modal must open on a FOLDER row, not the add row (D-20)")
	}

	before := len(d.m.foldersModal.FolderPaths())

	// `d` on a folder row STARTS the confirm — no removal yet.
	d.step(tea.KeyPressMsg{Code: 'd', Text: "d"})
	if !d.m.foldersModal.ConfirmingDelete() {
		t.Fatalf("`d` on a folder row must start the delete confirm (D-20)")
	}
	if got := len(d.m.foldersModal.FolderPaths()); got != before {
		t.Fatalf("the folder must remain until `y`: %d→%d (D-20)", before, got)
	}

	// `y` confirms — removes + reseeds m.paths + fires the immediate save.
	savesBefore := d.saves
	d.step(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if got := len(d.m.foldersModal.FolderPaths()); got != before-1 {
		t.Fatalf("`y` should remove a folder: %d→%d (D-20)", before, got)
	}
	if len(d.m.paths) != before-1 {
		t.Fatalf("m.paths must be reseeded after a remove: len=%d, want %d (D-20)", len(d.m.paths), before-1)
	}
	if d.saves <= savesBefore {
		t.Fatalf("removing a folder must fire an immediate save (D-11): saves %d→%d", savesBefore, d.saves)
	}

	// Navigate to the add row (down past the surviving folder) and confirm `d` types,
	// never deletes (T-05-13-DEL).
	for !d.m.foldersModal.AddRowSelected() {
		d.step(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	cntBefore := len(d.m.foldersModal.FolderPaths())
	d.step(tea.KeyPressMsg{Code: 'd', Text: "d"})
	if d.m.foldersModal.ConfirmingDelete() {
		t.Fatalf("`d` on the add row must NOT start a delete confirm (D-20)")
	}
	if got := len(d.m.foldersModal.FolderPaths()); got != cntBefore {
		t.Fatalf("`d` on the add row must type, not delete: %d→%d (D-20)", cntBefore, got)
	}
	if v := d.m.foldersModal.AddInputValue(); v == "" {
		t.Fatalf("`d` on the add row should type into the add field; add value is empty (D-20)")
	}
}

// TestScopeCycleReRuns (D-21 amended): with a non-empty query and ≥2 folders, sub-focus
// the scope selector and press the cycle key — the captured BuildArgs always contains
// EXACTLY ONE folder path (never both, never empty — there is no "All folders"). Cycling
// walks a → b → a. With an EMPTY query, cycling the scope launches NO search.
func TestScopeCycleReRuns(t *testing.T) {
	a, b := seedTwoFolders(t)
	d := newScopeDriver(t, []string{a, b})

	// A query is present and the scope selector is sub-focused. The default scope is the
	// FIRST folder (a) — there is no All-folders state (D-21 amended).
	d.m.focus = FocusSearchBar
	d.m.searchbar.SetQuery("foo")
	d.m.searchbar.SetSubFocusForTest(panes.SubFolderScope)
	if got := d.m.searchbar.ScopePath(); got != a {
		t.Fatalf("default scope must be the first folder %q: ScopePath=%q (D-21)", a, got)
	}

	// Cycle once → second folder (b). D-27: the scope change ARMS the debounced re-run —
	// fire the tick, then the search re-runs scoped to ONLY b.
	d.step(scopeCycleKey())
	d.fireSearchDebounce()
	if !argvHasPath(d.lastArgs, b) || argvHasPath(d.lastArgs, a) {
		t.Fatalf("after scoping to folder b, argv should contain only %q: %v (D-21)", b, d.lastArgs)
	}

	// Cycle → wraps back to first folder (a): argv contains only a (never both, never empty).
	d.step(scopeCycleKey())
	d.fireSearchDebounce()
	if !argvHasPath(d.lastArgs, a) || argvHasPath(d.lastArgs, b) {
		t.Fatalf("after wrapping back to folder a, argv should contain only %q: %v (D-21)", a, d.lastArgs)
	}

	// With an EMPTY query, cycling the scope + firing the debounce launches NO search
	// (afterControlChange short-circuits on the empty query — T-05-28).
	d.m.searchbar.SetQuery("")
	runsBefore := d.runs
	d.step(scopeCycleKey())
	d.fireSearchDebounce()
	if d.runs != runsBefore {
		t.Fatalf("cycling scope with an empty query must NOT launch a search: runs %d→%d (D-21)", runsBefore, d.runs)
	}
}

// TestScopeRespectsInputFocus (D-15): while the query field (a text input) is
// sub-focused, the scope-cycle key is literal text — it does NOT cycle the scope.
// Only when SubFolderScope is the sub-focus does the key cycle the scope.
func TestScopeRespectsInputFocus(t *testing.T) {
	a, b := seedTwoFolders(t)
	d := newScopeDriver(t, []string{a, b})

	d.m.focus = FocusSearchBar
	d.m.searchbar.SetSubFocusForTest(panes.SubQuery)

	// Pressing the cycle key while the query is focused must NOT change the scope: the
	// scope stays on the first folder (the default, D-21 amended — there is no All state).
	d.step(scopeCycleKey())
	if got := d.m.searchbar.ScopePath(); got != a {
		t.Fatalf("scope-cycle key while the query is focused must NOT cycle scope: ScopePath=%q want %q (D-15)", got, a)
	}

	// Once the scope selector is sub-focused, the same key cycles scope to the next folder.
	d.m.searchbar.SetSubFocusForTest(panes.SubFolderScope)
	d.step(scopeCycleKey())
	if got := d.m.searchbar.ScopePath(); got != b {
		t.Fatalf("scope-cycle key while the selector is focused must cycle scope to %q: ScopePath=%q (D-21)", b, got)
	}
}

// TestScopeRestoredAndPersisted (D-21): a Model built from a Workspace with
// LastSearch.Scope=="<folder b>" restores the searchbar scope to that folder; cycling
// to folder a then snapshotting persists Scope=="<folder a>" through snapshotWorkspace.
func TestScopeRestoredAndPersisted(t *testing.T) {
	a, b := seedTwoFolders(t)
	m := New(theme.NewStyles(theme.Miami1984()),
		workspace.Workspace{Folders: []string{a, b}, LastSearch: workspace.LastSearch{Scope: b}},
		t.TempDir(), false)

	// Restored: the searchbar scope re-selects the remembered folder b (NOT the default a).
	if got := m.searchbar.ScopePath(); got != b {
		t.Fatalf("New must restore the remembered scope %q: ScopePath=%q (D-21)", b, got)
	}

	// Cycle to folder a, then snapshot — the persisted scope reflects the new selection.
	m.searchbar.CycleScope() // b → a (wraps among the two folders)
	if got := m.searchbar.ScopePath(); got != a {
		t.Fatalf("precondition: cycling from b must reach a: ScopePath=%q", got)
	}
	if got := m.snapshotWorkspace().LastSearch.Scope; got != a {
		t.Fatalf("snapshotWorkspace must persist the selected scope %q: got %q (D-21 PERS-02)", a, got)
	}
}

// TestScopeSeededOnFolderChange (D-21): after a folder is added or removed via the
// modal, the searchbar's scope options are reseeded from FolderPaths() so the
// selector lists the current folders (a freshly added path becomes selectable).
func TestScopeSeededOnFolderChange(t *testing.T) {
	a, _ := seedTwoFolders(t)
	d := newScopeDriver(t, []string{a})

	// A second real folder to add via the modal.
	newDir := filepath.Join(t.TempDir(), "added")
	if err := os.Mkdir(newDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	// Open the modal and add newDir via the add row (D-20 REDESIGNED): navigate to the
	// add row, stage the path, then Enter. Ctrl+F per D-29.
	d.m.focus = FocusResults
	d.step(tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl})
	for !d.m.foldersModal.AddRowSelected() {
		d.step(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	d.m.foldersModal.SetAddInputForTest(newDir)
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter})

	// The selector's options should now include newDir: cycling reaches it.
	if !scopeReaches(d.m.searchbar, newDir) {
		t.Fatalf("after adding a folder, the scope selector should list it (D-21)")
	}

	// Remove a folder (folder-row → d → y confirm) and confirm the options reseed (the
	// removed path is no longer reachable). SelectRow(0) puts the cursor on the first folder.
	d.m.foldersModal.SelectRow(0)
	removed := d.m.foldersModal.FolderPaths()[d.m.foldersModal.SelectedIndexForTest()]
	d.step(tea.KeyPressMsg{Code: 'd', Text: "d"})
	d.step(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if scopeReaches(d.m.searchbar, removed) {
		t.Fatalf("after removing a folder, the scope selector must NOT list it (D-21)")
	}
}

// scopeReaches reports whether cycling the scope selector reaches a path with the
// given absolute value (matched by base name, the selector's label form).
func scopeReaches(b panes.SearchBar, absPath string) bool {
	want := filepath.Base(absPath)
	// Cycle a bounded number of times; the selector wraps, so one full loop suffices.
	for i := 0; i < 16; i++ {
		if b.ScopeLabel() == want {
			return true
		}
		b.CycleScope()
	}
	return false
}

// scopeCycleKey returns the keypress bound to the scope-cycle action (space).
func scopeCycleKey() tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
}

// TestEnterOnScopeOpensFoldersModal: with the SCOPE selector sub-focused, Enter
// opens the manage-folders modal (the scope row is the folder affordance) and
// does NOT launch a search. From any other sub-focus (the query field) Enter
// still runs the search and never opens the modal.
func TestEnterOnScopeOpensFoldersModal(t *testing.T) {
	a, b := seedTwoFolders(t)
	d := newScopeDriver(t, []string{a, b})
	d.m.focus = FocusSearchBar
	d.m.searchbar.SetQuery("foo")

	// Enter from the QUERY sub-focus: runs the search, no modal.
	d.m.searchbar.SetSubFocusForTest(panes.SubQuery)
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter})
	if d.m.modal != modalNone {
		t.Fatalf("Enter on the query field must not open the folders modal")
	}
	if d.runs != 1 {
		t.Fatalf("Enter on the query field must run the search: runs=%d", d.runs)
	}

	// Enter from the SCOPE sub-focus: opens the folders modal, launches nothing.
	d.m.searchbar.SetSubFocusForTest(panes.SubFolderScope)
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter})
	if d.m.modal != modalFolders {
		t.Fatalf("Enter on the scope selector must open the folders modal; got modal=%v", d.m.modal)
	}
	if d.runs != 1 {
		t.Fatalf("Enter on the scope selector must NOT launch a search: runs=%d", d.runs)
	}

	// The modal owns input from here (the existing capture FSM): esc closes it.
	d.step(tea.KeyPressMsg{Code: tea.KeyEscape})
	if d.m.modal != modalNone {
		t.Fatalf("esc must close the folders modal opened from the scope row")
	}
}

// ensure search import used even if a future edit drops a direct reference.
var _ = search.ResultCap
