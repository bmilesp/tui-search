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

// Wave 2 RED tests for the Enter→stream→render slice (plan 02-02 Task 2). They
// drive the root Model via teatest/v2 and inject canned search.*Msg values on a
// pre-filled channel so NO real rg is ever spawned. They assert the streamed
// file/match rows and the live count header render (SRCH-02/06).

func newStreamModel(t *testing.T) (*teatest.TestModel, Model) {
	t.Helper()
	m := New(theme.NewStyles(theme.Miami1984()), []string{"."})
	return teatest.NewTestModel(t, m, teatest.WithInitialTermSize(120, 40)), m
}

// cannedChannel pre-fills a bounded channel with an epoch-stamped two-file
// stream terminated by a summary, then returns it ready for WaitForMsg.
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

// Pressing Enter in the search bar then receiving a stream renders grouped file
// headers, match rows, and a live count header (SRCH-02/06).
func TestEnterStreamsResults(t *testing.T) {
	tm, _ := newStreamModel(t)
	tm.Send(tea.WindowSizeMsg{Width: 120, Height: 40})

	// Enter submits the (empty) query → epoch becomes 1; the app starts a stream.
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})

	// Inject the canned stream for epoch 1 directly (no real rg). The app stores
	// the channel and pumps it with WaitForMsg.
	tm.Send(search.StreamReadyMsg{Epoch: 1, Ch: cannedChannel(1)})

	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		return bytes.Contains(b, []byte("alpha.go")) &&
			bytes.Contains(b, []byte("beta.go")) &&
			bytes.Contains(b, []byte("3 matches in 2 files"))
	}, teatest.WithDuration(3*time.Second))

	tm.Send(tea.Quit())
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}

// A stale-epoch message must be dropped: after a NEW search bumps the epoch, a
// summary stamped with the OLD epoch must not finalize the new run.
func TestStaleEpochDropped(t *testing.T) {
	tm, _ := newStreamModel(t)
	tm.Send(tea.WindowSizeMsg{Width: 120, Height: 40})

	// First search: epoch 1.
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	// Second search immediately: epoch 2.
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})

	// A stale begin (epoch 1) must NOT introduce a file row in the epoch-2 run.
	tm.Send(search.BeginMsg{Epoch: 1, Path: "stale.go"})
	// The live epoch-2 stream arrives and must render.
	tm.Send(search.StreamReadyMsg{Epoch: 2, Ch: cannedChannel(2)})

	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		return bytes.Contains(b, []byte("alpha.go")) &&
			!bytes.Contains(b, []byte("stale.go"))
	}, teatest.WithDuration(3*time.Second))

	tm.Send(tea.Quit())
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}

// rg exit 2 surfaces the stderr first line inline in the results body.
func TestErrorStateRendersInline(t *testing.T) {
	tm, _ := newStreamModel(t)
	tm.Send(tea.WindowSizeMsg{Width: 120, Height: 40})

	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	ch := make(chan tea.Msg, 2)
	ch <- search.ErrMsg{Epoch: 1, Line: "regex parse error: unclosed group"}
	tm.Send(search.StreamReadyMsg{Epoch: 1, Ch: ch})

	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		return bytes.Contains(b, []byte("regex parse error"))
	}, teatest.WithDuration(3*time.Second))

	tm.Send(tea.Quit())
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}
