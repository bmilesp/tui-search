package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	udiff "github.com/aymanbagabas/go-udiff"
	"github.com/charmbracelet/x/ansi"

	"tui-search/internal/preview"
	"tui-search/internal/replace"
	"tui-search/internal/search"
	"tui-search/internal/theme"
	"tui-search/internal/workspace"
)

// Wave 12 (plan 05-12 Task 2) app-level RED tests for the D-30 replaced-preview seam in
// selectAndLoad: when the replace field is NON-EMPTY and a derive exists for the selected
// path, selectAndLoad emits preview.ReplaceLoadCmd (the in-memory would-be result); with an
// EMPTY replacement it emits the original-file LoadCmd (D-10 unchanged). These use a REAL
// temp file because preview.ReplaceLoadCmd/LoadCmd read via os.ReadFile (not the app's
// readFileFn derive seam).

// newPreviewModel builds a Model with no-op search/save seams sized to a window.
func newPreviewModel(t *testing.T) Model {
	t.Helper()
	m := New(theme.NewStyles(theme.Miami1984()), workspace.Workspace{Folders: []string{"."}}, t.TempDir(), false)
	m.startSearchFn = func(_ context.Context, _ int, _ []string) tea.Cmd { return nil }
	m.saveFn = func(_ string, _ workspace.Workspace) error { return nil }
	mm, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return mm.(Model)
}

// previewContent runs selectAndLoad's emitted Cmd to a PreviewLoadedMsg and returns the
// ANSI-stripped joined Lines.
func previewContent(t *testing.T, cmd tea.Cmd) string {
	t.Helper()
	if cmd == nil {
		t.Fatalf("selectAndLoad must emit a load Cmd")
	}
	msg := cmd()
	loaded, ok := msg.(preview.PreviewLoadedMsg)
	if !ok {
		t.Fatalf("expected PreviewLoadedMsg, got %T (%+v)", msg, msg)
	}
	return strings.Join(loaded.Lines, "\n")
}

// stripANSI removes ANSI escape sequences so content assertions ignore Chroma SGR.
func stripANSI(s string) string { return ansi.Strip(s) }

// TestSelectAndLoadShowsReplacedPreview (D-30): with a non-empty replacement and a derive
// for the selected file, selectAndLoad emits a load whose Lines contain the replacement
// text (the preview followed the diff).
func TestSelectAndLoadShowsReplacedPreview(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.go")
	if err := os.WriteFile(p, []byte("foo bar baz\n"), 0o600); err != nil {
		t.Fatalf("write temp: %v", err)
	}
	m := newPreviewModel(t)
	m.searchbar.SetReplacement("QUX")
	m.latestEdits = []replace.FileEdits{{
		Path:  p,
		Edits: []udiff.Edit{{Start: 4, End: 7, New: "QUX"}},
		Hash:  replace.Hash([]byte("foo bar baz\n")),
	}}
	sel := search.Match{Path: p, LineNumber: 1, Submatches: []search.ByteRange{{Start: 4, End: 7}}}

	_, cmd := m.selectAndLoad(sel)
	content := stripANSI(previewContent(t, cmd))
	if !strings.Contains(content, "QUX") {
		t.Fatalf("a non-empty replacement must preview the REPLACED text %q; content=%q", "QUX", content)
	}
	if strings.Contains(content, "bar") {
		t.Fatalf("the replaced preview must NOT show the original token %q; content=%q", "bar", content)
	}
}

// TestSelectAndLoadEmptyReplacementShowsOriginal (D-30 empty path == D-10): with an EMPTY
// replacement, selectAndLoad emits the ORIGINAL-file load (Lines contain the original
// matched text, not a replacement).
func TestSelectAndLoadEmptyReplacementShowsOriginal(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "b.go")
	if err := os.WriteFile(p, []byte("foo bar baz\n"), 0o600); err != nil {
		t.Fatalf("write temp: %v", err)
	}
	m := newPreviewModel(t)
	m.searchbar.SetReplacement("") // empty replacement
	// Even if a stale derive exists, an empty replacement must show the original.
	m.latestEdits = []replace.FileEdits{{
		Path:  p,
		Edits: []udiff.Edit{{Start: 4, End: 7, New: "QUX"}},
		Hash:  replace.Hash([]byte("foo bar baz\n")),
	}}
	sel := search.Match{Path: p, LineNumber: 1, Submatches: []search.ByteRange{{Start: 4, End: 7}}}

	_, cmd := m.selectAndLoad(sel)
	content := stripANSI(previewContent(t, cmd))
	if !strings.Contains(content, "bar") {
		t.Fatalf("an empty replacement must preview the ORIGINAL text %q; content=%q", "bar", content)
	}
	if strings.Contains(content, "QUX") {
		t.Fatalf("an empty replacement must NOT paint a replacement; content=%q", content)
	}
}
