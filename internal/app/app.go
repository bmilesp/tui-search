// Package app holds the root Bubble Tea v2 AppModel: the 3-pane layout, focus
// state machine, window-resize fan-out, and the Phase-2 search slice (Enter →
// stream → render with epoch/cancel/spinner). It follows the v2 idiom where
// View() returns a tea.View struct (alt-screen/mouse are fields on that struct),
// NOT a string.
package app

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"

	"tui-search/internal/panes"
	"tui-search/internal/preview"
	"tui-search/internal/replace"
	"tui-search/internal/search"
	"tui-search/internal/theme"
	"tui-search/internal/workspace"
)

// saveDebounceInterval is the idle window after a keystroke before the
// debounced workspace save fires (D-10, ~250ms — RESEARCH Pattern 2 / A5).
const saveDebounceInterval = 250 * time.Millisecond

// saveDebounceMsg is the deferred-save signal armed by scheduleSave; its token
// is checked against the model's latest saveToken so a stale tick (superseded
// by a newer keystroke) is dropped without writing (D-10, mirrors searchEpoch).
type saveDebounceMsg struct{ token int }

// saveOKMsg / saveErrMsg report the outcome of an atomic workspace write that
// ran off the Update loop (RESEARCH Pattern 2). saveErrMsg surfaces a transient
// status notice; saveOKMsg clears it.
type (
	saveOKMsg  struct{}
	saveErrMsg struct{ err error }
)

// deriveDebounceMsg is the deferred replace-derive signal armed by scheduleDerive;
// its epoch is checked against the model's latest replaceEpoch so a stale tick
// (superseded by a newer replace keystroke) is dropped without recomputing
// (D-02 / Pitfall 6, mirrors saveDebounceMsg).
type deriveDebounceMsg struct{ epoch int }

// modalKind is the modal-kind discriminator (RESEARCH OQ2 — RESOLVED): it
// generalizes the Phase 4 single modalOpen bool so the folders dialog and the
// Phase 5 confirm dialog share ONE capture-routing precedent without duplicating
// the FSM. Exactly one modal (or none) owns input at a time; handleKey routes the
// capture for the active kind BEFORE the pane-cycle switch.
type modalKind int

const (
	modalNone    modalKind = iota // no modal — keys route to the panes
	modalFolders                  // the folders dialog owns input (Phase 4, D-01)
	modalConfirm                  // the Confirm Replace dialog owns input (Phase 5, RPL-05)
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

// replaceRowHeight is the extra outer height the search-bar region needs when the
// replace field is open: 1 row for its lavender label + 1 row for the textinput
// (D-01). Added to searchBarHeight in relayout when ReplaceOpen() is true.
const replaceRowHeight = 2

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
	paths       []string           // search roots, seeded from ws.Folders (no CWD default, D-04)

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

	// Phase 4 workspace-persistence slice.
	modal        modalKind          // which modal (if any) owns input (capture FSM, D-01 / OQ2)
	foldersModal panes.FoldersModal // the folders dialog overlay
	configDir    string             // workspace config dir (Save target seam)
	corrupt      bool               // set by Plan 03 when Load found a corrupt file (D-09); false here
	saveToken    int                // debounce token; stale saveDebounceMsg dropped (D-10)
	statusMsg    string             // transient notice (save error / corrupt) above the help bar (OQ-3)

	// saveFn is the atomic-write seam (defaults to workspace.Save). Tests inject a
	// spy so save-trigger behavior is asserted with NO disk write (mirrors
	// startSearchFn). Both save paths — debounced typing (D-10) and immediate
	// discrete actions (D-11) — funnel through this single writer (PERS-01).
	saveFn func(dir string, ws workspace.Workspace) error

	// Phase 5 replace-engine slice.
	replaceEpoch int                 // bumped on every derive; stamps + stale-guards the batch (D-02)
	latestEdits  []replace.FileEdits // the most recent derive result (consumed by apply)
	confirmModal panes.ConfirmModal  // the Confirm Replace dialog overlay (RPL-05/D-03)

	// readFileFn is the file-read seam used by the off-loop derive Cmd (defaults to
	// os.ReadFile). Tests inject an in-memory map so the derive computes against
	// fixtures with NO disk read and NO rg subprocess (mirrors startSearchFn/saveFn).
	readFileFn func(path string) ([]byte, error)

	// applyFn is the destructive-write seam (defaults to replace.ApplyBatch). It is
	// the SINGLE commit point: nothing here is called until the user confirms with
	// Enter in the Confirm Replace modal (RPL-05/D-03). Tests inject a spy so the
	// confirm-gate property (no write before Enter) is asserted with NO disk write,
	// mirroring saveFn/startSearchFn/readFileFn.
	applyFn func(files []replace.FileEdits) replace.ReplaceDoneMsg
}

