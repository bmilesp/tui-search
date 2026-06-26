package panes

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/workspace"
)

// modalWithFolders builds a test modal seeded with two folders so removal is
// observable. The input is focused by default (matching the open behavior).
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

// TestInputFocusedTypesD (D-20): with the modal newly opened (input focused by
// default), feeding `d`/`x` through the modal's key path leaves the folder list
// unchanged AND the character lands in the add input — no folder is removed.
func TestInputFocusedTypesD(t *testing.T) {
	m := modalWithFolders()
	if m.FocusedList() {
		t.Fatalf("a freshly opened modal must focus the INPUT, not the list (D-20)")
	}
	before := len(m.FolderPaths())

	// `d` and `x` forward to the add input as literal text (the app router only
	// treats them as the remove command when the list is focused).
	m.Update(keyPress('d'))
	m.Update(keyPress('x'))

	if got := len(m.FolderPaths()); got != before {
		t.Fatalf("typing d/x into the focused input removed a folder: %d→%d (D-20)", before, got)
	}
	if v := m.AddInputValue(); !strings.Contains(v, "d") || !strings.Contains(v, "x") {
		t.Fatalf("add input = %q, want it to contain the literal d and x (D-20)", v)
	}
}

// TestListFocusedDeletes (D-20): after ToggleFocus() moves focus to the list, the
// app router calls RemoveSelected for d/delete/x — assert RemoveSelected drops the
// selected folder while the list is focused.
func TestListFocusedDeletes(t *testing.T) {
	m := modalWithFolders()
	m.ToggleFocus() // input → list
	if !m.FocusedList() {
		t.Fatalf("ToggleFocus() should move focus to the list (D-20)")
	}
	removed := m.FolderPaths()[m.SelectedIndexForTest()]
	if !m.RemoveSelected() {
		t.Fatalf("RemoveSelected should remove the selected folder while the list is focused")
	}
	for _, p := range m.FolderPaths() {
		if p == removed {
			t.Fatalf("removed folder %q is still present after RemoveSelected (D-20)", removed)
		}
	}
	if got := len(m.FolderPaths()); got != 1 {
		t.Fatalf("folder count = %d, want 1 after one removal", got)
	}
}

// TestTabTogglesFocus (D-20): FocusedList() is false on open; ToggleFocus() flips
// it true, then back to false; arrows move the cursor only when the list is focused.
func TestTabTogglesFocus(t *testing.T) {
	m := modalWithFolders()
	if m.FocusedList() {
		t.Fatalf("FocusedList() must be false on open (input focused)")
	}
	m.ToggleFocus()
	if !m.FocusedList() {
		t.Fatalf("ToggleFocus() once should flip FocusedList() to true")
	}
	m.ToggleFocus()
	if m.FocusedList() {
		t.Fatalf("ToggleFocus() again should flip FocusedList() back to false")
	}

	// With the list focused, MoveDown advances the cursor.
	m.ToggleFocus() // → list
	startIdx := m.SelectedIndexForTest()
	m.MoveDown()
	if m.SelectedIndexForTest() == startIdx {
		t.Fatalf("MoveDown should advance the cursor when the list is focused: %d unchanged", startIdx)
	}
}
