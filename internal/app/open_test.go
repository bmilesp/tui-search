package app

import (
	"sync"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

// openSpy records each path the injected openFileFn seam is called with so the
// ctrl+o open path is asserted with NO real OS process launched (T-05-13-OPEN).
type openSpy struct {
	mu    sync.Mutex
	paths []string
}

func (s *openSpy) fn(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.paths = append(s.paths, path)
	return nil
}

func (s *openSpy) calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.paths))
	copy(out, s.paths)
	return out
}

// newOpenModel builds a routing model with a selected results row and the openFileFn
// seam wired to a spy. It returns the model and the spy.
func newOpenModel(t *testing.T) (Model, *openSpy) {
	t.Helper()
	m := newRoutingModel(t)
	spy := &openSpy{}
	m.openFileFn = spy.fn
	return m, spy
}

// selectRow seeds one match and selects it (mirrors a results-Enter open) so
// m.hasSelected is true and m.selected.Path is set.
func selectRow(t *testing.T, m Model, path string) Model {
	t.Helper()
	seedOneMatch(&m, path, "alpha")
	m.focus = FocusResults
	m.results.MoveDown() // onto the match row (0 is the file header)
	sel, ok := m.results.SelectedMatch()
	if !ok {
		t.Fatalf("precondition: a match row should be selectable after seedOneMatch")
	}
	mm, _ := m.selectAndLoad(sel)
	return mm.(Model)
}

// drainOpenCmd runs the returned Cmd (and any nested batch) so the off-loop open
// closure fires the spy synchronously.
func drainOpenCmd(cmd tea.Cmd) {
	for cmd != nil {
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				if c != nil {
					c()
				}
			}
			return
		}
		return
	}
}

// TestCtrlOOpensSelected (D-33): with a results row selected, ctrl+o calls the
// openFileFn spy exactly once with the selected file's Path — for BOTH the clean
// chord and the text-bearing chord (the base letter in Text), via isCtrlChord.
func TestCtrlOOpensSelected(t *testing.T) {
	cases := []struct {
		name string
		key  tea.KeyPressMsg
	}{
		{"clean chord", tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl}},
		{"text-bearing chord", tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl, Text: "o"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, spy := newOpenModel(t)
			m = selectRow(t, m, "/x/a.go")

			_, cmd := m.Update(tc.key)
			drainOpenCmd(cmd)

			calls := spy.calls()
			if len(calls) != 1 {
				t.Fatalf("ctrl+o (%s) should call the opener exactly once; got %d calls", tc.name, len(calls))
			}
			if calls[0] != "/x/a.go" {
				t.Fatalf("ctrl+o should open the selected file path; got %q want %q", calls[0], "/x/a.go")
			}
		})
	}
}

// TestCtrlONoSelectionIsNoOp (D-33): ctrl+o with NO selection does NOT call the
// opener and sets a brief status message.
func TestCtrlONoSelectionIsNoOp(t *testing.T) {
	m, spy := newOpenModel(t)
	// No selection seeded — hasSelected is false.

	mm, cmd := m.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	drainOpenCmd(cmd)
	m = mm.(Model)

	if got := len(spy.calls()); got != 0 {
		t.Fatalf("ctrl+o with no selection must NOT call the opener; got %d calls (D-33)", got)
	}
	if m.statusMsg == "" {
		t.Fatalf("ctrl+o with no selection must set a brief status; statusMsg is empty (D-33)")
	}
}

// TestCtrlOFocusIndependent (D-33): ctrl+o fires while the SEARCH BAR (a text field)
// is focused — a Ctrl-combo is focus-independent (D-15) and must not be eaten as
// query text.
func TestCtrlOFocusIndependent(t *testing.T) {
	m, spy := newOpenModel(t)
	m = selectRow(t, m, "/x/b.go")
	m.focus = FocusSearchBar // focus a text field

	_, cmd := m.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl, Text: "o"})
	drainOpenCmd(cmd)

	calls := spy.calls()
	if len(calls) != 1 || calls[0] != "/x/b.go" {
		t.Fatalf("ctrl+o must open the selected file even while the search bar is focused; got %v (D-33)", calls)
	}
	// And it must NOT have inserted a literal `o` into the query.
	if containsRune(m.searchbar.Query(), 'o') {
		t.Fatalf("ctrl+o must not leak a literal `o` into the focused query (D-33)")
	}
}

// TestHelpBarShowsCtrlOOpen (D-33): the help-bar bindings surface `ctrl+o` → `open`.
func TestHelpBarShowsCtrlOOpen(t *testing.T) {
	k := newKeyMap()
	if got := k.OpenFile.Help().Key; got != "ctrl+o" {
		t.Fatalf("OpenFile help key = %q, want %q (D-33)", got, "ctrl+o")
	}
	if got := k.OpenFile.Help().Desc; got != "open" {
		t.Fatalf("OpenFile help desc = %q, want %q (D-33)", got, "open")
	}

	descsFor := map[string]string{}
	collect := func(bs []key.Binding) {
		for _, b := range bs {
			h := b.Help()
			descsFor[h.Key] = h.Desc
		}
	}
	collect(k.ShortHelp())
	for _, col := range k.FullHelp() {
		collect(col)
	}
	if descsFor["ctrl+o"] != "open" {
		t.Fatalf("help bar must show `ctrl+o open` (D-33); ctrl+o desc=%q", descsFor["ctrl+o"])
	}
}