// confirmOpen reports whether the Confirm Replace modal currently owns input.
func (m Model) confirmOpen() bool { return m.modal == modalConfirm }

// New constructs the root Model with the injected Styles (single source of
// color), the loaded Workspace, its config dir (the Save target seam), and the
// corrupt flag. It seeds the search paths directly from ws.Folders — NO implicit
// CWD default (D-04): an empty workspace means no search scope, never the CWD.
// It restores the searchbar's last-search state (query/globs/toggles — D-06),
// seeds the folders modal with the re-validated folders so the first open already
// reflects missing flags (D-08), and surfaces the corrupt-config notice on the
// status line (D-09). It builds the three pane shells, the keymap, a plain-styled
// help component, and the cyan spinner.
func New(s theme.Styles, ws workspace.Workspace, dir string, corrupt bool) Model {
	h := help.New()
	// Strip the help component's own styling so the rendered text is plain; the
	// signature gradient is applied per-rune at render via GradientHelpBar (D-10).
	h.Styles = help.Styles{}
	h.ShortSeparator = " · "

	sp := spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(s.Spinner))

	// Restore the searchbar's last-search state (D-06). The searchbar defaults to
	// all-false toggles, so a false value needs no call; a true value flips the
	// corresponding toggle once. Includes/Excludes restore as a space-joined string.
	sb := panes.NewSearchBar(s)
	sb.SetQuery(ws.LastSearch.Query)
	sb.SetInclude(strings.Join(ws.LastSearch.Includes, " "))
	sb.SetExclude(strings.Join(ws.LastSearch.Excludes, " "))
	if ws.LastSearch.Case {
		sb.ToggleCase()
	}
	if ws.LastSearch.Word {
		sb.ToggleWord()
	}
	if ws.LastSearch.Regex {
		sb.ToggleRegex()
	}

	// Seed the folders modal with the re-validated restored folders so the first
	// modal-open already reflects missing flags (D-08).
	fm := panes.NewFoldersModal(s)
	fm.SetFolders(workspace.ReValidate(ws.Folders))

	// The Confirm Replace dialog overlay (RPL-05/D-03) — the same render/centering
	// discipline as the folders modal; the app populates its summary on replace-all.
	cm := panes.NewConfirmModal(s)

	// Surface the corrupt-config notice on the status line (D-09); rendered in the
	// AccentCyan warning style above the help bar by the View code (OQ-3).
	var status string
	if corrupt {
		status = "workspace file was unreadable — backed up to default.toml.bak and reset to defaults"
	}

	return Model{
		leftPct:   defaultLeftPct,
		focus:     FocusSearchBar,
		styles:    s,
		keys:      newKeyMap(),
		help:      h,
		searchbar: sb,
		results:   panes.NewResults(s),
		preview:   panes.NewPreview(s),
		spinner:   sp,
		// Seed search paths from the modal's FolderPaths() — the SINGLE source of
		// truth for folder scope (WR-03). snapshotWorkspace and the modal-driven
		// reseed both read FolderPaths(), so seeding m.paths from the same origin
		// keeps search scope and persisted scope from diverging at launch. The modal
		// was seeded above from the re-validated restored folders; FolderPaths()
		// drops the runtime missing flag, yielding the same path slice with no CWD
		// fallback (D-04).
		paths:         fm.FolderPaths(),
		startSearchFn: search.StartSearch,
		// Build the theme-derived Chroma style once (mirrors how New builds the
		// spinner) and thread it into every load Cmd (SC-1).
		chromaStyle: preview.MiamiChromaStyle(s.Theme()),

		// Phase 4: the folders modal + the single atomic save writer (PERS-01).
		// configDir is the caller-supplied XDG seam; saveFn defaults to
		// workspace.Save and is overridden by a spy in tests.
		foldersModal: fm,
		configDir:    dir,
		corrupt:      corrupt,
		statusMsg:    status,
		saveFn:       workspace.Save,

		// Phase 5: the off-loop derive reads files through this seam (default
		// os.ReadFile); tests override it with an in-memory fixture map. The confirm
		// modal overlay + the single destructive-write seam (default replace.ApplyBatch)
		// — apply is the one commit point fired ONLY on Enter in the confirm modal.
		readFileFn:   os.ReadFile,
		confirmModal: cm,
		applyFn:      replace.ApplyBatch,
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

// Init implements tea.Model. It auto-runs the restored search on launch ONLY
// when folders AND a non-empty query both exist (D-07): the user explicitly
// added those folders and ran that query in a prior session, so restoring their
// own state is the intended behavior. With empty folders or an empty query it
// returns nil — no implicit-CWD search, no stale query against unexpected roots.
func (m Model) Init() tea.Cmd {
	if len(m.paths) > 0 && m.searchbar.Query() != "" {
		return m.launchSearch()
	}
	return nil
}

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

	// --- Workspace save messages (token-drop guard mirrors searchEpoch) -------
	case saveDebounceMsg:
		if msg.token != m.saveToken {
			return m, nil // a newer keystroke superseded this tick — drop (D-10)
		}
		return m, m.saveNow()

	case saveOKMsg:
		m.statusMsg = "" // a clean write clears any prior notice
		return m, nil

	case saveErrMsg:
		m.statusMsg = "save failed: " + msg.err.Error() // transient notice (OQ-3)
		return m, nil

	// --- Replace derive messages (epoch-drop guard FIRST, mirrors search) ------
	case deriveDebounceMsg:
		if msg.epoch != m.replaceEpoch {
			return m, nil // a newer replace keystroke superseded this tick — drop (D-02)
		}
		return m, m.deriveNow(msg.epoch)

	case replace.ReplaceBatchMsg:
		if msg.Epoch != m.replaceEpoch {
			return m, nil // stale debounced derive — drop (Pitfall 6 / T-05-04)
		}
		if msg.Blocked {
			// D-05: the pattern cannot compile in Go RE2 → replace is blocked while
			// search keeps working. Surface the status copy and leave the diff/preview
			// untouched (no SetDiff).
			m.statusMsg = "replace not supported for this pattern — search still works"
			return m, nil
		}
		m.statusMsg = "" // a clean derive clears any prior block notice
		m.latestEdits = msg.PerFile
		m.results.SetDiff(msg.PerFile)
		// D-10: refresh the preview for the selected match so the right pane mirrors
		// the inline diff context. Only when a match is already selected.
		if m.hasSelected {
			return m.selectAndLoad(m.selected)
		}
		return m, nil

	case replace.ReplaceDoneMsg:
		// Apply finished (RPL-07): surface the outcome on the status line with the
		// UI-SPEC copy. The success notice names the undo key so the user always knows
		// the batch is reversible (RPL-06); skip notices report TOCTOU/binary files so
		// "skip-and-report" is never silent (D-11/D-14).
		m.statusMsg = applyStatus(msg)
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

	// --- Native mouse (D-16): click-to-focus, click-to-reveal-replace, wheel ----
	// Both delegate to handleMouse, which uses the pure paneAt geometry helper to
	// map the cell coordinate onto a pane. Mouse input only moves focus / reveals
	// the replace row / scrolls — it never opens a modal or fires apply (T-05-11).
	case tea.MouseClickMsg:
		return m.handleMouse(msg)
	case tea.MouseWheelMsg:
		return m.handleMouse(msg)
	}
	return m, nil
}

