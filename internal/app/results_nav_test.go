package app

import (
	"bytes"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	teatest "github.com/charmbracelet/x/exp/teatest/v2"

	"tui-search/internal/search"
	"tui-search/internal/theme"
)

// Wave 2 RED tests for results navigation (plan 02-02 Task 2): when the results
// pane is focused, ↑/↓ move the cursor and Enter selects the match under it
// (SRCH-07 / UI-01). They drive the root Model via teatest/v2 with a canned
// stream — no real rg.

// q is inserted literally while the query field is focused (P2-D19), not quit.
func TestQLiteralWhileTyping(t *testing.T) {
	m := New(theme.NewStyles(theme.Miami1984()), []string{"."})
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(120, 40))
	tm.Send(tea.WindowSizeMsg{Width: 120, Height: 40})

	// Type 'q' into the focused query field — the program must NOT quit.
	tm.Send(tea.KeyPressMsg{Code: 'q', Text: "q"})

	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		return bytes.Contains(b, []byte("q"))
	}, teatest.WithDuration(2*time.Second))

	// Still alive: Ctrl+C is the in-field quit.
	tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}

// Down then Enter on the results pane selects a match (the model records it).
func TestResultsNavSelectsMatch(t *testing.T) {
	m := New(theme.NewStyles(theme.Miami1984()), []string{"."})

	// Drive the model directly (not via teatest) so we can read the selected
	// match back out of the returned Model — teatest hides the model value.
	var cmd tea.Cmd
	step := func(msg tea.Msg) {
		var mm tea.Model
		mm, cmd = m.Update(msg)
		m = mm.(Model)
	}
	_ = cmd

	step(tea.WindowSizeMsg{Width: 120, Height: 40})
	step(tea.KeyPressMsg{Code: tea.KeyEnter}) // submit → epoch 1

	// Feed the canned stream synchronously: streamReady + each message.
	ch := cannedChannel(1)
	step(search.StreamReadyMsg{Epoch: 1, Ch: ch})
	// Pump every queued message through the model (the app re-issues WaitForMsg;
	// here we deliver them directly until the channel drains).
	for drained := false; !drained; {
		select {
		case msg := <-ch:
			step(msg)
		default:
			drained = true
		}
	}

	// Move focus to the results pane (search bar → results).
	step(tea.KeyPressMsg{Code: tea.KeyTab})

	// The cursor starts on the first file header. One MoveDown lands on the first
	// match; Enter selects it.
	step(tea.KeyPressMsg{Code: tea.KeyDown})

	sel, ok := m.SelectedResult()
	if !ok {
		t.Fatalf("expected a selected match after one MoveDown on results")
	}
	if sel.LineNumber != 1 || sel.Path != "alpha.go" {
		t.Fatalf("selected match = %+v, want alpha.go line 1", sel)
	}

	// MoveDown again → second match (line 2).
	step(tea.KeyPressMsg{Code: tea.KeyDown})
	sel, ok = m.SelectedResult()
	if !ok || sel.LineNumber != 2 {
		t.Fatalf("after second MoveDown, selected = %+v ok=%v, want line 2", sel, ok)
	}
}
