package panes

import "tui-search/internal/theme"

// Results is the bottom of the left column: a placeholder results-list shell.
// Search lands in Phase 2 — this phase renders only the empty-state copy
// (UI-SPEC §Copywriting Contract) inside the focused/blurred border.
type Results struct {
	styles theme.Styles
	width  int
	height int
}

// NewResults builds the results shell from the injected Styles.
func NewResults(s theme.Styles) Results {
	return Results{styles: s}
}

// SetWidth records the resize width (border already subtracted by the caller).
func (r *Results) SetWidth(w int) { r.width = w }

// SetHeight records the resize height.
func (r *Results) SetHeight(h int) { r.height = h }

// View renders the bordered results shell with its empty-state copy. Focus
// changes only the border color (D-08/D-09).
func (r Results) View(focused bool) string {
	body := r.styles.Base.Render("No search yet — type a query and press Enter.")
	style := paneStyle(r.styles, focused).Width(r.width)
	if r.height > 0 {
		style = style.Height(r.height)
	}
	return style.Render(body)
}
