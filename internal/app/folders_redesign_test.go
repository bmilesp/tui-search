package app

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/workspace"
)

// foldersModalDriver builds a routing model with the folders modal OPEN and two
// folders seeded, so the redesigned unified-list routing (add row / folder-row
// del→y/n confirm) is observable through the root Model's Update.
func foldersModalDriver(t *testing.T, dir string) Model {
	t.Helper()
	m := newRoutingModel(t)
	m.foldersModal.SetFolders([]workspace.FolderState{
		{Path: "/tmp/alpha"},
		{Path: "/tmp/beta"},
	})
	m.searchbar.SetScopeFolders(m.foldersModal.FolderPaths())
	m.modal = modalFolders
	return m
}

// keyPress builds a single-rune KeyPressMsg (Code + Text) so a textinput inserts
// the literal character — the way the app routes a printable key to the modal.
func keyPress(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

// key builds a named key (e.g. "delete") the way the modal router reads it.
func namedKey(s string) tea.KeyPressMsg {
	switch s {
	case "delete":
		return tea.KeyPressMsg{Code: tea.KeyDelete}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	}
	return tea.KeyPressMsg{Code: rune(s[0]), Text: s}
}

// TestFolderRowDeleteConfirmRemoves (D-20 redesign / T-05-13-DEL): del on a
// folder row starts a confirm; `y` removes the folder AND reseeds the scope
// (the searchbar scope options shrink to the surviving folder).
func TestFolderRowDeleteConfirmRemoves(t *testing.T) {
	m := foldersModalDriver(t, t.TempDir())
	// Cursor is on folder 0 (/tmp/alpha) on open.
	beforeScope := len(m.searchbar.ScopeFoldersForTest())

	m = stepKey(m, namedKey("delete"))
	if !m.foldersModal.ConfirmingDelete() {
		t.Fatalf("del on a folder row must start the delete confirm (D-20)")
	}
	// Still two folders until y.
	if got := len(m.foldersModal.FolderPaths()); got != 2 {
		t.Fatalf("the folder must remain until confirm: got %d, want 2", got)
	}

	m = stepKey(m, keyPress('y'))
	if m.foldersModal.ConfirmingDelete() {
		t.Fatalf("`y` must clear the pending confirm")
	}
	if got := len(m.foldersModal.FolderPaths()); got != 1 {
		t.Fatalf("`y` should remove exactly one folder: got %d, want 1", got)
	}
	// Scope reseeded + re-clamped — the options shrank by one.
	if got := len(m.searchbar.ScopeFoldersForTest()); got != beforeScope-1 {
		t.Fatalf("scope must reseed after remove: options %d→%d (want shrink by 1)", beforeScope, got)
	}
}

// TestFolderRowDeleteCancelKeeps (D-20 redesign): del then `n` cancels — the
// folder stays and the confirm clears.
func TestFolderRowDeleteCancelKeeps(t *testing.T) {
	m := foldersModalDriver(t, t.TempDir())

	m = stepKey(m, namedKey("delete"))
	m = stepKey(m, keyPress('n'))
	if m.foldersModal.ConfirmingDelete() {
		t.Fatalf("`n` must clear the pending confirm")
	}
	if got := len(m.foldersModal.FolderPaths()); got != 2 {
		t.Fatalf("`n` must keep both folders: got %d, want 2", got)
	}
}

// TestFolderRowDeleteEscCancels (D-20 redesign): esc while confirming cancels
// the delete and KEEPS the modal open (does not close it).
func TestFolderRowDeleteEscCancels(t *testing.T) {
	m := foldersModalDriver(t, t.TempDir())

	m = stepKey(m, namedKey("delete"))
	m = stepKey(m, namedKey("esc"))
	if m.foldersModal.ConfirmingDelete() {
		t.Fatalf("esc must clear the pending confirm")
	}
	if m.modal != modalFolders {
		t.Fatalf("esc while confirming must KEEP the modal open, not close it (D-20)")
	}
	if got := len(m.foldersModal.FolderPaths()); got != 2 {
		t.Fatalf("esc-cancel must keep both folders: got %d, want 2", got)
	}
}

// TestEscClosesModalWhenNotConfirming (D-20 redesign): esc with no pending
// confirm closes the modal.
func TestEscClosesModalWhenNotConfirming(t *testing.T) {
	m := foldersModalDriver(t, t.TempDir())
	m = stepKey(m, namedKey("esc"))
	if m.modal != modalNone {
		t.Fatalf("esc with no pending confirm must close the modal; got %v", m.modal)
	}
}

// TestAddRowAddsAndReseedsScope (D-20 redesign / T-05-13-SCOPE): selecting the
// add row, typing a real path, and pressing Enter adds the folder and reseeds
// the scope options (they grow by one).
func TestAddRowAddsAndReseedsScope(t *testing.T) {
	dir := t.TempDir()
	m := foldersModalDriver(t, dir)
	beforeScope := len(m.searchbar.ScopeFoldersForTest())

	// Navigate to the add row: folder0 → folder1 → add row (two downs).
	m = stepKey(m, namedKey("down"))
	m = stepKey(m, namedKey("down"))
	if !m.foldersModal.AddRowSelected() {
		t.Fatalf("two downs from folder 0 should select the add row (D-20)")
	}

	// Stage the path via the add input seam (the redesign keeps the textinput) then Enter.
	m.foldersModal.SetAddInputForTest(dir)
	m = stepKey(m, namedKey("enter"))

	if got := len(m.foldersModal.FolderPaths()); got != 3 {
		t.Fatalf("Enter on the add row should add the folder: got %d, want 3", got)
	}
	if got := len(m.searchbar.ScopeFoldersForTest()); got != beforeScope+1 {
		t.Fatalf("scope must reseed after add: options %d→%d (want grow by 1)", beforeScope, got)
	}
}

// TestAddRowTypingNeverDeletes (D-20 redesign / T-05-13-DEL): with the add row
// selected, feeding `d` through the root Update inserts literal text and removes
// nothing — the destructive delete can NEVER fire mid-type.
func TestAddRowTypingNeverDeletes(t *testing.T) {
	m := foldersModalDriver(t, t.TempDir())
	// To the add row.
	m = stepKey(m, namedKey("down"))
	m = stepKey(m, namedKey("down"))

	before := len(m.foldersModal.FolderPaths())
	m = stepKey(m, keyPress('d'))
	if m.foldersModal.ConfirmingDelete() {
		t.Fatalf("`d` on the add row must NOT start a delete confirm (D-20)")
	}
	if got := len(m.foldersModal.FolderPaths()); got != before {
		t.Fatalf("`d` on the add row removed a folder: %d→%d (D-20)", before, got)
	}
	if v := m.foldersModal.AddInputValue(); v == "" {
		t.Fatalf("`d` on the add row must land as literal text in the add input; got empty")
	}
}