// handleKey routes a keypress by focus: when the search bar is focused, Enter
// submits and every other key is forwarded to the query field (so `q` is
// literal — P2-D19); when the results pane is focused, nav keys drive the
// results model. Ctrl+C always quits; `q` quits only outside a focused field.
func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Quit FLUSHES the pending debounced save before exit so a half-typed query
	// survives an immediate quit (D-10 / Pitfall 3 / OQ-2 / T-04-11). BOTH quit
	// keys route through the same flush (WR-01): ctrl+c is the unconditional quit
	// even inside a text field (P2-D19) and even while the modal is open, while
	// the bare `q` quits only outside a focused text field (so it stays literal
	// while typing a query). The flush runs the write synchronously and surfaces a
	// failure to stderr rather than via a status message that tea.Quit would tear
	// down before rendering (WR-02). This must stay the very first branch.
	if msg.String() == "ctrl+c" || (key.Matches(msg, m.keys.Quit) && !inTextField(m.focus)) {
		return m, tea.Sequence(m.quitFlush(), tea.Quit)
	}

	// Modal capture: while a modal owns input it swallows every key except the
	// ctrl+c above and its own action/nav keys — routed by modal kind (OQ2) BEFORE
	// the pane-cycle switch so Tab/q/search keys never leak to the panes behind it
	// (Pitfall 4). The confirm modal is the destructive gate: it captures EVERY key
	// except ctrl+c (handled above) and esc (cancel), and Enter commits.
	switch m.modal {
	case modalFolders:
		return m.handleModalKey(msg)
	case modalConfirm:
		return m.handleConfirmKey(msg)
	}

	// Open the folders modal from anywhere (focus-independent): re-validate the
	// stored folders so missing ones are flagged on open (D-08), then capture.
	if key.Matches(msg, m.keys.OpenFolders) && !inTextField(m.focus) {
		m.foldersModal.SetFolders(workspace.ReValidate(m.foldersModal.FolderPaths()))
		m.modal = modalFolders
		return m, nil
	}

	// Reveal/toggle the replace row (D-01 AMENDED). RevealReplace is bound to
	// `ctrl+h` — a NON-printable chord — so unlike the removed bare-`r` open it is
	// safe to handle focus-INDEPENDENTLY: it never collides with typing a literal
	// character into a focused field (D-15). Tab also reaches the replace field once
	// it is open (SubReplace joins the sub-focus cycle), and a mouse click on the
	// collapsed row reveals it (D-16) — all three share the revealReplace() seam.
	if key.Matches(msg, m.keys.RevealReplace) {
		return m.revealReplace()
	}

	// Pane-cycle works regardless of focus (Tab/Shift+Tab are non-printable chords).
	// WidenLeft/NarrowLeft are bound to `]`/`[` — their original Phase 2 split-resize
	// role, restored by D-17 AMENDED. Because `[`/`]` are PRINTABLE they must fire
	// ONLY when a non-input pane owns input (D-15): a focused text field captures them
	// as literal text in handleSearchBarKey before this point would matter, but they
	// are gated here on !inTextField for defensiveness and to keep the routing rule
	// explicit.
	switch {
	case key.Matches(msg, m.keys.NextPane):
		m.focus = m.focus.Next()
		return m, nil
	case key.Matches(msg, m.keys.PrevPane):
		m.focus = m.focus.Prev()
		return m, nil
	case key.Matches(msg, m.keys.WidenLeft) && !inTextField(m.focus):
		m.leftPct = clampLeftPct(m.leftPct + splitStep)
		m.relayout()
		return m, nil
	case key.Matches(msg, m.keys.NarrowLeft) && !inTextField(m.focus):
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
		case key.Matches(msg, m.keys.ExcludeMatch):
			// RPL-04 / D-09: toggle the focused match out of (or back into) the
			// replace batch. Excluded rows stay visible struck+faint; no re-derive is
			// needed — the projection drops them at apply time.
			m.results.ExcludeMatch()
		case key.Matches(msg, m.keys.ExcludeFile):
			m.results.ExcludeFile()
		case key.Matches(msg, m.keys.ReplaceAll) && m.searchbar.ReplaceOpen():
			// Replace-all CTA (RPL-05/D-03): when the replace field is open, Enter on
			// the results pane is the destructive CTA — it gathers the included edit
			// set (Task 2 projection) and opens the mandatory Confirm Replace modal.
			// NO write happens here; apply fires ONLY on Enter inside that modal.
			return m.openConfirm()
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
			// Quit (`q` outside a text field) is handled by the flush branch at the
			// top of handleKey (WR-01) — no bare tea.Quit here, or it would skip the
			// pending-save flush.
		}
		return m, nil

	default: // FocusPreview — quit is handled by the flush branch at the top of
		// handleKey (WR-01); nothing else is meaningful this phase.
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
	// Continuous query/glob typing ARMS the debounced save (D-10) — discrete
	// actions are never debounced, only continuous text is.
	typeCmd := m.searchbar.Update(msg)

	// Typing in the replace field ARMS the debounced derive (D-02): the inline diff
	// recomputes ~250ms after the last keystroke, epoch-guarded so a stale derive is
	// dropped. The replace text is not persisted, so no save is armed here.
	if m.searchbar.SubFocus() == panes.SubReplace {
		derive := m.scheduleDerive()
		return m, tea.Batch(typeCmd, derive)
	}

	save := m.scheduleSave()
	if onGlobField(m.searchbar.SubFocus()) && m.searchbar.Query() != "" {
		launch := m.launchSearch()
		return m, tea.Batch(typeCmd, launch, save)
	}
	return m, tea.Batch(typeCmd, save)
}

