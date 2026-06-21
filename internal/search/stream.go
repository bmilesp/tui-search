package search

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os/exec"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Streaming constants (RESEARCH §Q3/Q4 — tunable engineering defaults A1/A2).
const (
	chanCap      = 1024                  // bounded channel → natural backpressure (RESEARCH §Q3)
	scannerInit  = 64 << 10              // 64KB initial scanner buffer
	scannerMax   = 16 << 20              // 16MB ceiling for minified single lines (RESEARCH §Q4)
	batchSize    = 200                   // flush a matchBatch every N matches (RESEARCH §Q3 A1)
	batchTimeout = 16 * time.Millisecond // ...or every ~16ms, whichever first
)

// rgRun is the seam's view of a launched rg process: a stdout reader, a function
// returning the captured stderr (read after Wait), and a Wait that reports the
// process exit. Modeling the run as data keeps the streamer testable without a
// real subprocess (mirrors internal/preflight/ripgrep.go's injectable-seam idiom).
type rgRun struct {
	Stdout io.ReadCloser
	Stderr func() string
	Wait   func() error
}

// runRG is the injectable seam (default: spawn real rg). Tests override it to
// feed canned NDJSON + a canned exit so no real rg ever runs (TestStream*).
//
// SECURITY (T-02-CMDI / RESEARCH §V5): it invokes rg via
// exec.CommandContext(ctx, "rg", args...) with a []string argv and the BuildArgs
// "--" separator. It NEVER uses sh -c and NEVER string-interpolates the
// query/globs into a shell — those are user-controlled tampering surface. This is
// the deliberate CONTRAST with preflight.runCommand (which uses sh -c only
// because its command is a fixed constant).
var runRG = func(ctx context.Context, args []string) (rgRun, error) {
	cmd := exec.CommandContext(ctx, "rg", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return rgRun{}, err
	}
	if err := cmd.Start(); err != nil {
		return rgRun{}, err
	}
	return rgRun{
		Stdout: stdout,
		Stderr: func() string { return stderr.String() },
		Wait:   cmd.Wait,
	}, nil
}

// StartSearch launches a search run and returns a tea.Cmd that emits a
// streamReadyMsg carrying the bounded channel for this run (RESEARCH Pattern 2).
// A goroutine scans rg stdout, decodes each NDJSON line via decodeLine, batches
// matches (RESEARCH §Q3), stamps every message with epoch, sends them on the
// channel, then on EOF reaps the process and emits a summaryMsg (exit 0/1) or an
// errMsg with the stderr first line (exit 2, P2-D13) before closing the channel.
//
// The caller stores the channel from streamReadyMsg and pumps it with WaitForMsg.
// Every emitted message is epoch-stamped so the app can drop stale results from a
// cancelled run (RESEARCH Pattern 3). args MUST come from BuildArgs (the "--"
// separator + []string argv is the command-injection mitigation, T-02-CMDI).
func StartSearch(ctx context.Context, epoch int, args []string) tea.Cmd {
	return func() tea.Msg {
		ch := make(chan tea.Msg, chanCap)

		run, err := runRG(ctx, args)
		if err != nil {
			// Could not even start rg — surface as an error and close immediately.
			go func() {
				defer close(ch)
				ch <- ErrMsg{Epoch: epoch, Line: err.Error()}
			}()
			return StreamReadyMsg{Epoch: epoch, Ch: ch}
		}

		go func() {
			defer close(ch)
			stamp(ch, epoch, run.Stdout)
			// Reap the process and classify its exit (RESEARCH §"Detect rg exit").
			code, line := classifyExit(run.Wait(), run.Stderr())
			switch code {
			case 0, 1:
				// 0/1 are non-error; if no summary line was emitted by rg the app
				// still gets a terminal signal here. We always emit a SummaryMsg
				// only when rg did not (rg emits its own on both 0 and 1), so to
				// avoid double counting we rely on rg's summary line for the count
				// and emit nothing extra here.
			default: // 2 → error: surface stderr first line (P2-D13)
				ch <- ErrMsg{Epoch: epoch, Line: line}
			}
		}()

		return StreamReadyMsg{Epoch: epoch, Ch: ch}
	}
}

// stamp scans NDJSON from r, decodes each line, stamps it with epoch, batches
// matches, and sends every message on ch. It blocks until r hits EOF (or error),
// flushing any pending match batch before returning.
func stamp(ch chan tea.Msg, epoch int, r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, scannerInit), scannerMax) // 16MB ceiling (RESEARCH §Q4)

	var batch []Match
	flush := func() {
		if len(batch) > 0 {
			ch <- MatchBatchMsg{Epoch: epoch, Matches: batch}
			batch = nil
		}
	}

	last := time.Now()
	for sc.Scan() {
		v, err := decodeLine(sc.Bytes())
		if err != nil || v == nil {
			continue // skip undecodable / ignored (context) lines, never crash
		}
		switch m := v.(type) {
		case MatchBatchMsg:
			batch = append(batch, m.Matches...)
			if len(batch) >= batchSize || time.Since(last) >= batchTimeout {
				flush()
				last = time.Now()
			}
		case BeginMsg:
			flush() // keep group boundaries ordered relative to their matches
			ch <- BeginMsg{Epoch: epoch, Path: m.Path}
		case EndMsg:
			flush()
			ch <- EndMsg{Epoch: epoch, Path: m.Path, Matches: m.Matches}
		case SummaryMsg:
			flush()
			ch <- SummaryMsg{Epoch: epoch, Matches: m.Matches}
		}
	}
	flush()
}

// WaitForMsg returns a tea.Cmd that reads exactly one message off ch (RESEARCH
// Pattern 2 "read one, re-issue"). The app handles the message then returns
// WaitForMsg(ch) again to pull the next, keeping the channel read off the main
// update loop while the loop stays responsive.
func WaitForMsg(ch chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		return <-ch
	}
}
