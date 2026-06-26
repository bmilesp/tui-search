package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/preview"
	"tui-search/internal/search"
)

// Wave 0 (plan 03-00) RED driver test for the selection→preview-load slice
// (SC-4). It reuses the driver/step/view harness from results_stream_test.go and
// injects canned messages — NO real file I/O, NO rg subprocess.
//
// It asserts the two SC-4 invariants:
//  1. Selecting a result (Enter on the focused results pane) returns a NON-nil
//     tea.Cmd — the file read + highlight runs in a tea.Cmd, never as Update I/O.
//  2. A stale-epoch preview.PreviewLoadedMsg is dropped (latest-open-wins).
//
// It references app behavior that does NOT exist in Wave 0 (the Submit case still
// returns m,nil; Update has no preview.PreviewLoadedMsg case), so it fails RED
// until plan 03-01 wires the load Cmd + epoch drop-guard + pane Load. That RED is
// the intended Wave 0 state.

// seedOneResult drives a canned single-file stream so a result row exists and is
// selectable, then focuses the results pane and moves the cursor onto the match.
func seedOneResult(t *testing.T) *driver {
	t.Helper()
	d := newDriver(t)
	d.setQuery("Alpha")
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter}) // submit → search epoch 1

	ch := make(chan tea.Msg, 8)
	ch <- search.BeginMsg{Epoch: 1, Path: "alpha.go"}
	ch <- search.MatchBatchMsg{Epoch: 1, Matches: []search.Match{
		{Path: "alpha.go", LineNumber: 1, Line: "func Alpha() {}"},
	}}
	ch <- search.EndMsg{Epoch: 1, Path: "alpha.go", Matches: 1}
	ch <- search.SummaryMsg{Epoch: 1, Matches: 1}
	d.step(search.StreamReadyMsg{Epoch: 1, Ch: ch})
	d.pump(ch)

	// Focus the results pane (searchbar → results) and move onto the match row.
	// D-31: Shift+Tab cycles PANES (Tab now cycles the searchbar sub-focus inputs).
	d.step(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	d.step(tea.KeyPressMsg{Code: tea.KeyDown})
	return d
}

// TestPreviewLoadIsCommand (SC-4): Enter on a selected result returns a non-nil
// Cmd (load is a Cmd, not Update I/O); a stale-epoch PreviewLoadedMsg is dropped.
func TestPreviewLoadIsCommand(t *testing.T) {
	d := seedOneResult(t)

	// Enter on the focused result must emit the load tea.Cmd (SC-4): capture the
	// Cmd from Update directly (the driver's step discards it).
	mm, cmd := d.m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	d.m = mm.(Model)
	if cmd == nil {
		t.Fatalf("selecting a result must return a non-nil load tea.Cmd (SC-4: I/O off Update)")
	}

	// A stale-epoch PreviewLoadedMsg (epoch 0, before the first open bumped the
	// previewEpoch to 1) must be dropped — the pane must not render its content.
	d.step(preview.PreviewLoadedMsg{
		Epoch: 0,
		Lines: []string{"STALE CONTENT MUST NOT RENDER"},
	})
	if out := d.view(); strings.Contains(out, "STALE CONTENT MUST NOT RENDER") {
		t.Fatalf("a stale-epoch PreviewLoadedMsg must be dropped (SC-4); got:\n%s", out)
	}

	// A current-epoch PreviewLoadedMsg must reach the pane and render.
	d.step(preview.PreviewLoadedMsg{
		Epoch:      1,
		Lines:      []string{"LIVE PREVIEW LINE"},
		LineNumber: 1,
		Lexed:      true,
	})
	if out := d.view(); !strings.Contains(out, "LIVE PREVIEW LINE") {
		t.Fatalf("a current-epoch PreviewLoadedMsg must render in the pane (SC-4); got:\n%s", out)
	}
}