// onGlobField reports whether the sub-focus is one of the two glob fields, where
// an edit should re-run the search.
func onGlobField(f panes.SubFocusPos) bool {
	return f == panes.SubInclude || f == panes.SubExclude
}

// applyStatus composes the post-apply status-line copy from a ReplaceDoneMsg
// (UI-SPEC §Copywriting). The success line always names the undo key (RPL-06); when
// TOCTOU or binary skips occurred they are appended so skip-and-report is never
// silent (D-11/D-14). Counts singularize the file word at 1.
func applyStatus(done replace.ReplaceDoneMsg) string {
	fileWord := "files"
	if done.OK == 1 {
		fileWord = "file"
	}
	status := fmt.Sprintf("replaced %d %s · u to undo", done.OK, fileWord)
	if n := len(done.SkippedTOCTOU); n > 0 {
		status += fmt.Sprintf(" · skipped %d changed on disk", n)
	}
	if n := len(done.SkippedBinary); n > 0 {
		status += fmt.Sprintf(" · skipped %d binary/non-text", n)
	}
	return status
}

// inTextField reports whether a typed letter (e.g. `f`) should be literal text
// rather than an app command. The search bar hosts textinput fields, so `f`
// there types a character; from the results/preview panes `f` opens the modal.
func inTextField(f Focus) bool { return f == FocusSearchBar }

