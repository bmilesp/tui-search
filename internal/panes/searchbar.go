// Package panes holds the three styled pane shells of the foundation TUI: the
// search bar, the results list, and the preview. They are SHELLS only — no
// search or preview logic (those land in Phases 2/3). Every pane consumes the
// injected theme.Styles and never references a raw color: no hex literal and no
// direct lipgloss color constructor appears in this package (SC-5 / THM-01).
package panes

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"tui-search/internal/theme"
)

// SearchBar is the top of the left column: three stacked textinput fields
// (query / include-glob / exclude-glob) with the UI-SPEC placeholders. The
// fields are non-functional this phase — only their placeholders and bold
// labels render (D-01, UI-SPEC §Copywriting Contract).
type SearchBar struct {
	styles  theme.Styles
	query   textinput.Model
	include textinput.Model
	exclude textinput.Model
	width   int
	height  int
}

// NewSearchBar builds the search-bar shell from the injected Styles. Placeholders
// match UI-SPEC exactly: "Search…", "Include: e.g. *.go src/",
// "Exclude: e.g. *_test.go vendor/".
func NewSearchBar(s theme.Styles) SearchBar {
	mk := func(placeholder string) textinput.Model {
		ti := textinput.New()
		ti.Placeholder = placeholder
		return ti
	}
	b := SearchBar{
		styles:  s,
		query:   mk("Search…"),
		include: mk("Include: e.g. *.go src/"),
		exclude: mk("Exclude: e.g. *_test.go vendor/"),
	}
	// The query field is the default sub-focus so typed keys land there (and so
	// `q` is literal, not quit — P2-D19). Sub-focus among the three fields lands
	// in Plan 03; this slice focuses query so Enter-to-search has a target.
	b.query.Focus()
	return b
}

// Query returns the trimmed query text the app submits to search.BuildArgs.
func (b SearchBar) Query() string { return strings.TrimSpace(b.query.Value()) }

// Update forwards a message (typically a typed key while the search-bar pane is
// focused) to the active query textinput so editing works and `q` stays literal
// (P2-D19). Include/exclude sub-focus + glob fields are wired in Plan 03.
func (b *SearchBar) Update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	b.query, cmd = b.query.Update(msg)
	return cmd
}

// SetWidth fans the resize width into each textinput (border already subtracted
// by the caller via computeLayout).
func (b *SearchBar) SetWidth(w int) {
	b.width = w
	inner := w - 2 // leave room for the field label/prompt padding
	if inner < 1 {
		inner = 1
	}
	b.query.SetWidth(inner)
	b.include.SetWidth(inner)
	b.exclude.SetWidth(inner)
}

// SetHeight records the allotted height for the search-bar region.
func (b *SearchBar) SetHeight(h int) { b.height = h }

// View renders the bordered search-bar shell. The border color is the ONLY thing
// that changes with focus (FocusedPane vs BlurredPane — D-08/D-09).
func (b SearchBar) View(focused bool) string {
	label := b.styles.Base.Bold(true)
	rows := lipgloss.JoinVertical(
		lipgloss.Left,
		label.Render("Query"),
		b.query.View(),
		label.Render("Include"),
		b.include.View(),
		label.Render("Exclude"),
		b.exclude.View(),
	)
	return paneStyle(b.styles, focused).Width(b.width).Render(rows)
}

// paneStyle picks the focused or blurred bordered style from the injected Styles
// (the border color is the sole focus indicator — D-08).
func paneStyle(s theme.Styles, focused bool) lipgloss.Style {
	if focused {
		return s.FocusedPane
	}
	return s.BlurredPane
}
