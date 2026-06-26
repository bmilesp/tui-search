package app

import (
	"bytes"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	teatest "github.com/charmbracelet/x/exp/teatest/v2"

	"tui-search/internal/search"
	"tui-search/internal/theme"
	"tui-search/internal/workspace"
)

// Wave 2 GREEN tests for results navigation (plan 02-02 Task 2): when the
// results pane is focused, ↑/↓ move the cursor and Enter selects the match under
// it (SRCH-07 / UI-01). They reuse the direct-drive driver (no real rg).

// q is inserted literally while the query field is focused (P2-D19), not quit.
// This one uses teatest because it asserts the program does NOT terminate on `q`.
func TestQLiteralWhileTyping(t *testing.T) {
	m := New(theme.NewStyles(theme.Miami1984()), workspace.Workspace{Folders: []string{"."}}, t.TempDir(), false)
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(120, 40))
	tm.Send(tea.WindowSizeMsg{Width: 120, Height: 40})

	// Type 'q' into the focused query field — the program must NOT quit; the
	// character lands in the query input.
	tm.Send(tea.KeyPressMsg{Code: 'q', Text: "q"})

	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		return bytes.Contains(b, []byte("q"))
	}, teatest.WithDuration(2*time.Second))

	// Still alive: Ctrl+C is the in-field quit.
	tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}

// Down then Enter on the results pane selects the match under the cursor.
func TestResultsNavSelectsMatch(t *testing.T) {
	d := newDriver(t)
	d.setQuery("Alpha")
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter}) // submit → epoch 1

	ch := cannedChannel(1)
	d.step(search.StreamReadyMsg{Epoch: 1, Ch: ch})
	d.pump(ch)

	// Move focus to the results pane (search bar → results).
	// D-31: Shift+Tab cycles PANES (Tab now cycles the searchbar sub-focus inputs).
	d.step(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})

	// Cursor starts on the first file header; one MoveDown lands on the first
	// match. Enter selects it.
	d.step(tea.KeyPressMsg{Code: tea.KeyDown})
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter})

	sel, ok := d.m.SelectedResult()
	if !ok {
		t.Fatalf("expected a selected match after MoveDown+Enter on results")
	}
	if sel.LineNumber != 1 || sel.Path != "alpha.go" {
		t.Fatalf("selected match = %+v, want alpha.go line 1", sel)
	}

	// MoveDown again → second match (line 2); Enter re-selects.
	d.step(tea.KeyPressMsg{Code: tea.KeyDown})
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter})
	sel, ok = d.m.SelectedResult()
	if !ok || sel.LineNumber != 2 {
		t.Fatalf("after second MoveDown+Enter, selected = %+v ok=%v, want line 2", sel, ok)
	}
}
