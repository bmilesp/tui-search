package panes

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/workspace"
)

// modalWithFolders builds a test modal seeded with two folders so removal and
// the add-row selection model are observable. On open the cursor sits on the
// FIRST folder row (a folder row, not the add row) per the D-20 redesign.
func modalWithFolders() FoldersModal {
	m := newTestModal()
	m.SetFolders([]workspace.FolderState{
		{Path: "/tmp/alpha"},
		{Path: "/tmp/beta"},
	})
	return m
}

// keyPress builds a single-rune KeyPressMsg the way the app routes one to the
// modal — Code + Text so a textinput inserts the literal character.
func keyPress(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

// TestNPlusOneRows (D-20 redesign): a modal with N folders has N+1 selectable
// positions; the final position (index N) is the "+ add new folder" row, where
// AddRowSelected() reports true. The first N positions are folder rows.
func TestNPlusOneRows(t *testing.T) {
	m := modalWithFolders() // 2 folders → 3 selectable rows (indices 0,1,2)

	if m.AddRowSelected() {
		t.Fatalf("on open the cursor must be on a folder row, not the add row (D-20)")
	}
	// Move down to the add row: folder 0 → folder 1 → add row (index 2).
	m.MoveDown()
	if m.AddRowSelected() {
		t.Fatalf("after one MoveDown the cursor should be on folder 1, not the add row")
	}
	m.MoveDown()
	if !m.AddRowSelected() {
		t.Fatalf("after two MoveDowns from folder 0 the cursor should be on the add row (index N) (D-20)")
	}
	// One more wraps back to folder 0.
	m.MoveDown()
	if m.AddRowSelected() {
		t.Fatalf("MoveDown off the add row should wrap to folder 0, not stay on the add row")
	}
}

// TestBeginDeleteRequiresConfirm (D-20 redesign): BeginDelete on a folder row
// sets ConfirmingDelete() true and does NOT change FolderPaths() until
// ConfirmDelete() is called; ConfirmDelete then removes the selected folder.
func TestBeginDeleteRequiresConfirm(t *testing.T) {
	m := modalWithFolders()
	before := len(m.FolderPaths())

	m.BeginDelete()
	if !m.ConfirmingDelete() {
		t.Fatalf("BeginDelete on a folder row must set ConfirmingDelete() (D-20)")
	}
	if got := len(m.FolderPaths()); got != before {
		t.Fatalf("BeginDelete must NOT remove a folder before confirm: %d→%d (D-20)", before, got)
	}

	if !m.ConfirmDelete() {
		t.Fatalf("ConfirmDelete should report a folder was removed")
	}
	if m.ConfirmingDelete() {
		t.Fatalf("ConfirmDelete must clear the pending-delete state")
	}
	if got := len(m.FolderPaths()); got != before-1 {
		t.Fatalf("ConfirmDelete should remove exactly one folder: %d→%d", before, got)
	}
}

// TestCancelDeleteKeepsFolder (D-20 redesign): CancelDelete clears the pending
// state without removing the folder.
func TestCancelDeleteKeepsFolder(t *testing.T) {
	m := modalWithFolders()
	before := len(m.FolderPaths())

	m.BeginDelete()
	m.CancelDelete()
	if m.ConfirmingDelete() {
		t.Fatalf("CancelDelete must clear ConfirmingDelete()")
	}
	if got := len(m.FolderPaths()); got != before {
		t.Fatalf("CancelDelete must NOT remove a folder: %d→%d (D-20)", before, got)
	}
}

// TestBeginDeleteOnAddRowIsNoOp (D-20 redesign): BeginDelete while the add row
// is selected must NOT start a confirm — the add row has no folder to delete.
func TestBeginDeleteOnAddRowIsNoOp(t *testing.T) {
	m := modalWithFolders()
	m.SelectRow(2) // the add row (index N == len(folders))
	if !m.AddRowSelected() {
		t.Fatalf("SelectRow(N) should select the add row")
	}
	m.BeginDelete()
	if m.ConfirmingDelete() {
		t.Fatalf("BeginDelete on the add row must be a no-op (no folder to delete) (D-20)")
	}
}

// TestTypingOnAddRowNeverDeletes (D-20 redesign / T-05-13-DEL): while the add
// row is selected, feeding `d`/`x` through Update inserts literal text into the
// add input and removes NO folder.
func TestTypingOnAddRowNeverDeletes(t *testing.T) {
	m := modalWithFolders()
	m.SelectRow(2) // the add row
	before := len(m.FolderPaths())

	m.Update(keyPress('d'))
	m.Update(keyPress('x'))

	if got := len(m.FolderPaths()); got != before {
		t.Fatalf("typing d/x on the add row removed a folder: %d→%d (D-20)", before, got)
	}
	if v := m.AddInputValue(); !strings.Contains(v, "d") || !strings.Contains(v, "x") {
		t.Fatalf("add input = %q, want it to contain the literal d and x (D-20)", v)
	}
}

// TestSelectRowClamps (D-20 redesign): SelectRow clamps an out-of-range index
// into [0, len(folders)].
func TestSelectRowClamps(t *testing.T) {
	m := modalWithFolders() // valid indices 0..2

	m.SelectRow(-5)
	if m.SelectedIndexForTest() != 0 {
		t.Fatalf("SelectRow(-5) should clamp to 0; got %d", m.SelectedIndexForTest())
	}
	m.SelectRow(99)
	if m.SelectedIndexForTest() != 2 {
		t.Fatalf("SelectRow(99) should clamp to the add row index N=2; got %d", m.SelectedIndexForTest())
	}
}

// TestAddRowCapturesText (D-20 redesign): only the add row captures printable
// keys. With the add row selected the add input is focused; on a folder row it
// is blurred (no text capture).
func TestAddRowCapturesText(t *testing.T) {
	m := modalWithFolders()

	m.SelectRow(0) // a folder row
	if m.AddInputFocusedForTest() {
		t.Fatalf("a folder row must NOT focus the add input (no text capture) (D-20)")
	}
	m.SelectRow(2) // the add row
	if !m.AddInputFocusedForTest() {
		t.Fatalf("the add row must focus the add input so it captures text (D-20)")
	}
}

// TestRedesignViewContents (D-20 redesign): the View renders the title, each
// folder row, and the "+ add new folder" row.
func TestRedesignViewContents(t *testing.T) {
	m := modalWithFolders()
	out := m.View()
	if !strings.Contains(out, "Workspace Folders") {
		t.Fatalf("View missing the title:\n%s", out)
	}
	if !strings.Contains(out, "add new folder") {
		t.Fatalf("View missing the '+ add new folder' row:\n%s", out)
	}
}

// TestConfirmLineRendered (D-20 redesign): while ConfirmingDelete() the View
// shows the inline delete-confirm line naming the folder.
func TestConfirmLineRendered(t *testing.T) {
	m := modalWithFolders()
	m.SelectRow(0)
	m.BeginDelete()
	out := m.View()
	if !strings.Contains(out, "delete") || !strings.Contains(out, "/tmp/alpha") {
		t.Fatalf("View while confirming must show 'delete <path>? (y/n)' for /tmp/alpha:\n%s", out)
	}
}
