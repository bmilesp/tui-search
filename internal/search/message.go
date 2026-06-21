package search

import (
	"encoding/base64"
	"encoding/json"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// message.go defines the typed NDJSON contract emitted by `rg --json` plus the
// epoch-stamped tea.Msg wrapper types streamed into the Bubble Tea update loop.
// It is the single source of truth for the wire format (RESEARCH §Q4 / §"Code
// Examples"), mirroring the documented-typed-contract idiom of internal/app/keys.go.

// ByteRange is a submatch span as rg reports it: BYTE offsets into the decoded
// line (RESEARCH §Q1 — NOT rune indices). highlight.go converts these to rune
// indices before painting.
type ByteRange struct {
	Start int // byte offset of the match start in Line
	End   int // byte offset of the match end in Line
}

// Match is one search hit: the file path, 1-based line number, the full decoded
// line text (from lines.text or base64-decoded lines.bytes), and the byte-offset
// submatch spans that drive highlighting.
type Match struct {
	Path       string
	LineNumber int
	Line       string
	Submatches []ByteRange
}

// --- Epoch-stamped tea.Msg wrapper types (RESEARCH Pattern 3 stale-guard) ---
//
// Every message carries the search epoch it belongs to. The app's Update drops
// any message whose Epoch != the current epoch, draining stale results from a
// cancelled run that were already in flight when cancel() fired.
//
// These types and their fields are EXPORTED because the app layer
// (internal/app) type-switches on them in its Update loop and reads their
// Epoch/Path/Matches/Line/Ch fields directly (the plan's interface contract).
// Cross-package consumption requires exported identifiers.

// StreamReadyMsg hands the app the bounded channel for the just-started run.
type StreamReadyMsg struct {
	Epoch int
	Ch    chan tea.Msg
}

// BeginMsg opens a new file group (rg "begin").
type BeginMsg struct {
	Epoch int
	Path  string
}

// MatchBatchMsg carries a coalesced slice of matches (RESEARCH §Q3 batching).
type MatchBatchMsg struct {
	Epoch   int
	Matches []Match
}

// EndMsg closes a file group with its per-file match count (rg "end", SRCH-06).
type EndMsg struct {
	Epoch   int
	Path    string
	Matches int
}

// SummaryMsg finalizes the run with the total match count (rg "summary", SRCH-06).
type SummaryMsg struct {
	Epoch   int
	Matches int
}

// ErrMsg surfaces the rg stderr first line on exit 2 (P2-D13).
type ErrMsg struct {
	Epoch int
	Line  string
}

// --- Raw NDJSON shapes (tagged union: read type, then unmarshal data) ---

// rgLine is the outer NDJSON envelope: a type tag plus raw data decoded per type.
type rgLine struct {
	Type string          `json:"type"` // begin|match|end|summary|context
	Data json.RawMessage `json:"data"`
}

// arbitraryData is rg's text-or-base64 encoding for path / lines / match fields:
// {"text": "..."} for valid UTF-8, {"bytes": "<base64>"} for non-UTF8.
type arbitraryData struct {
	Text  string `json:"text"`
	Bytes string `json:"bytes"`
}

// decode resolves an arbitraryData to a Go string, base64-decoding Bytes when
// Text is empty (non-UTF8 line). Invalid base64 falls back to the empty string.
func (a arbitraryData) decode() string {
	if a.Text != "" {
		return a.Text
	}
	if a.Bytes != "" {
		if b, err := base64.StdEncoding.DecodeString(a.Bytes); err == nil {
			return string(b)
		}
	}
	return "" // both fields empty, or Bytes present but invalid base64
}

// rgData is the inner "data" object across message types (RESEARCH §"Code Examples").
type rgData struct {
	Path       arbitraryData `json:"path"`
	Lines      arbitraryData `json:"lines"`
	LineNumber int           `json:"line_number"`
	Submatches []struct {
		Start int           `json:"start"` // BYTE offset into Lines
		End   int           `json:"end"`   // BYTE offset into Lines
		Match arbitraryData `json:"match"`
	} `json:"submatches"`
	Stats struct {
		Matches      int `json:"matches"`
		MatchedLines int `json:"matched_lines"`
	} `json:"stats"`
}

// decodeLine parses one NDJSON line into an epoch-less typed value: a beginMsg,
// matchBatchMsg (single match), endMsg, or summaryMsg. "context" lines are
// recognized and ignored this phase (return nil, nil — RESEARCH §Q4). The caller
// stamps the returned value with the current epoch before sending it.
//
// It is PURE (no I/O, no globals) and table-tested by TestDecode across all five
// message types including the base64 lines.bytes variant (SRCH-06).
func decodeLine(b []byte) (tea.Msg, error) {
	var env rgLine
	if err := json.Unmarshal(b, &env); err != nil {
		return nil, err
	}
	switch env.Type {
	case "begin":
		var d rgData
		if err := json.Unmarshal(env.Data, &d); err != nil {
			return nil, err
		}
		return BeginMsg{Path: d.Path.decode()}, nil
	case "match":
		var d rgData
		if err := json.Unmarshal(env.Data, &d); err != nil {
			return nil, err
		}
		m := Match{
			Path:       d.Path.decode(),
			LineNumber: d.LineNumber,
			Line:       d.Lines.decode(),
		}
		for _, sm := range d.Submatches {
			m.Submatches = append(m.Submatches, ByteRange{Start: sm.Start, End: sm.End})
		}
		return MatchBatchMsg{Matches: []Match{m}}, nil
	case "end":
		var d rgData
		if err := json.Unmarshal(env.Data, &d); err != nil {
			return nil, err
		}
		return EndMsg{Path: d.Path.decode(), Matches: d.Stats.Matches}, nil
	case "summary":
		var d rgData
		if err := json.Unmarshal(env.Data, &d); err != nil {
			return nil, err
		}
		return SummaryMsg{Matches: d.Stats.Matches}, nil
	default: // "context" and any unknown type → ignored this phase
		return nil, nil
	}
}

// exitCoder is satisfied by *exec.ExitError (and test fakes): anything that can
// report a process exit code. Decoupling on this interface keeps classifyExit
// table-testable without spawning a real process.
type exitCoder interface {
	ExitCode() int
}

// classifyExit maps an rg run's Wait() error + captured stderr to (code, line)
// per P2-D13: exit 0/1 are non-error (1 = no matches), exit 2 is an error whose
// first stderr line is surfaced inline. A non-ExitError error (e.g. a broken
// pipe) is treated as an error (code 2) so the failure is never silently dropped.
// PURE; table-tested by TestExitCodes.
func classifyExit(err error, stderr string) (code int, line string) {
	if err == nil {
		return 0, ""
	}
	if ec, ok := err.(exitCoder); ok {
		code = ec.ExitCode()
	} else {
		code = 2 // unknown failure → treat as error
	}
	if code == 0 || code == 1 {
		return code, ""
	}
	return code, firstLine(stderr)
}

// firstLine returns the first line of s (without the trailing newline), or "".
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
