package app

import (
	"os"
	"os/exec"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// copyToClipboard is the default copyFn seam behind Ctrl+Shift+C: it writes the
// preview's text-selection to the clipboard through BOTH portable paths at once —
// OSC 52 (tea.SetClipboard — works over SSH, terminal-dependent) and a
// best-effort system clipboard tool (wl-copy/xclip/xsel/pbcopy). The two are
// idempotent duplicates of the same content, so firing both maximizes the chance
// one lands; the external tool runs OFF the Update loop inside the Cmd and its
// absence/failure is silently ignored (OSC 52 may still have worked, and a copy
// must never surface a scary error for a cosmetic miss).
func copyToClipboard(text string) tea.Cmd {
	return tea.Batch(
		tea.SetClipboard(text),
		func() tea.Msg {
			systemClipboardWrite(text)
			return nil
		},
	)
}

// clipboardTools returns the system clipboard writers to probe in order:
// inside a tmux session, `tmux load-buffer -w -` first (it sets the tmux paste
// buffer AND — with set-clipboard on — forwards to the outer terminal's system
// clipboard, covering machines with no standalone clipboard tool installed);
// then Wayland (wl-copy), the X11 pair, and macOS pbcopy. Each entry is a bare
// argv — the text travels via STDIN, never as an argument, so arbitrary
// selected content can never be interpreted as flags or shell (the same
// argv-safety discipline as openInSystemApp, T-05-13-OPEN).
func clipboardTools() [][]string {
	var tools [][]string
	if os.Getenv("TMUX") != "" {
		tools = append(tools, []string{"tmux", "load-buffer", "-w", "-"})
	}
	return append(tools,
		[]string{"wl-copy"},
		[]string{"xclip", "-selection", "clipboard"},
		[]string{"xsel", "--clipboard", "--input"},
		[]string{"pbcopy"},
	)
}

// systemClipboardWrite pipes text into the first available system clipboard
// tool. Best-effort by design: no tool found or a failed run is a silent no-op.
func systemClipboardWrite(text string) {
	for _, argv := range clipboardTools() {
		path, err := exec.LookPath(argv[0])
		if err != nil {
			continue
		}
		cmd := exec.Command(path, argv[1:]...)
		cmd.Stdin = strings.NewReader(text)
		_ = cmd.Run()
		return
	}
}
