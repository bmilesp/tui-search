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
	"github.com/alecthomas/chroma/v2"

	"tui-search/internal/panes"
	"tui-search/internal/preview"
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
// height. Three labeled textinput fields (6 rows) + the 1-row toggle bar added in
// Plan 02-03 + the rounded border (2 rows) = 9.
const searchBarHeight = 9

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

	selected    search.Match // last Enter-selected match (SRCH-07)
	hasSelected bool

	// Phase 3 preview slice.
	previewEpoch int           // bumped on every open; stamps + stale-guards the load
	lastInnerW   int           // preview viewport inner width (truncation context)
	lastInnerH   int           // preview viewport inner height (center-on-match context)
	chromaStyle  *chroma.Style // theme-derived Chroma style, built once (SC-1); 03-02 uses it

	// startSearchFn is the rg-launch seam (defaults to search.StartSearch). Tests
	// inject a capture func so the built argv can be asserted with NO real rg
	// subprocess spawned (mirrors the search package's injectable runRG seam).
	startSearchFn func(ctx context.Context, epoch int, args []string) tea.Cmd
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
		leftPct:       defaultLeftPct,
		focus:         FocusSearchBar,
		styles:        s,
		keys:          newKeyMap(),
		help:          h,
		searchbar:     panes.NewSearchBar(s),
		results:       panes.NewResults(s),
		preview:       panes.NewPreview(s),
		spinner:       sp,
		paths:         paths,
		startSearchFn: search.StartSearch,
		// Build the theme-derived Chroma style once (mirrors how New builds the
		// spinner) and thread it into every load Cmd (SC-1). Stub until 03-02.
		chromaStyle: preview.MiamiChromaStyle(s.Theme()),
	}
}

// SelectedResult returns the last match the user selected with Enter on the
// results pane (SRCH-07). Phase 3 will scroll the preview to it.
func (m Model) SelectedResult() (search.Match, bool) { return m.selected, m.hasSelected }

// selectAndLoad is the single reusable selection→load seam (D-02): it records the
// selection, bumps previewEpoch (so a slower prior load is dropped by the
// Update-side stale guard — Pitfall 6), and returns the load tea.Cmd that reads +
// classifies the file OFF the Update loop (SC-4). Phase 6 left-click will call
// this SAME helper rather than duplicating the open path.
func (m Model) selectAndLoad(sel search.Match) (tea.Model, tea.Cmd) {
	m.selected = sel
	m.hasSelected = true
	m.previewEpoch++
	cmd := preview.LoadCmd(m.previewEpoch, sel, m.lastInnerW, m.lastInnerH, m.chromaStyle)
	return m, cmd
}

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
		if hitCap := m.results.AddMatches(msg.Matches); hitCap {
			// Killing rg means it never emits a summary line, so Finish() (the
			// only setter of the header count) would otherwise never run and the
			// header would read "0 matches" while the banner says "Showing first
			// 2000" (WR-01). Set the count to the cap now so the two agree.
			m.results.Finish(search.ResultCap)
			if m.cancel != nil {
				m.cancel() // SC-4: cancel rg the moment the 2000th match lands
			}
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

	// --- Preview load messages (epoch-drop guard FIRST, mirrors search) -------
	case preview.PreviewLoadedMsg:
		if msg.Epoch != m.previewEpoch {
			return m, nil // stale load — a newer open already supersedes it (Pitfall 6)
		}
		m.preview.Load(msg)
		return m, nil

	case preview.PreviewErrMsg:
		if msg.Epoch != m.previewEpoch {
			return m, nil // stale failed load — drop
		}
		m.preview.SetError(msg)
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
		return m.handleSearchBarKey(msg)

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
			// Open the selected result: set selection + emit the load Cmd off the
			// Update loop (SC-4). Other nav keys above fall through to `return m,nil`
			// and emit no load (D-01: load only on explicit open, never on cursor
			// movement). selectAndLoad is the single reusable seam Phase 6 left-click
			// will call too (D-02).
			if sel, ok := m.results.SelectedMatch(); ok {
				return m.selectAndLoad(sel)
			}
			return m, nil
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

// handleSearchBarKey routes a keypress while the search bar is focused (P2-D15/16):
//   - ↑/↓ move the internal sub-focus among query/include/exclude/toggle bar
//     (the PANE focus and border are unchanged — sub-focus shows via the lavender
//     label only);
//   - Alt+C/W/R flip case/word/regex from anywhere in the search bar;
//   - when the toggle bar is the sub-focus, ←/→ move among the toggles and space
//     flips the focused one;
//   - Enter submits; every other key forwards to the sub-focused textinput so the
//     right field receives input and `q` stays literal (P2-D19).
//
// Toggling a mode or editing a glob re-runs the search when a non-empty query
// exists (UI-SPEC "re-runs on change if a query exists"); otherwise the state is
// updated without searching.
func (m Model) handleSearchBarKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Submit):
		// Guard the empty query (WR-04): BuildArgs("") makes rg match every line,
		// flooding to the 2000-cap on any large tree. Mirror afterControlChange.
		return m.afterControlChange()

	case key.Matches(msg, m.keys.SubFocusDown):
		m.searchbar.NextSubFocus()
		return m, nil
	case key.Matches(msg, m.keys.SubFocusUp):
		m.searchbar.PrevSubFocus()
		return m, nil

	case key.Matches(msg, m.keys.ToggleCase):
		m.searchbar.ToggleCase()
		return m.afterControlChange()
	case key.Matches(msg, m.keys.ToggleWord):
		m.searchbar.ToggleWord()
		return m.afterControlChange()
	case key.Matches(msg, m.keys.ToggleRegex):
		m.searchbar.ToggleRegex()
		return m.afterControlChange()
	}

	// Toggle-bar sub-focus: ←/→ move among toggles, space flips the focused one.
	if m.searchbar.SubFocus() == panes.SubToggleBar {
		switch {
		case key.Matches(msg, m.keys.ExpandCollapse) && msg.String() == "left":
			m.searchbar.MoveToggleLeft()
			return m, nil
		case key.Matches(msg, m.keys.ExpandCollapse) && msg.String() == "right":
			m.searchbar.MoveToggleRight()
			return m, nil
		case key.Matches(msg, m.keys.ExpandCollapse) && msg.String() == "space":
			m.searchbar.FlipFocusedToggle()
			return m.afterControlChange()
		}
	}

	// Forward every other key to the sub-focused field so `q` is literal (P2-D19).
	// A glob edit re-runs the search when a query exists (UI-SPEC re-run on change).
	typeCmd := m.searchbar.Update(msg)
	if onGlobField(m.searchbar.SubFocus()) && m.searchbar.Query() != "" {
		launch := m.launchSearch()
		return m, tea.Batch(typeCmd, launch)
	}
	return m, typeCmd
}

