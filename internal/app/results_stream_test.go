package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/search"
	"tui-search/internal/theme"
)

// Wave 2 GREEN tests for the Enter→stream→render slice (plan 02-02 Task 2). They
// drive the root Model directly and inject canned search.*Msg values — NO real
// rg is ever spawned (Enter's StartSearch tea.Cmd is intentionally discarded and
// replaced with a canned StreamReadyMsg). They assert the streamed file/match
// rows and the live count header render (SRCH-02/06) and that stale-epoch
// messages are dropped.

// driver steps a Model through messages, returning the latest Model. The tea.Cmd
// returned by Update is discarded so no async rg subprocess is launched — the
// test supplies the stream messages itself.
type driver struct{ m Model }

func newDriver(t *testing.T) *driver {
	t.Helper()
	d := &driver{m: New(theme.NewStyles(theme.Miami1984()), []string{"."})}
	d.step(tea.WindowSizeMsg{Width: 120, Height: 40})
	return d
}

func (d *driver) step(msg tea.Msg) {
	mm, _ := d.m.Update(msg)
	d.m = mm.(Model)
}

// pump delivers every queued message off a canned channel directly to the model
// (the app re-issues WaitForMsg in production; here we deliver synchronously).
func (d *driver) pump(ch chan tea.Msg) {
	for {
		select {
		case msg := <-ch:
			d.step(msg)
		default:
			return
		}
	}
}

func (d *driver) view() string { return d.m.View().Content }

// cannedChannel pre-fills a bounded channel with an epoch-stamped two-file
// stream terminated by a summary, then returns it ready for the pump.
func cannedChannel(epoch int) chan tea.Msg {
	ch := make(chan tea.Msg, 16)
	ch <- search.BeginMsg{Epoch: epoch, Path: "alpha.go"}
	ch <- search.MatchBatchMsg{Epoch: epoch, Matches: []search.Match{
		{Path: "alpha.go", LineNumber: 1, Line: "func Alpha() {}"},
		{Path: "alpha.go", LineNumber: 2, Line: "var Alpha int"},
	}}
	ch <- search.EndMsg{Epoch: epoch, Path: "alpha.go", Matches: 2}
	ch <- search.BeginMsg{Epoch: epoch, Path: "beta.go"}
	ch <- search.MatchBatchMsg{Epoch: epoch, Matches: []search.Match{
		{Path: "beta.go", LineNumber: 9, Line: "type Beta struct{}"},
	}}
	ch <- search.EndMsg{Epoch: epoch, Path: "beta.go", Matches: 1}
	ch <- search.SummaryMsg{Epoch: epoch, Matches: 3}
	return ch
}

// Pressing Enter starts a run (epoch 1); a canned stream then renders grouped
// file headers, match rows, and the finalized live count header (SRCH-02/06).
func TestEnterStreamsResults(t *testing.T) {
	d := newDriver(t)
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter}) // submit → epoch becomes 1

	ch := cannedChannel(1)
	d.step(search.StreamReadyMsg{Epoch: 1, Ch: ch})
	d.pump(ch)

	out := d.view()
	if !strings.Contains(out, "alpha.go") || !strings.Contains(out, "beta.go") {
		t.Fatalf("streamed file headers must render; got:\n%s", out)
	}
	if !strings.Contains(out, "func Alpha") {
		t.Fatalf("streamed match rows must render; got:\n%s", out)
	}
	if !strings.Contains(out, "3 matches in 2 files") {
		t.Fatalf("finalized count header must read '3 matches in 2 files'; got:\n%s", out)
	}
}

// A stale-epoch message must be dropped: after a NEW search bumps the epoch, a
// begin stamped with the OLD epoch must not introduce a row in the new run.
func TestStaleEpochDropped(t *testing.T) {
	d := newDriver(t)
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter}) // epoch 1
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter}) // epoch 2

	// Stale begin (epoch 1) must be dropped by the epoch-drop guard.
	d.step(search.BeginMsg{Epoch: 1, Path: "stale.go"})

	ch := cannedChannel(2)
	d.step(search.StreamReadyMsg{Epoch: 2, Ch: ch})
	d.pump(ch)

	out := d.view()
	if strings.Contains(out, "stale.go") {
		t.Fatalf("stale-epoch begin must be dropped; got:\n%s", out)
	}
	if !strings.Contains(out, "alpha.go") {
		t.Fatalf("the live epoch-2 stream must render; got:\n%s", out)
	}
}

// rg exit 2 surfaces the stderr first line inline in the results body (P2-D13).
func TestErrorStateRendersInline(t *testing.T) {
	d := newDriver(t)
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter}) // epoch 1

	ch := make(chan tea.Msg, 2)
	ch <- search.ErrMsg{Epoch: 1, Line: "regex parse error: unclosed group"}
	d.step(search.StreamReadyMsg{Epoch: 1, Ch: ch})
	d.pump(ch)

	out := d.view()
	// The narrow left pane soft-wraps the full stderr line across cells, so
	// assert on the contiguous error-state prefix that proves it surfaced inline
	// (P2-D13) rather than the whole wrapped sentence.
	if !strings.Contains(out, "Search failed") {
		t.Fatalf("rg exit-2 error must surface inline (Search failed: …); got:\n%s", out)
	}
}
