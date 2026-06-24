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

// TestAddFolderRejectsDuplicate (CR-02): adding the same folder twice is
// rejected on the second add (no append, "already added" error). A relative
// spelling of an already-added absolute path is recognized as the same folder,
// since both resolve to the same absolute path.
func TestAddFolderRejectsDuplicate(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "proj")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	m := newTestModal()
	m.addInput.SetValue(sub)
	if !m.AddCurrent() {
		t.Fatalf("first AddCurrent returned false for a real directory")
	}
	if len(m.folders) != 1 {
		t.Fatalf("after first add folders len = %d, want 1", len(m.folders))
	}

	// Second add of the exact same path is rejected.
	m.addInput.SetValue(sub)
	if m.AddCurrent() {
		t.Fatalf("second AddCurrent returned true for an already-added path (CR-02)")
	}
	if len(m.folders) != 1 {
		t.Fatalf("duplicate add mutated folders: len = %d, want 1 (CR-02)", len(m.folders))
	}
	if !strings.Contains(m.Err(), "already added") {
		t.Fatalf("errMsg = %q, want it to contain %q (CR-02)", m.Err(), "already added")
	}
}

// TestAddFolderRelativeMatchesAbsolute (CR-02/WR-04): a relative spelling of an
// already-stored absolute path is recognized as a duplicate, because AddCurrent
// absolutizes BEFORE comparing/storing. This also pins the WR-04 invariant that
// the validated entity equals the persisted entity (the stored path is always
// absolute regardless of how it was typed).
func TestAddFolderRelativeMatchesAbsolute(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "rel")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	// Run from a CWD where "rel" resolves to <dir>/rel.
	t.Chdir(dir)

	m := newTestModal()
	// Add via the relative spelling — stored as absolute (WR-04).
	m.addInput.SetValue("rel")
	if !m.AddCurrent() {
		t.Fatalf("AddCurrent returned false for a real relative dir")
	}
	if !filepath.IsAbs(m.folders[0].Path) {
		t.Fatalf("stored path %q is not absolute (WR-04)", m.folders[0].Path)
	}
	if m.folders[0].Path != sub {
		t.Fatalf("stored path = %q, want the absolutized %q (WR-04)", m.folders[0].Path, sub)
	}

	// Adding the same folder via its absolute spelling is rejected as a dup.
	m.addInput.SetValue(sub)
	if m.AddCurrent() {
		t.Fatalf("absolute spelling of an already-added relative path was accepted (CR-02)")
	}
	if len(m.folders) != 1 {
		t.Fatalf("duplicate (rel vs abs) add mutated folders: len = %d, want 1 (CR-02)", len(m.folders))
	}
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