// handleModalKey routes a keypress while the folders modal owns input (the
// capture state — Pitfall 4). The add-folder textinput is the active input
// surface, so the only keys consumed as commands here are ones that can NEVER
// be literal path text: Esc closes; the bare arrow keys (up/down) navigate the
// folder list; the delete key removes the selected folder and saves immediately
// (D-11); Enter validates+adds and saves immediately (D-11). Crucially the
// result-pane bindings (MoveUp/MoveDown alias j/k, RemoveFolder = bare x) are
// NOT reused here — they would shadow ordinary path characters and `x` would
// destructively remove a folder mid-type (CR-01). Every OTHER key forwards to
// the modal's add input so Tab is suggestion-accept (NOT pane-cycle) and j/k/x
// type literally. Folder add/remove re-seed m.paths so a later search uses the
// updated scope.
func (m Model) handleModalKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case msg.String() == "esc":
		m.modal = modalNone
		return m, nil

	// delete is not a literal path character, so it is safe to consume as the
	// remove command while the add input owns text (CR-01).
	case msg.String() == "delete":
		if m.foldersModal.RemoveSelected() {
			m.paths = m.foldersModal.FolderPaths()
			return m, m.saveNow() // immediate, never debounced (D-11)
		}
		return m, nil

	// Match the bare arrow keys explicitly rather than reusing MoveUp/MoveDown
	// (which alias j/k); j and k must fall through to the add input as text (CR-01).
	case msg.String() == "up":
		m.foldersModal.MoveUp()
		return m, nil
	case msg.String() == "down":
		m.foldersModal.MoveDown()
		return m, nil

	case key.Matches(msg, m.keys.Submit):
		if m.foldersModal.AddCurrent() {
			m.paths = m.foldersModal.FolderPaths()
			return m, m.saveNow() // immediate (D-11)
		}
		return m, nil // invalid path → inline error already set, no save
	}

	// Every other key (incl. Tab for suggestion-accept) goes to the add input.
	cmd := m.foldersModal.Update(msg)
	return m, cmd
}

