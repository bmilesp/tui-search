// Package preflight runs terminal-level pre-flight checks BEFORE the Bubble Tea
// renderer starts (decision D-11). The ripgrep gate (UI-03) lives here so that
// sudo / package-manager output is never swallowed by the alt-screen renderer.
package preflight

import (
	"io"
	"os/exec"
)

// Injectable seams. Tests replace these to simulate "rg present/missing", feed
// y/n/EOF on stdin, and assert install behavior without performing real installs.
// Plan 04 implements the real EnsureRipgrep behavior against these seams.
var (
	// lookPath resolves a binary on PATH. Defaults to exec.LookPath; tests stub it.
	lookPath = exec.LookPath

	// runCommand executes an install command at the real terminal. Defaults to a
	// real shell invocation; tests stub it to avoid running installs.
	runCommand = func(command string) error {
		c := exec.Command("sh", "-c", command)
		return c.Run()
	}

	// stdin is the reader the [y/N] prompt consumes. Defaults to os.Stdin (wired
	// in plan 04); tests inject a strings.Reader / EOF reader. Declared as io.Reader
	// so tests can inject without touching the real terminal.
	stdin io.Reader

	// isTTY reports whether stdin is an interactive terminal. Non-TTY → no prompt,
	// print list, exit non-zero (Pitfall 4). Tests stub it.
	isTTY = func() bool { return false }
)

// EnsureRipgrep returns nil if ripgrep is on PATH (possibly after a confirmed,
// successful install) and a non-nil error otherwise (declined / install failed /
// no TTY). The caller exits non-zero on error.
//
// UNIMPLEMENTED: this is the Wave 0 RED stub. Plan 04 fills in the real flow
// (detect package manager, print all install commands, [y/N] prompt, install,
// re-check PATH) per decisions D-12/D-13. Until then the tests fail by design.
func EnsureRipgrep() error {
	panic("preflight.EnsureRipgrep: unimplemented (Wave 0 RED stub; implemented in plan 04)")
}