// onGlobField reports whether the sub-focus is one of the two glob fields, where
// an edit should re-run the search.
func onGlobField(f panes.SubFocusPos) bool {
	return f == panes.SubInclude || f == panes.SubExclude
}

// afterControlChange re-runs the search when a non-empty query exists, else just
// keeps the updated toggle state. It is the shared tail for the toggle actions.
func (m Model) afterControlChange() (tea.Model, tea.Cmd) {
	if m.searchbar.Query() == "" {
		return m, nil // state updated; nothing to search yet
	}
	return m.rerunSearch()
}

// rerunSearch begins a fresh run and returns the (model, launch-cmd) pair for the
// tea runtime. It is the public-shaped wrapper around launchSearch used by Submit
// and the toggle actions.
func (m *Model) rerunSearch() (tea.Model, tea.Cmd) {
	launch := m.launchSearch()
	return *m, launch
}

// launchSearch bumps the epoch, cancels any prior context, resets the results to
// in-flight, builds the argv from the search bar's full toggle/glob state plus the
// Paths seam, and returns the rg stream (via the startSearchFn seam) + spinner
// tick batch (P2-D16 re-run on change; SRCH-03/04/05/08/09 threaded here).
func (m *Model) launchSearch() tea.Cmd {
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
		Query:         m.searchbar.Query(),
		CaseSensitive: m.searchbar.CaseSensitive(),
		WholeWord:     m.searchbar.WholeWord(),
		Regex:         m.searchbar.Regex(),
		Includes:      m.searchbar.Includes(),
		Excludes:      m.searchbar.Excludes(),
		Paths:         m.paths,
	}
	args := search.BuildArgs(opts)
	return tea.Batch(
		m.startSearchFn(ctx, m.searchEpoch, args),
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
	// Stash the preview's inner dims so a later open's load Cmd knows the
	// truncation width + centering height (the load runs off Update, so it cannot
	// read the layout itself).
	m.lastInnerW = lay.RightInnerWidth
	m.lastInnerH = lay.BodyInnerHeight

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