// revealReplace is the single reveal+focus seam for the replace row (D-01 AMENDED),
// shared by Ctrl+H (handleKey) and a mouse click on the collapsed row (handleMouse,
// D-16). It toggles the replace field open/closed and relays out the search-bar
// region (its height changes by replaceRowHeight). On OPEN it focuses the search
// bar and sub-focuses the replace field so it is immediately ready for typing
// (reveal+focus), and kicks an initial derive when matches are present so the
// inline diff appears as soon as a replacement is typed. On CLOSE it clears the
// inline diff (back to the Phase 2 match render) — mirroring the removed bare-`r`
// block's behavior exactly so nothing about the toggle semantics changed, only its
// trigger.
func (m Model) revealReplace() (tea.Model, tea.Cmd) {
	m.searchbar.ToggleReplace()
	m.relayout()
	if !m.searchbar.ReplaceOpen() {
		// Closing replace clears the inline diff so the results return to the Phase 2
		// match render and no stale diff lingers.
		m.results.SetDiff(nil)
		m.latestEdits = nil
		return m, nil
	}
	// Reveal+focus: land focus on the search bar with the replace field active so the
	// user can type immediately (D-01 amended "revealed/focused by Tab/click/Ctrl+H").
	m.focus = FocusSearchBar
	m.searchbar.FocusReplace()
	if m.results.MatchRowCount() > 0 {
		return m, m.scheduleDerive()
	}
	return m, nil
}

// openConfirm gathers the included edit set (the Task-2 projection over the latest
// derive) and opens the mandatory Confirm Replace modal (RPL-05/D-03). It is the
// pre-commit gate: it computes blast radius (match + file counts) and the pre-known
// binary skip count and hands them to the modal — but writes NOTHING. With no
// included edits it is a no-op (nothing to confirm). The TOCTOU count is only known
// at apply time (a file may change between here and Enter), so the modal surfaces 0
// pre-apply; the post-apply status reports any actual TOCTOU skips (D-11).
func (m Model) openConfirm() (tea.Model, tea.Cmd) {
	included := m.results.IncludedFileEdits(m.latestEdits)
	matchCount := 0
	for _, fe := range included {
		matchCount += len(fe.Edits)
	}
	if matchCount == 0 {
		return m, nil // nothing toggled in — no confirm, no write
	}
	m.confirmModal.SetSummary(matchCount, len(included), 0, 0)
	m.modal = modalConfirm
	return m, nil
}

// handleConfirmKey routes a keypress while the Confirm Replace modal owns input —
// the destructive gate (RPL-05/D-03). It CAPTURES every key (the modal swallows
// ordinary input so nothing leaks to the panes behind it) and recognizes exactly
// two commands: esc cancels with NO write, and Enter commits via the applyFn seam.
// ctrl+c is handled by the unconditional quit branch at the top of handleKey before
// this is ever reached, so it never needs handling here.
func (m Model) handleConfirmKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case msg.String() == "esc":
		m.modal = modalNone // cancel — never destroy data silently
		return m, nil
	case key.Matches(msg, m.keys.Submit):
		// The single commit point (D-03): close the modal and fire apply OFF the
		// Update loop via applyFn. The included projection is recomputed here so the
		// applied set is exactly what the confirm summarized.
		m.modal = modalNone
		return m, m.applyNow()
	}
	// Every other key is swallowed (captured) — no leak, no write.
	return m, nil
}

// applyNow returns the destructive-write Cmd (OFF the Update loop). It projects the
// latest derive down to the included edit set (RPL-04) and runs it through the
// applyFn seam (default replace.ApplyBatch), which enforces the per-file binary
// (D-14) / TOCTOU (D-11) gates and the atomic permission-preserving write (RPL-07)
// on the SAME edits the preview rendered (RPL-03). The result ReplaceDoneMsg is
// surfaced on the status line.
func (m Model) applyNow() tea.Cmd {
	included := m.results.IncludedFileEdits(m.latestEdits)
	fn := m.applyFn
	return func() tea.Msg {
		return fn(included)
	}
}

// scheduleSave arms a debounced workspace save: it bumps the token, captures it,
// and returns a tea.Tick that fires after the idle window. Only the latest token
// actually writes — a newer keystroke supersedes an in-flight tick (D-10).
func (m *Model) scheduleSave() tea.Cmd {
	m.saveToken++
	tok := m.saveToken
	return tea.Tick(saveDebounceInterval, func(time.Time) tea.Msg {
		return saveDebounceMsg{token: tok}
	})
}

// scheduleDerive arms a debounced replace derive: it bumps the epoch, captures it,
// and returns a tea.Tick that fires after the idle window. Only the latest epoch
// actually recomputes — a newer replace keystroke supersedes an in-flight tick
// (D-02, mirrors scheduleSave exactly).
func (m *Model) scheduleDerive() tea.Cmd {
	m.replaceEpoch++
	ep := m.replaceEpoch
	return tea.Tick(saveDebounceInterval, func(time.Time) tea.Msg {
		return deriveDebounceMsg{epoch: ep}
	})
}

