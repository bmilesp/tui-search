package app

import (
	"bytes"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	teatest "github.com/charmbracelet/x/exp/teatest/v2"

	"tui-search/internal/theme"
)

// Wave 0 RED tests for SC-1 (3-pane render), SC-2 (focus cycle), SC-3 (layout
// split). They drive the root Model via teatest/v2 (the /v2 harness — the bare
// teatest imports v1 Bubble Tea and will not compile against View() tea.View).
//
// These FAIL until plan 03 implements layout, render, and the focus FSM: today
// New() returns an empty Model whose View() renders "" and whose Update() is a
// no-op, so none of the assertions below can pass.

func newTestModel(t *testing.T) *teatest.TestModel {
	t.Helper()
	m := New(theme.NewStyles(theme.Miami1984()))
	return teatest.NewTestModel(t, m, teatest.WithInitialTermSize(120, 40))
}

// SC-1: app renders a 3-pane layout. We assert the rendered frame contains
// box-drawing border characters for the bordered panes.
func TestThreePaneRenders(t *testing.T) {
	tm := newTestModel(t)
	tm.Send(tea.WindowSizeMsg{Width: 120, Height: 40})

	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		// Rounded borders draw with ╭ ╰ corners; expect at least the panes' frames.
		return bytes.Contains(b, []byte("╭")) && bytes.Contains(b, []byte("╰"))
	}, teatest.WithDuration(2*time.Second))

	tm.Send(tea.Quit())
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}

// SC-2: Tab moves focus; the focused pane's border color changes. We assert the
// rendered output differs after a Tab keypress (a no-op Update cannot change it).
func TestFocusCycle(t *testing.T) {
	tm := newTestModel(t)
	tm.Send(tea.WindowSizeMsg{Width: 120, Height: 40})

	var before []byte
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		if bytes.Contains(b, []byte("╭")) {
			before = append([]byte(nil), b...)
			return true
		}
		return false
	}, teatest.WithDuration(2*time.Second))

	// Tab → focus should advance, changing the focused border color in the frame.
	tm.Send(tea.KeyPressMsg{Code: tea.KeyTab})

	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		return !bytes.Equal(b, before)
	}, teatest.WithDuration(2*time.Second))

	tm.Send(tea.Quit())
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}

// SC-3: WindowSizeMsg reflows to a ~30/70 split. computeLayout is implemented in
// plan 03; the test asserts the left column is ~30% of width with no overflow.
func TestLayoutSplit(t *testing.T) {
	const w, h = 100, 40
	leftW, rightW := computeLayout(w, h)

	if leftW+rightW > w {
		t.Fatalf("layout overflow: left(%d)+right(%d) > width(%d)", leftW, rightW, w)
	}
	// ~30% left column (allow a few cols of slack for borders/rounding).
	if leftW < 25 || leftW > 35 {
		t.Fatalf("left column = %d, want ~30%% of %d (25..35)", leftW, w)
	}
}
