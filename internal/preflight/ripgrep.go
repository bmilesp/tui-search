// Package preflight runs terminal-level pre-flight checks BEFORE the Bubble Tea
// renderer starts (decision D-11). The ripgrep gate (UI-03) lives here so that
// sudo / package-manager output is never swallowed by the alt-screen renderer.
package preflight

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/charmbracelet/x/term"
)

// errNotFound is returned on every "rg missing and not installed" path. The
// caller (main) exits non-zero on a non-nil error.
var errNotFound = errors.New("ripgrep not found; install it and re-run.")

// Injectable seams. Tests replace these to simulate "rg present/missing", feed
// y/n/EOF on stdin, and assert install behavior without performing real installs.
var (
	// lookPath resolves a binary on PATH. Defaults to exec.LookPath; tests stub it.
	lookPath = exec.LookPath

	// runCommand executes an install command at the real terminal. The command
	// string is a hardcoded constant from the fixed PM map (threat T-04-CMDI: NO
	// user input is ever interpolated into it). Real stdin/stdout/stderr are wired
	// so sudo prompts naturally (D-13). Tests stub it to avoid running installs.
	runCommand = func(command string) error {
		c := exec.Command("sh", "-c", command)
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		return c.Run()
	}

	// stdin is the reader the [y/N] prompt consumes. Defaults to os.Stdin; tests
	// inject a strings.Reader / EOF reader. Declared as io.Reader so tests can
	// inject without touching the real terminal.
	stdin io.Reader = os.Stdin

	// isTTY reports whether stdin is an interactive terminal. Non-TTY → no prompt,
	// print list, exit non-zero (Pitfall 4 / T-04-CI). Tests stub it.
	isTTY = func() bool { return term.IsTerminal(os.Stdin.Fd()) }
)

// pm is one package-manager candidate: the binary probed on PATH, the human
// label shown in the prompt, and the FIXED install command (a constant — never
// built from user input, threat T-04-CMDI).
type pm struct {
	bin   string
	label string
	cmd   string
}

// allInstallers is the full, labeled command list printed on every missing-rg
// path (D-12). Order is stable so the printed guidance is deterministic.
var allInstallers = []pm{
	{"brew", "Homebrew", "brew install ripgrep"},
	{"apt-get", "apt", "sudo apt-get install -y ripgrep"},
	{"dnf", "dnf", "sudo dnf install -y ripgrep"},
	{"pacman", "pacman", "sudo pacman -S --noconfirm ripgrep"},
	{"cargo", "cargo", "cargo install ripgrep"},
}

// EnsureRipgrep returns nil if ripgrep is on PATH (possibly after a confirmed,
// successful install) and a non-nil error otherwise (declined / install failed /
// no TTY / unknown PM). The caller exits non-zero on error.
//
// Flow (D-11/D-12/D-13): probe PATH for rg → present → nil. Missing → print ALL
// labeled install commands (D-12); if the PM is unknown or stdin is not a TTY,
// return an error without prompting/installing (Pitfall 4). Otherwise prompt
// `Install ripgrep now via <manager>? [y/N]`; only a trimmed lowercase `y` runs
// the (constant) detected install at the real terminal, then re-probe PATH.
func EnsureRipgrep() error {
	if _, err := lookPath("rg"); err == nil {
		return nil // present → proceed (D-12)
	}

	mgr, cmd := detectInstaller() // D-12: detect the likely PM
	printAllInstallCommands()     // D-12: print the full labeled list

	// Unknown PM or non-interactive stdin → never prompt or install (Pitfall 4).
	if mgr == "" || !isTTY() {
		return errNotFound
	}

	fmt.Printf("\nInstall ripgrep now via %s? [y/N] ", mgr)
	sc := bufio.NewScanner(stdin)
	if !sc.Scan() || strings.ToLower(strings.TrimSpace(sc.Text())) != "y" {
		return errNotFound // decline / EOF → exit (D-13)
	}

	// Run the FIXED install command at the real terminal so sudo can prompt (D-13).
	if err := runCommand(cmd); err != nil {
		return fmt.Errorf("install failed: %w", err)
	}
	if _, err := lookPath("rg"); err != nil {
		return errors.New("ripgrep still not found after install; install it and re-run.")
	}
	return nil // success → launch (D-13)
}

// detectInstaller picks the most likely package manager by OS + PATH probing
// (Claude's discretion, D-12/D-13). It returns the label and the FIXED install
// command for the first candidate present on PATH; cargo is the universal
// fallback. Returns "","" when no known PM is found (caller exits non-zero).
func detectInstaller() (label, command string) {
	var order []pm
	switch runtime.GOOS {
	case "darwin":
		order = filterInstallers("brew", "cargo")
	default: // linux and others: prefer distro PMs, cargo as universal fallback
		order = filterInstallers("apt-get", "dnf", "pacman", "cargo")
	}
	for _, c := range order {
		if _, err := lookPath(c.bin); err == nil {
			return c.label, c.cmd
		}
	}
	return "", ""
}

// filterInstallers returns the entries of allInstallers whose bin is in bins,
// preserving the requested order. Keeps the install command strings sourced
// solely from the fixed allInstallers map (T-04-CMDI).
func filterInstallers(bins ...string) []pm {
	out := make([]pm, 0, len(bins))
	for _, b := range bins {
		for _, c := range allInstallers {
			if c.bin == b {
				out = append(out, c)
				break
			}
		}
	}
	return out
}

// printAllInstallCommands prints the friendly heading and the full labeled list
// of install commands (D-12), then the closing next-step line. Printed on every
// missing-rg path so the user always gets actionable guidance (SC-4 / UI-03).
func printAllInstallCommands() {
	fmt.Println("ripgrep (rg) not found on PATH")
	fmt.Println()
	for _, c := range allInstallers {
		fmt.Printf("  %-10s %s\n", c.label+":", c.cmd)
	}
	fmt.Println()
	fmt.Println("Install ripgrep and re-run tui-search.")
}