// deriveNow returns the OFF-LOOP derive Cmd (D-02 / T-05-06): it gathers the
// distinct match-file paths from the results set, captures the current pattern +
// replacement state (read in the Update body — pure values), then in the returned
// closure reads each file via the readFileFn seam, compiles the pattern once, and
// derives the per-file []udiff.Edit. ALL file reads and the derive run inside the
// closure, never in Update. A compile error yields a Blocked ReplaceBatchMsg (D-05)
// rather than an error; otherwise it emits the per-file edits stamped with epoch.
func (m Model) deriveNow(epoch int) tea.Cmd {
	paths := m.results.MatchPaths()
	query := m.searchbar.Query()
	regexOn := m.searchbar.Regex()
	caseSensitive := m.searchbar.CaseSensitive()
	replStr := m.searchbar.Replacement()
	repl := []byte(replStr)
	read := m.readFileFn

	// D-18: an EMPTY replacement is NOT "replace the match with the empty string /
	// delete it". When the replace row is open but the field is empty, the results
	// list shows the existing search matches as plain rows (no diff) — the inline
	// [old][new] diff only appears once a NON-EMPTY replacement is typed. So a blank
	// replacement derives NO edits: emit an empty PerFile so the ReplaceBatchMsg
	// handler clears any prior diff (SetDiff(nil)) and apply never produces
	// delete-edits.
	if replStr == "" {
		return func() tea.Msg {
			return replace.ReplaceBatchMsg{Epoch: epoch, PerFile: nil}
		}
	}

	return func() tea.Msg {
		re, err := replace.CompilePattern(query, regexOn, caseSensitive)
		if err != nil {
			// D-05: uncompilable pattern → block replace, keep search working.
			return replace.ReplaceBatchMsg{Epoch: epoch, Blocked: true, BlockMsg: err.Error()}
		}
		// literal=!regexOn: in literal mode the replacement is spliced verbatim (a
		// literal $ survives); in regex mode re.Expand handles $1/${name} (D-04).
		literal := !regexOn
		var perFile []replace.FileEdits
		for _, path := range paths {
			b, rerr := read(path)
			if rerr != nil {
				continue // unreadable file — skip from the preview batch
			}
			edits, derr := replace.DeriveEdits(b, re, repl, literal)
			if derr != nil || len(edits) == 0 {
				continue
			}
			perFile = append(perFile, replace.FileEdits{
				Path:  path,
				Edits: edits,
				Hash:  replace.Hash(b), // captured for the Plan 03 TOCTOU re-check (D-11)
			})
		}
		return replace.ReplaceBatchMsg{Epoch: epoch, PerFile: perFile}
	}
}

// snapshotWorkspace builds a Workspace value from the current model state. It is
// called in the Update body (it reads model state); the actual write runs in the
// tea.Cmd saveNow returns (I/O off the Update loop — RESEARCH Pattern 2). The
// runtime "missing" flag is NOT persisted — only FolderPaths() (T-04-10).
func (m Model) snapshotWorkspace() workspace.Workspace {
	return workspace.Workspace{
		Version: 1,
		Folders: m.foldersModal.FolderPaths(),
		Theme:   "miami-1984",
		LastSearch: workspace.LastSearch{
			Query:    m.searchbar.Query(),
			Includes: m.searchbar.Includes(),
			Excludes: m.searchbar.Excludes(),
			Case:     m.searchbar.CaseSensitive(),
			Word:     m.searchbar.WholeWord(),
			Regex:    m.searchbar.Regex(),
		},
	}
}

// saveNow snapshots the current state (in the Update body) and returns a tea.Cmd
// that writes it atomically through the single saveFn writer, OFF the Update
// loop. Both the debounced (D-10) and immediate (D-11) paths reach the one
// writer here (PERS-01). Used by the quit-flush sequence too (OQ-2).
func (m Model) saveNow() tea.Cmd {
	ws := m.snapshotWorkspace()
	dir := m.configDir
	fn := m.saveFn
	return func() tea.Msg {
		if err := fn(dir, ws); err != nil {
			return saveErrMsg{err: err}
		}
		return saveOKMsg{}
	}
}

