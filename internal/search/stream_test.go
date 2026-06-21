package search

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Wave 0 RED tests for SRCH-02 streaming (seam-tested, NO real rg). They override
// the runRG seam with a fake that feeds canned NDJSON + a canned exit, then
// assert the emitted epoch-stamped message sequence. FAILS until stream.go
// implements runRG/StartSearch/WaitForMsg.
//
// withSeams snapshots and restores runRG so each test overrides it in isolation
// (mirrors internal/preflight/ripgrep_test.go withSeams).
func withSeams(t *testing.T) {
	t.Helper()
	orig := runRG
	t.Cleanup(func() { runRG = orig })
}

// fakeRun builds an rgRun whose stdout streams the given NDJSON text and whose
// Wait reports the given exit (via fakeExit) with the given stderr.
func fakeRun(stdout string, exit error, stderr string) rgRun {
	return rgRun{
		Stdout: io.NopCloser(strings.NewReader(stdout)),
		Stderr: func() string { return stderr },
		Wait:   func() error { return exit },
	}
}

// drain pulls all messages off the channel until it closes, with a safety
// timeout so a hung stream fails the test instead of blocking forever.
func drain(t *testing.T, ch chan tea.Msg) []tea.Msg {
	t.Helper()
	var out []tea.Msg
	timeout := time.After(2 * time.Second)
	for {
		select {
		case m, ok := <-ch:
			if !ok {
				return out
			}
			out = append(out, m)
		case <-timeout:
			t.Fatalf("timed out draining stream channel; got %d msgs", len(out))
			return out
		}
	}
}

// startAndDrain runs StartSearch, resolves the streamReadyMsg, and drains the
// channel returning every message that arrived on it.
func startAndDrain(t *testing.T, epoch int) []tea.Msg {
	t.Helper()
	cmd := StartSearch(context.Background(), epoch, []string{"--json", "--", "x", "."})
	if cmd == nil {
		t.Fatalf("StartSearch returned nil cmd")
	}
	ready := cmd()
	rm, ok := ready.(StreamReadyMsg)
	if !ok {
		t.Fatalf("expected StreamReadyMsg, got %T", ready)
	}
	if rm.Epoch != epoch {
		t.Fatalf("StreamReadyMsg epoch = %d, want %d", rm.Epoch, epoch)
	}
	return drain(t, rm.Ch)
}

const twoFileNDJSON = `{"type":"begin","data":{"path":{"text":"a.go"}}}
{"type":"match","data":{"path":{"text":"a.go"},"lines":{"text":"x one\n"},"line_number":1,"submatches":[{"match":{"text":"x"},"start":0,"end":1}]}}
{"type":"end","data":{"path":{"text":"a.go"},"stats":{"matched_lines":1,"matches":1}}}
{"type":"begin","data":{"path":{"text":"b.go"}}}
{"type":"match","data":{"path":{"text":"b.go"},"lines":{"text":"x two\n"},"line_number":5,"submatches":[{"match":{"text":"x"},"start":0,"end":1}]}}
{"type":"end","data":{"path":{"text":"b.go"},"stats":{"matched_lines":1,"matches":1}}}
{"type":"summary","data":{"stats":{"matches":2}}}
`

func TestStreamTwoFiles(t *testing.T) {
	withSeams(t)
	runRG = func(ctx context.Context, args []string) (rgRun, error) {
		return fakeRun(twoFileNDJSON, nil, ""), nil
	}

	msgs := startAndDrain(t, 7)

	var begins, matches, ends int
	var sawSummary bool
	for _, m := range msgs {
		switch v := m.(type) {
		case BeginMsg:
			if v.Epoch != 7 {
				t.Fatalf("BeginMsg epoch = %d, want 7", v.Epoch)
			}
			begins++
		case MatchBatchMsg:
			if v.Epoch != 7 {
				t.Fatalf("MatchBatchMsg epoch = %d, want 7", v.Epoch)
			}
			matches += len(v.Matches)
		case EndMsg:
			ends++
		case SummaryMsg:
			if v.Matches != 2 {
				t.Fatalf("summary matches = %d, want 2", v.Matches)
			}
			sawSummary = true
		case ErrMsg:
			t.Fatalf("unexpected ErrMsg: %q", v.Line)
		}
	}
	if begins != 2 {
		t.Fatalf("begins = %d, want 2", begins)
	}
	if matches != 2 {
		t.Fatalf("matches = %d, want 2", matches)
	}
	if ends != 2 {
		t.Fatalf("ends = %d, want 2", ends)
	}
	if !sawSummary {
		t.Fatalf("expected a summaryMsg")
	}
}

func TestStreamNoMatches(t *testing.T) {
	withSeams(t)
	// exit 1 = no matches. rg still prints a summary line.
	runRG = func(ctx context.Context, args []string) (rgRun, error) {
		return fakeRun(`{"type":"summary","data":{"stats":{"matches":0}}}`+"\n", fakeExit{code: 1}, ""), nil
	}

	msgs := startAndDrain(t, 1)
	for _, m := range msgs {
		if e, ok := m.(ErrMsg); ok {
			t.Fatalf("exit 1 must NOT produce ErrMsg, got %q", e.Line)
		}
	}
	// A summary must be present and report 0.
	var sawSummary bool
	for _, m := range msgs {
		if s, ok := m.(SummaryMsg); ok {
			sawSummary = true
			if s.Matches != 0 {
				t.Fatalf("summary matches = %d, want 0", s.Matches)
			}
		}
	}
	if !sawSummary {
		t.Fatalf("expected summaryMsg on exit-1 no-match run")
	}
}

func TestStreamError(t *testing.T) {
	withSeams(t)
	// exit 2 = error; stderr first line surfaced.
	runRG = func(ctx context.Context, args []string) (rgRun, error) {
		return fakeRun("", fakeExit{code: 2}, "regex parse error: unclosed group\nignored\n"), nil
	}

	msgs := startAndDrain(t, 3)
	var sawErr bool
	for _, m := range msgs {
		if e, ok := m.(ErrMsg); ok {
			sawErr = true
			if e.Epoch != 3 {
				t.Fatalf("ErrMsg epoch = %d, want 3", e.Epoch)
			}
			if e.Line != "regex parse error: unclosed group" {
				t.Fatalf("ErrMsg line = %q", e.Line)
			}
		}
	}
	if !sawErr {
		t.Fatalf("expected ErrMsg on exit-2 run")
	}
}

func TestWaitForMsg(t *testing.T) {
	ch := make(chan tea.Msg, 1)
	ch <- SummaryMsg{Epoch: 9, Matches: 1}
	cmd := WaitForMsg(ch)
	if cmd == nil {
		t.Fatalf("WaitForMsg returned nil")
	}
	m := cmd()
	s, ok := m.(SummaryMsg)
	if !ok || s.Epoch != 9 {
		t.Fatalf("WaitForMsg returned %T %+v, want SummaryMsg epoch 9", m, m)
	}
}
