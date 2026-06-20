// Command tui-search is a terminal UI file/code search utility modeled on
// VS Code's search panel.
//
// This is a placeholder entry point for Wave 0 scaffolding. The real wiring —
// the pre-TUI ripgrep gate (preflight.EnsureRipgrep, D-11) followed by
// tea.NewProgram(app.New(theme.NewStyles(theme.Miami1984()))) — is added in
// plans 03 and 04. It is intentionally minimal here so the repo compiles while
// the Wave 0 tests stay RED.
package main

import (
	"fmt"

	"tui-search/internal/app"
	"tui-search/internal/preflight"
	"tui-search/internal/theme"
)

func main() {
	// Reference each package seam so `go build` and `go vet` keep them honest
	// without invoking the unimplemented behavior. Real flow wired in plans 03/04.
	_ = preflight.EnsureRipgrep
	_ = app.New(theme.NewStyles(theme.Miami1984()))
	fmt.Println("tui-search: scaffold (Wave 0) — TUI wiring lands in plans 03/04")
}
