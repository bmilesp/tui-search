package search

import (
	"errors"
	"testing"
)

// Wave 0 RED test for P2-D13 exit-code mapping. rg exit 0=matches, 1=no-matches
// (NOT an error), 2=error (surface stderr first line). FAILS until message.go
// implements classifyExit.

// fakeExit reports a given exit code via the ExitCoder interface, so the test
// never spawns a real process to obtain an *exec.ExitError.
type fakeExit struct{ code int }

func (f fakeExit) Error() string { return "exit status" }
func (f fakeExit) ExitCode() int { return f.code }

func TestExitCodes(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		stderr   string
		wantCode int
		wantLine string
	}{
		{
			name:     "nil err → code 0, no error line",
			err:      nil,
			wantCode: 0,
			wantLine: "",
		},
		{
			name:     "exit 1 → no matches, NOT an error",
			err:      fakeExit{code: 1},
			wantCode: 1,
			wantLine: "",
		},
		{
			name:     "exit 2 → error, surfaces stderr first line only",
			err:      fakeExit{code: 2},
			stderr:   "regex parse error: unclosed group\nsecond line ignored\n",
			wantCode: 2,
			wantLine: "regex parse error: unclosed group",
		},
		{
			name:     "exit 2 with empty stderr → code 2, empty line",
			err:      fakeExit{code: 2},
			stderr:   "",
			wantCode: 2,
			wantLine: "",
		},
		{
			name:     "non-ExitError error → treated as error (code 2-ish), surfaces stderr",
			err:      errors.New("pipe broken"),
			stderr:   "boom\n",
			wantCode: 2,
			wantLine: "boom",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, line := classifyExit(c.err, c.stderr)
			if code != c.wantCode {
				t.Fatalf("code = %d, want %d", code, c.wantCode)
			}
			if line != c.wantLine {
				t.Fatalf("line = %q, want %q", line, c.wantLine)
			}
		})
	}
}
