// Command tui-search is a terminal UI file/code search utility modeled on
// VS Code's search panel.
//
// Launch flow: build the Miami-1984 Styles once (the single source of color —
// THM-01/SC-5), inject them into the root AppModel, and run the Bubble Tea v2
// program. The pre-TUI ripgrep gate (preflight.EnsureRipgrep, D-11) is wired in
// front of tea.NewProgram by plan 04; its seam is referenced below so the build
// stays honest until then.
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/app"
	"tui-search/internal/preflight"
	"tui-search/internal/theme"
)

func main() {
	// Plan 04 inserts the ripgrep pre-flight gate here, BEFORE the full-screen
	// renderer starts (D-11): if preflight.EnsureRipgrep() returns an error, print
	// guidance and exit non-zero. Referenced now to keep the seam compiled.
	_ = preflight.EnsureRipgrep

	// Build the injected Styles once and hand them to the root model (SC-5).
	styles := theme.NewStyles(theme.Miami1984())

	p := tea.NewProgram(app.New(styles))
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "tui-search:", err)
		os.Exit(1)
	}
}
