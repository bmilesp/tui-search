// Package app holds the root Bubble Tea v2 AppModel: the 3-pane layout, focus
// state machine, window-resize fan-out, and the Phase-2 search slice (Enter →
// stream → render with epoch/cancel/spinner). It follows the v2 idiom where
// View() returns a tea.View struct (alt-screen/mouse are fields on that struct),
// NOT a string.
package app

import (
	"context"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"tui-search/internal/panes"
	"tui-search/internal/search"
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

// Model is the root application model. It owns focus, window dimensions, the
// search epoch/cancel/stream state, and a spinner; it fans resize events out to
// the child panes and routes keys by focus (search-bar typing vs results nav).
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

	// Phase 2 search slice.
	searchEpoch int                // bumped on every Enter; stamps the live run
	cancel      context.CancelFunc // cancels the in-flight rg context
	streamCh    chan tea.Msg       // current run's bounded message channel
	spinner     spinner.Model      // cyan streaming indicator (P2-D08)
	inFlight    bool               // a search is currently streaming
	paths       []string           // search roots seam (default ["."], Phase 4 fills)

	selected   search.Match // last Enter-selected match (SRCH-07)
	hasSelected bool
}

// New constructs the root Model with the injected Styles (single source of
// color) and the Paths seam (default CWD; Phase 4 supplies workspace folders).
// It builds the three pane shells, the keymap, a plain-styled help component,
// and the cyan spinner.
func New(s theme.Styles, paths []string) Model {
	h := help.New()
	// Strip the help component's own styling so the rendered text is plain; the
	// signature gradient is applied per-rune at render via GradientHelpBar (D-10).
	h.Styles = help.Styles{}
	h.ShortSeparator = " · "

	sp := spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(s.Spinner))

	if len(paths) == 0 {
		paths = []string{"."}
	}

	return Model{
		leftPct:   defaultLeftPct,
		focus:     FocusSearchBar,
		styles:    s,
		keys:      newKeyMap(),
		help:      h,
		searchbar: panes.NewSearchBar(s),
		results:   panes.NewResults(s),
		preview:   panes.NewPreview(s),
		spinner:   sp,
		paths:     paths,
	}
}

