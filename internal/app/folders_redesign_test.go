package app

import (
	"os"
	"path/filepath"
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
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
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

// TestModalTabDoesNotMoveSelection (D-20 AMENDED 2026-06-28): inside the folders
// modal, Tab is NO LONGER a row-navigation key — only the arrow keys move the
// selection. Tab on a folder row leaves the cursor where it is (it does not advance
// to the next folder the way `down` does). This is scoped to the MODAL only and must
// not affect the global Tab sub-focus model (D-31).
func TestModalTabDoesNotMoveSelection(t *testing.T) {
	m := foldersModalDriver(t, t.TempDir())
	// Cursor on folder 0 on open.
	if got := m.foldersModal.SelectedIndexForTest(); got != 0 {
		t.Fatalf("setup: expected cursor on folder 0, got %d", got)
	}

	m = stepKey(m, namedKey("tab"))
	if got := m.foldersModal.SelectedIndexForTest(); got != 0 {
		t.Fatalf("Tab must NOT move the modal selection (arrows only); cursor 0→%d (D-20 AMENDED)", got)
	}
	if m.foldersModal.AddRowSelected() {
		t.Fatalf("Tab on folder 0 must not jump to the add row")
	}

	// Arrows still move it.
	m = stepKey(m, namedKey("down"))
	if got := m.foldersModal.SelectedIndexForTest(); got != 1 {
		t.Fatalf("arrow down must move selection 0→1; got %d", got)
	}
}

// TestModalTabAcceptsSuggestionOnAddRow (D-20 AMENDED 2026-06-28): with the add row
// selected, Tab must REACH the add input so the built-in directory-suggestion
// completion accepts the candidate path — and it must NOT move the selection off the
// add row.
func TestModalTabAcceptsSuggestionOnAddRow(t *testing.T) {
	parent := t.TempDir()
	child := filepath.Join(parent, "alphabet")
	if err := os.Mkdir(child, 0o755); err != nil {
		t.Fatalf("seed dir: %v", err)
	}
	m := foldersModalDriver(t, parent)

	// Navigate to the add row (folder0 → folder1 → add row).
	m = stepKey(m, namedKey("down"))
	m = stepKey(m, namedKey("down"))
	if !m.foldersModal.AddRowSelected() {
		t.Fatalf("two downs should select the add row")
	}

	// Type a prefix of the child path so a suggestion matches.
	prefix := filepath.Join(parent, "alph")
	for _, r := range prefix {
		m = stepKey(m, keyPress(r))
	}
	if got := m.foldersModal.AddInputValue(); got != prefix {
		t.Fatalf("setup: add input = %q, want %q", got, prefix)
	}

	// Tab accepts the suggestion — the value grows to the full candidate path — and
	// the cursor stays on the add row (Tab no longer cycles the list).
	m = stepKey(m, namedKey("tab"))
	if got := m.foldersModal.AddInputValue(); got != child {
		t.Fatalf("Tab on the add row must accept the suggestion: got %q, want %q (D-20 AMENDED)", got, child)
	}
	if !m.foldersModal.AddRowSelected() {
		t.Fatalf("Tab on the add row must NOT move the selection off the add row (D-20 AMENDED)")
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
