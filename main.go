// Command tui-search is a terminal UI file/code search utility modeled on
// VS Code's search panel.
//
// Launch flow (D-11): the ripgrep pre-flight gate runs FIRST, entirely at the
// plain terminal BEFORE the full-screen renderer starts, so sudo / package-
// manager output is never swallowed by the alt-screen. Only once ripgrep is
// confirmed present do we resolve the config path, build the Miami-1984 Styles
// once (the single source of color — THM-01/SC-5), inject them into the root
// AppModel, and run the Bubble Tea v2 program.
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/app"
	"tui-search/internal/config"
	"tui-search/internal/preflight"
	"tui-search/internal/theme"
)

func main() {
	// Pre-flight ripgrep gate (UI-03 / D-11) — BEFORE any Bubble Tea call so
	// sudo/PM output and the [y/N] prompt reach the real terminal. On a non-nil
	// error the guidance is already printed; exit non-zero without starting the TUI.
	if err := preflight.EnsureRipgrep(); err != nil {
		fmt.Fprintln(os.Stderr, "tui-search:", err)
		os.Exit(1)
	}

	// Establish the XDG config dir seam (path only this phase; persistence is
	// Phase 4). Resolving it here keeps the path contract in front of the TUI.
	_ = config.ConfigDir()

	// Build the injected Styles once and hand them to the root model (SC-5).
	styles := theme.NewStyles(theme.Miami1984())

	// Paths seam: default to the current working directory this phase; Phase 4
	// populates the list from the workspace folders (RESEARCH Open Q1).
	p := tea.NewProgram(app.New(styles, []string{"."}))
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "tui-search:", err)
		os.Exit(1)
	}
}
