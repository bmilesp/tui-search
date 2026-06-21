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
	m := New(theme.NewStyles(theme.Miami1984()), []string{"."})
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

// SC-3: WindowSizeMsg reflows to a ~30/70 split. computeLayout is a pure function
// returning the pane rectangles plus a too-small guard flag. The table asserts the
// 30/70 split, the no-overflow invariant, the leftPct clamp (20–60%), and the
// minimum-size guard (~60×15).
func TestLayoutSplit(t *testing.T) {
	t.Run("30/70 split with no overflow", func(t *testing.T) {
		const w, h = 100, 40
		lay := computeLayout(w, h, 30)

		if lay.TooSmall {
			t.Fatalf("100x40 should not trip the min-size guard")
		}
		if lay.LeftWidth+lay.RightWidth > w {
			t.Fatalf("layout overflow: left(%d)+right(%d) > width(%d)", lay.LeftWidth, lay.RightWidth, w)
		}
		// ~30% left column (allow a few cols of slack for borders/rounding).
		if lay.LeftWidth < 25 || lay.LeftWidth > 35 {
			t.Fatalf("left column = %d, want ~30%% of %d (25..35)", lay.LeftWidth, w)
		}
		// Body + help row must not exceed the terminal height.
		if lay.BodyHeight+lay.HelpHeight > h {
			t.Fatalf("vertical overflow: body(%d)+help(%d) > height(%d)", lay.BodyHeight, lay.HelpHeight, h)
		}
		// Inner (content) dimensions account for the border (2 cols / 2 rows).
		if lay.LeftInnerWidth != lay.LeftWidth-2 {
			t.Fatalf("left inner width = %d, want LeftWidth-2 = %d", lay.LeftInnerWidth, lay.LeftWidth-2)
		}
		if lay.RightInnerWidth != lay.RightWidth-2 {
			t.Fatalf("right inner width = %d, want RightWidth-2 = %d", lay.RightInnerWidth, lay.RightWidth-2)
		}
	})

	t.Run("leftPct clamps to 20..60", func(t *testing.T) {
		const w, h = 100, 40
		low := computeLayout(w, h, 5)  // below clamp → 20%
		high := computeLayout(w, h, 95) // above clamp → 60%
		if low.LeftWidth < 18 || low.LeftWidth > 22 {
			t.Fatalf("leftPct=5 clamped low: LeftWidth=%d, want ~20%% (18..22)", low.LeftWidth)
		}
		if high.LeftWidth < 58 || high.LeftWidth > 62 {
			t.Fatalf("leftPct=95 clamped high: LeftWidth=%d, want ~60%% (58..62)", high.LeftWidth)
		}
	})

	t.Run("min-size guard trips below ~60x15", func(t *testing.T) {
		for _, c := range []struct{ w, h int }{{40, 40}, {100, 10}, {30, 8}} {
			lay := computeLayout(c.w, c.h, 30)
			if !lay.TooSmall {
				t.Fatalf("computeLayout(%d,%d) should trip the min-size guard", c.w, c.h)
			}
		}
		// Exactly at/above the floor must NOT trip.
		if computeLayout(60, 15, 30).TooSmall {
			t.Fatalf("computeLayout(60,15) should be large enough (not too small)")
		}
	})
}
