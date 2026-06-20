// Package app holds the root Bubble Tea v2 AppModel: the 3-pane layout, focus
// state machine, and window-resize fan-out. It follows the v2 idiom where
// View() returns a tea.View struct (alt-screen/mouse are fields on that struct),
// NOT a string.
package app

import (
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"tui-search/internal/panes"
	"tui-search/internal/theme"
)

// Focus is the focused-pane state machine. Tab advances it
// searchbar → results → preview → searchbar; Shift+Tab reverses (SC-2, D-08).
type Focus int

const (
	FocusSearchBar Focus = iota
	FocusResults
	FocusPreview
	focusCount // sentinel — number of focusable panes
)

// Next advances focus to the following pane, wrapping around.
func (f Focus) Next() Focus { return (f + 1) % focusCount }

// Prev reverses focus to the previous pane, wrapping around.
func (f Focus) Prev() Focus { return (f + focusCount - 1) % focusCount }

// searchBarHeight is the outer height (border included) reserved for the search
// bar at the top of the left column; the results list fills the remaining left
// height. Three labeled textinput fields + the rounded border fit in this budget.
const searchBarHeight = 8

// Model is the root application model. It owns focus and window dimensions and
// fans resize events out to the child panes; the panes own their own content.
type Model struct {
	width, height int
	leftPct       int
	focus         Focus
	styles        theme.Styles
	keys          keyMap
	help          help.Model

	searchbar panes.SearchBar
	results   panes.Results
	preview   panes.Preview
}

// New constructs the root Model with the injected Styles (single source of
// color). It builds the three pane shells, the keymap, and a plain-styled help
// component (the help bar's color comes from the sunset gradient, not the help
// component's own styling — D-10).
func New(s theme.Styles) Model {
	h := help.New()
	// Strip the help component's own styling so the rendered text is plain; the
	// signature gradient is applied per-rune at render via GradientHelpBar (D-10).
	h.Styles = help.Styles{}
	h.ShortSeparator = " · "

	return Model{
		leftPct:   defaultLeftPct,
		focus:     FocusSearchBar,
		styles:    s,
		keys:      newKeyMap(),
		help:      h,
		searchbar: panes.NewSearchBar(s),
		results:   panes.NewResults(s),
		preview:   panes.NewPreview(s),
	}
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// Update implements tea.Model. It handles window resize (recompute the 30/70
// split and fan dimensions to the panes — SC-3), focus cycling (Tab/Shift+Tab —
// SC-2), the adjustable-split keys ([ / ] — D-02), and quit.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.relayout()
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, m.keys.Quit):
			return m, tea.Quit
		case key.Matches(msg, m.keys.NextPane):
			m.focus = m.focus.Next()
		case key.Matches(msg, m.keys.PrevPane):
			m.focus = m.focus.Prev()
		case key.Matches(msg, m.keys.WidenLeft):
			m.leftPct = clampLeftPct(m.leftPct + splitStep)
			m.relayout()
		case key.Matches(msg, m.keys.NarrowLeft):
			m.leftPct = clampLeftPct(m.leftPct - splitStep)
			m.relayout()
		}
	}
	return m, nil
}

// relayout recomputes the split for the current size/leftPct and fans the inner
// dimensions out to the child panes (RESEARCH Pattern 3). Border thickness is
// already subtracted inside computeLayout (Pitfall 5).
func (m *Model) relayout() {
	lay := computeLayout(m.width, m.height, m.leftPct)
	if lay.TooSmall {
		return
	}

	// Left column: search bar on top (fixed-ish), results fills the remainder.
	leftInner := lay.LeftInnerWidth
	searchInnerH := searchBarHeight - borderThickness
	resultsOuterH := lay.BodyHeight - searchBarHeight
	resultsInnerH := resultsOuterH - borderThickness
	if resultsInnerH < 1 {
		resultsInnerH = 1
	}

	m.searchbar.SetWidth(leftInner)
	m.searchbar.SetHeight(searchInnerH)
	m.results.SetWidth(leftInner)
	m.results.SetHeight(resultsInnerH)
	m.preview.SetWidth(lay.RightInnerWidth)
	m.preview.SetHeight(lay.BodyInnerHeight)

	m.help.SetWidth(m.width)
}

// View implements tea.Model. Returns a tea.View struct (v2 idiom), never a
// string. Below the min-size floor it renders the guard message; otherwise it
// composes the left column (search bar + results) beside the preview, with the
// gradient help bar underneath (SC-1, D-01/D-03/D-10).
func (m Model) View() tea.View {
	lay := computeLayout(m.width, m.height, m.leftPct)

	var content string
	if lay.TooSmall {
		content = m.styles.Base.Render("Terminal too small — resize to at least 60×15.")
	} else {
		leftCol := lipgloss.JoinVertical(
			lipgloss.Left,
			m.searchbar.View(m.focus == FocusSearchBar),
			m.results.View(m.focus == FocusResults),
		)
		body := lipgloss.JoinHorizontal(
			lipgloss.Top,
			leftCol,
			m.preview.View(m.focus == FocusPreview),
		)
		content = lipgloss.JoinVertical(lipgloss.Left, body, m.helpBar())
	}

	v := tea.NewView(content)
	v.AltScreen = true                    // v2: alt-screen is a View field
	v.MouseMode = tea.MouseModeCellMotion // v2: mouse is a View field
	return v
}

// helpBar renders the bottom help row: the Bubbles help component produces the
// plain short-help text, then GradientHelpBar paints it with the signature
// pink→purple→cyan sunset gradient (D-07/D-10). The gradient lives ONLY here.
func (m Model) helpBar() string {
	text := m.help.View(m.keys)
	return m.styles.GradientHelpBar(text, m.width)
}
