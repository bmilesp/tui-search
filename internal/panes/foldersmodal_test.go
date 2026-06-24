package panes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tui-search/internal/theme"
	"tui-search/internal/workspace"
)

func newTestModal() FoldersModal {
	return NewFoldersModal(theme.NewStyles(theme.Miami1984()))
}

// TestAddFolderValidation: AddCurrent rejects a non-existent path (inline "path
// not found", not appended), rejects a file ("not a directory", not appended),
// and accepts a real directory (appends the ABSOLUTE path, clears the error) —
// D-03 + T-04-06.
func TestAddFolderValidation(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "afile.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	t.Run("non-existent path is rejected", func(t *testing.T) {
		m := newTestModal()
		m.addInput.SetValue(filepath.Join(dir, "does-not-exist"))
		if m.AddCurrent() {
			t.Fatalf("AddCurrent returned true for a non-existent path")
		}
		if len(m.folders) != 0 {
			t.Fatalf("folders mutated on a rejected add: %v", m.folders)
		}
		if !strings.Contains(m.Err(), "path not found") {
			t.Fatalf("errMsg = %q, want it to contain %q", m.Err(), "path not found")
		}
	})

	t.Run("a file (non-dir) is rejected", func(t *testing.T) {
		m := newTestModal()
		m.addInput.SetValue(file)
		if m.AddCurrent() {
			t.Fatalf("AddCurrent returned true for a file path")
		}
		if len(m.folders) != 0 {
			t.Fatalf("folders mutated on a rejected add: %v", m.folders)
		}
		if !strings.Contains(m.Err(), "not a directory") {
			t.Fatalf("errMsg = %q, want it to contain %q", m.Err(), "not a directory")
		}
	})

	t.Run("a real dir is added as an absolute path", func(t *testing.T) {
		m := newTestModal()
		m.addInput.SetValue(dir)
		if !m.AddCurrent() {
			t.Fatalf("AddCurrent returned false for a real directory")
		}
		if len(m.folders) != 1 {
			t.Fatalf("folders len = %d, want 1", len(m.folders))
		}
		if !filepath.IsAbs(m.folders[0].Path) {
			t.Fatalf("stored path %q is not absolute", m.folders[0].Path)
		}
		if m.Err() != "" {
			t.Fatalf("errMsg = %q, want it cleared after a successful add", m.Err())
		}
	})
}

// TestSuggestionSourceFullPaths: after typing a parent-dir prefix, the textinput
// suggestions are FULL candidate paths (dir+name via filepath.Join), directories
// only — never bare basenames (Pitfall 2).
func TestSuggestionSourceFullPaths(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "alpha")
	if err := os.Mkdir(subDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	// A sibling file with the same prefix must NOT be suggested (dirs only).
	if err := os.WriteFile(filepath.Join(dir, "apple.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	m := newTestModal()
	// Type "<dir>/a" — should suggest the FULL path of the "alpha" subdir.
	m.addInput.SetValue(filepath.Join(dir, "a"))
	refreshSuggestions(&m.addInput)

	sugg := m.addInput.AvailableSuggestions()
	if len(sugg) != 1 {
		t.Fatalf("suggestions = %v, want exactly 1 (the alpha dir)", sugg)
	}
	want := filepath.Join(dir, "alpha")
	if sugg[0] != want {
		t.Fatalf("suggestion = %q, want the FULL path %q (not a bare basename)", sugg[0], want)
	}
}

// TestModalViewContents: the View renders the Title-Case title, a " (missing)"
// suffix on a missing row, and the empty-list copy when there are no folders.
func TestModalViewContents(t *testing.T) {
	t.Run("title + missing suffix", func(t *testing.T) {
		m := newTestModal()
		m.SetFolders([]workspace.FolderState{
			{Path: "/tmp/present", Missing: false},
			{Path: "/tmp/gone", Missing: true},
		})
		out := m.View()
		if !strings.Contains(out, "Workspace Folders") {
			t.Fatalf("View missing the title %q:\n%s", "Workspace Folders", out)
		}
		if !strings.Contains(out, "(missing)") {
			t.Fatalf("View missing the %q suffix on a missing row:\n%s", " (missing)", out)
		}
	})

	t.Run("empty-list copy", func(t *testing.T) {
		m := newTestModal()
		out := m.View()
		if !strings.Contains(out, "no folders yet") {
			t.Fatalf("View missing the empty-list copy:\n%s", out)
		}
	})
}
