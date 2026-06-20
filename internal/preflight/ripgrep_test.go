package preflight

import (
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"
)

// Wave 0 RED tests for UI-03 (decisions D-11/D-12/D-13). These cover the four
// branches of EnsureRipgrep: rg present, rg missing + 'y' on a TTY (install +
// re-check), rg missing + 'n' (decline → error), and rg missing + non-TTY/EOF
// (no install, error). They drive the injectable seams (lookPath, runCommand,
// stdin, isTTY) so NO real install ever runs.
//
// These FAIL until plan 04 implements EnsureRipgrep — the stub panics today.

// withSeams snapshots and restores the package-level injectable seams so each
// test can override them in isolation.
func withSeams(t *testing.T) {
	t.Helper()
	origLook, origRun, origStdin, origTTY := lookPath, runCommand, stdin, isTTY
	t.Cleanup(func() {
		lookPath, runCommand, stdin, isTTY = origLook, origRun, origStdin, origTTY
	})
}

// errMissing is what a stubbed lookPath returns to simulate "rg not on PATH".
var errMissing = errors.New("exec: \"rg\": executable file not found in $PATH")

func TestEnsureRipgrep_Present(t *testing.T) {
	withSeams(t)
	lookPath = func(string) (string, error) { return "/usr/bin/rg", nil }
	isTTY = func() bool { return true }
	runCommand = func(string) error {
		t.Fatalf("install must NOT run when rg is already present")
		return nil
	}

	if err := EnsureRipgrep(); err != nil {
		t.Fatalf("rg present: want nil error, got %v", err)
	}
}

func TestEnsureRipgrep_MissingThenYesInstalls(t *testing.T) {
	withSeams(t)
	// rg missing on first probe, present after the (stubbed) install.
	calls := 0
	lookPath = func(string) (string, error) {
		calls++
		if calls == 1 {
			return "", errMissing
		}
		return "/usr/bin/rg", nil
	}
	isTTY = func() bool { return true }
	stdin = strings.NewReader("y\n")
	installed := false
	runCommand = func(string) error { installed = true; return nil }

	if err := EnsureRipgrep(); err != nil {
		t.Fatalf("missing+y+install ok: want nil error, got %v", err)
	}
	if !installed {
		t.Fatalf("missing+y: expected install command to run")
	}
}

func TestEnsureRipgrep_MissingThenNoDeclines(t *testing.T) {
	withSeams(t)
	lookPath = func(string) (string, error) { return "", errMissing }
	isTTY = func() bool { return true }
	stdin = strings.NewReader("n\n")
	runCommand = func(string) error {
		t.Fatalf("install must NOT run when the user declines with 'n'")
		return nil
	}

	if err := EnsureRipgrep(); err == nil {
		t.Fatalf("missing+n: want non-nil error (decline), got nil")
	}
}

func TestEnsureRipgrep_MissingNonTTYNoInstall(t *testing.T) {
	withSeams(t)
	lookPath = func(string) (string, error) { return "", errMissing }
	isTTY = func() bool { return false } // non-interactive (CI / pipe)
	stdin = io.MultiReader()             // immediate EOF
	runCommand = func(string) error {
		t.Fatalf("install must NOT run on a non-TTY (Pitfall 4)")
		return nil
	}

	if err := EnsureRipgrep(); err == nil {
		t.Fatalf("missing+non-TTY: want non-nil error without install, got nil")
	}
}

// Guard: the package must keep its injectable seams so tests (and plan 04) can
// stub exec/stdin without real side effects. Referencing the default keeps the
// contract visible if someone removes the seam.
func TestSeamsExist(t *testing.T) {
	var _ func(string) (string, error) = exec.LookPath
	_ = lookPath
	_ = runCommand
	_ = isTTY
	var _ io.Reader = stdin
}