// SelectedResult returns the last match the user selected with Enter on the
// results pane (SRCH-07). Phase 3 will scroll the preview to it.
func (m Model) SelectedResult() (search.Match, bool) { return m.selected, m.hasSelected }

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// Update implements tea.Model. It handles window resize, focus cycling, the
// adjustable-split keys, quit, and the Phase-2 search slice: search-stream
// messages (with the epoch-drop stale guard), spinner ticks, and focus-routed
// keys (search-bar typing + Enter-submit vs results navigation).
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.relayout()
		return m, nil

	// --- Search-stream messages (epoch-drop guard FIRST in every case) ------
	case search.StreamReadyMsg:
		if msg.Epoch != m.searchEpoch {
			return m, nil // stale run — drop
		}
		m.streamCh = msg.Ch
		return m, search.WaitForMsg(m.streamCh)

	case search.BeginMsg:
		if msg.Epoch != m.searchEpoch {
			return m, nil
		}
		m.results.AddBegin(msg.Path)
		return m, search.WaitForMsg(m.streamCh)

	case search.MatchBatchMsg:
		if msg.Epoch != m.searchEpoch {
			return m, nil
		}
		if hitCap := m.results.AddMatches(msg.Matches); hitCap && m.cancel != nil {
			m.cancel() // SC-4: cancel rg the moment the 2000th match lands
		}
		return m, search.WaitForMsg(m.streamCh)

	case search.EndMsg:
		if msg.Epoch != m.searchEpoch {
			return m, nil
		}
		m.results.EndFile(msg.Path, msg.Matches)
		return m, search.WaitForMsg(m.streamCh)

	case search.SummaryMsg:
		if msg.Epoch != m.searchEpoch {
			return m, nil
		}
		m.results.Finish(msg.Matches)
		m.stopSearch()
		return m, nil

	case search.ErrMsg:
		if msg.Epoch != m.searchEpoch {
			return m, nil
		}
		m.results.SetError(msg.Line)
		m.stopSearch()
		return m, nil

	case spinner.TickMsg:
		if !m.inFlight {
			return m, nil // stopped — ignore stray ticks
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		m.results.SetSpinner(m.spinner.View())
		return m, cmd

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

// handleKey routes a keypress by focus: when the search bar is focused, Enter
// submits and every other key is forwarded to the query field (so `q` is
// literal — P2-D19); when the results pane is focused, nav keys drive the
// results model. Ctrl+C always quits; `q` quits only outside a focused field.
func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Ctrl+C is the unconditional quit, even inside a text field (P2-D19).
	if key.Matches(msg, m.keys.Quit) && msg.String() == "ctrl+c" {
		return m, tea.Quit
	}

	// Pane-cycle and resize work regardless of focus.
	switch {
	case key.Matches(msg, m.keys.NextPane):
		m.focus = m.focus.Next()
		return m, nil
	case key.Matches(msg, m.keys.PrevPane):
		m.focus = m.focus.Prev()
		return m, nil
	case key.Matches(msg, m.keys.WidenLeft):
		m.leftPct = clampLeftPct(m.leftPct + splitStep)
		m.relayout()
		return m, nil
	case key.Matches(msg, m.keys.NarrowLeft):
		m.leftPct = clampLeftPct(m.leftPct - splitStep)
		m.relayout()
		return m, nil
	}

	switch m.focus {
	case FocusSearchBar:
		if key.Matches(msg, m.keys.Submit) {
			return m.startSearch()
		}
		// Forward every other key to the query field so `q` is literal (P2-D19).
		cmd := m.searchbar.Update(msg)
		return m, cmd

	case FocusResults:
		switch {
		case key.Matches(msg, m.keys.MoveDown):
			m.results.MoveDown()
		case key.Matches(msg, m.keys.MoveUp):
			m.results.MoveUp()
		case key.Matches(msg, m.keys.PageDown):
			m.results.PageDown()
		case key.Matches(msg, m.keys.PageUp):
			m.results.PageUp()
		case key.Matches(msg, m.keys.GoTop):
			m.results.Home()
		case key.Matches(msg, m.keys.GoBottom):
			m.results.End()
		case key.Matches(msg, m.keys.ExpandCollapse):
			m.results.ToggleCollapse()
		case key.Matches(msg, m.keys.Submit):
			if sel, ok := m.results.SelectedMatch(); ok {
				m.selected = sel
				m.hasSelected = true
			}
		case key.Matches(msg, m.keys.Quit):
			return m, tea.Quit
		}
		return m, nil

	default: // FocusPreview — only quit is meaningful this phase.
		if key.Matches(msg, m.keys.Quit) {
			return m, tea.Quit
		}
		return m, nil
	}
}

// startSearch begins a fresh run: bump the epoch, cancel any prior context,
// reset the results to in-flight, and launch the rg stream + spinner tick.
func (m *Model) startSearch() (tea.Model, tea.Cmd) {
	m.searchEpoch++
	if m.cancel != nil {
		m.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.inFlight = true
	m.results.Reset()
	m.results.SetSpinner(m.spinner.View())

	opts := search.SearchOpts{
		Query: m.searchbar.Query(),
		Paths: m.paths,
	}
	args := search.BuildArgs(opts)
	return *m, tea.Batch(
		search.StartSearch(ctx, m.searchEpoch, args),
		m.spinner.Tick,
	)
}

// stopSearch finalizes the in-flight state (spinner off, context released) when
// a run terminates via summary or error.
func (m *Model) stopSearch() {
	m.inFlight = false
	m.results.SetSpinner("")
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	m.streamCh = nil
}

// relayout recomputes the split for the current size/leftPct and fans the inner
// dimensions out to the child panes (RESEARCH Pattern 3). Border thickness is
// already subtracted inside computeLayout (Pitfall 5). The count-header/banner
// subdivision now lives inside results.computeResultsLayout, fed resultsInnerH.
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