// quitFlush is the save Cmd used on the quit path (WR-01/WR-02). It mirrors
// saveNow — snapshotting in the Update body and writing through the single saveFn
// off the loop — but it does NOT return a saveErrMsg, because the tea.Quit that
// follows in the sequence tears the program down before any Update could render
// it (WR-02). Instead a failed final flush is reported to stderr, mirroring
// main.go's preflight pattern, so the user is never silently told nothing while
// the half-typed state is lost (CLAUDE.md "never destroy data silently"). It
// returns a nil-message Cmd so the sequence proceeds to tea.Quit either way.
func (m Model) quitFlush() tea.Cmd {
	ws := m.snapshotWorkspace()
	dir := m.configDir
	fn := m.saveFn
	return func() tea.Msg {
		if err := fn(dir, ws); err != nil {
			fmt.Fprintf(os.Stderr, "tui-search: could not save workspace on quit: %v\n", err)
		}
		return nil
	}
}

// afterControlChange re-runs the search when a non-empty query exists, else just
// keeps the updated toggle state. It is the shared tail for the toggle actions.
// A toggle flip is a discrete deliberate action, so it saves IMMEDIATELY (D-11),
// never debounced — batched alongside any re-run.
func (m Model) afterControlChange() (tea.Model, tea.Cmd) {
	save := m.saveNow()
	if m.searchbar.Query() == "" {
		return m, save // state updated; nothing to search yet, but persist the flip
	}
	mdl, launch := m.rerunSearch()
	return mdl, tea.Batch(launch, save)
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
	// D-04 / Pitfall 1: an empty workspace must NEVER spawn rg — rg with no path
	// operand searches the CWD recursively, silently reintroducing the implicit-
	// CWD root D-04 removes. Short-circuit before building argv and show the
	// add-a-folder prompt instead (T-04-09).
	if len(m.paths) == 0 {
		m.results.ShowEmptyPrompt()
		return nil
	}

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
	// When the replace field is open it adds 2 rows (label + input) under the query
	// (D-01), so the search-bar region grows and the results region shrinks.
	leftInner := lay.LeftInnerWidth
	sbHeight := searchBarHeight
	if m.searchbar.ReplaceOpen() {
		sbHeight += replaceRowHeight
	}
	searchInnerH := sbHeight - borderThickness
	resultsOuterH := lay.BodyHeight - sbHeight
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

	// Size the folders + confirm modals against the full terminal width (they center
	// over the whole frame); each pane clamps to min(width-8, 72) internally.
	m.foldersModal.SetWidth(m.width)
	m.foldersModal.SetHeight(m.height)
	m.confirmModal.SetWidth(m.width)
	m.confirmModal.SetHeight(m.height)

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

		// Compose the bottom band FIRST (help bar, plus the optional transient status
		// notice above it) so its true line count is known, then size the body to fill
		// exactly the remaining rows (FIX A): the whole frame must equal m.height so the
		// menu/status bar is ALWAYS visible. relayout already sizes the panes to
		// BodyHeight (= h - helpBarHeight); when a status notice adds a second bottom row
		// the body is clamped one row shorter here so nothing overflows off the bottom.
		bottom := m.helpBar()
		if m.statusMsg != "" {
			// Transient save-error / corrupt notice rendered above the help bar in
			// the AccentCyan warning style (OQ-3; reuses ModalError's accent role).
			bottom = lipgloss.JoinVertical(lipgloss.Left, m.styles.ModalError.Render(m.statusMsg), bottom)
		}
		bottomH := lipgloss.Height(bottom)
		bodyH := m.height - bottomH
		if bodyH < 1 {
			bodyH = 1
		}
		// Pin the body to exactly bodyH rows (truncating any free-flow overshoot and
		// padding a short body) so body + bottom == m.height precisely.
		body = lipgloss.NewStyle().Height(bodyH).MaxHeight(bodyH).Render(body)
		content = lipgloss.JoinVertical(lipgloss.Left, body, bottom)

		// Overlay the active modal centered over the composed body when open
		// (RESEARCH Pattern 1). lipgloss.Place replaces the frame with the centered
		// modal-on-whitespace; the panes behind are hidden, not dimmed. The confirm
		// modal uses the SAME centering as the folders modal (OQ2 — shared precedent).
		switch m.modal {
		case modalFolders:
			content = lipgloss.Place(
				m.width, m.height,
				lipgloss.Center, lipgloss.Center,
				m.foldersModal.View(),
			)
		case modalConfirm:
			content = lipgloss.Place(
				m.width, m.height,
				lipgloss.Center, lipgloss.Center,
				m.confirmModal.View(),
			)
		}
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
