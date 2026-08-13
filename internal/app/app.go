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
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"

	"tui-search/internal/explorer"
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

// searchDebounceMsg is the deferred live-search signal armed by scheduleSearch (D-27).
// Its token is checked against the model's latest searchToken so a stale tick
// (superseded by a newer query/glob keystroke or toggle/scope change) is dropped
// without launching — exactly mirroring saveDebounceMsg/deriveDebounceMsg. The actual
// run flows through the EXISTING afterControlChange → launchSearch path (one engine),
// so the empty-query/empty-scope short-circuits and the searchEpoch/context
// cancellation are reused verbatim — no parallel search engine (T-05-27/T-05-28).
type searchDebounceMsg struct{ token int }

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

// viewMode selects which model paints the left-bottom region — the file-explorer
// tree or the search results — a SECOND render mode of the SAME box (no new pane,
// D-09). The app launches in viewExplorer (D-01); Ctrl+E toggles it focus-
// independently (D-03) and typing a query forces viewResults (D-02). It is session-
// scoped and is NEVER persisted to the workspace file (D-04).
const (
	viewExplorer = iota // the file-explorer tree owns the bottom-left region (launch default)
	viewResults         // the search results list owns the bottom-left region
)

// Next advances focus to the following pane, wrapping around.
func (f Focus) Next() Focus { return (f + 1) % focusCount }

// Prev reverses focus to the previous pane, wrapping around.
func (f Focus) Prev() Focus { return (f + focusCount - 1) % focusCount }

// searchBarHeight is the outer height (border included) reserved for the search
// bar at the top of the left column; the results list fills the remaining left
// height. Four labeled textinput fields — query, replace, include, exclude (8
// rows) — + the 1-row toggle bar + the 1-row folder-scope selector (D-21) + the
// rounded border (2 rows) = 12. The replace row is PERMANENT (D-01 amended — no
// toggle) and the scope selector is always present (D-21), so their rows are always
// budgeted here rather than conditionally added in relayout.
const searchBarHeight = 12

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
	searchToken int                // D-27 live-search debounce token; a stale searchDebounceMsg is dropped (mirrors saveToken)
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

	// undoStore is the single-level in-memory undo batch (D-12/D-13): path → the
	// file's ORIGINAL bytes captured INSIDE the apply Cmd immediately before the
	// batch wrote. It is REPLACED wholesale by the next successful apply (single
	// level — never a stack) and CLEARED on a successful undo. hasUndo gates the
	// `u` command and the help-bar hint. Nothing here is persisted: the workspace
	// TOML never sees it (RESEARCH A4 / T-05-12), so quit discards it automatically.
	undoStore map[string][]byte
	hasUndo   bool

	// preApplyQuery / preApplyReplacement snapshot the search bar's query + replacement
	// captured at apply time, BEFORE the D-24 query/replace swap mutates them (D-25). On
	// undo they are restored alongside the byte snapshot so the search re-runs against the
	// ORIGINAL term with the original replacement, re-deriving the [old][new] diff (D-22) —
	// reconstructing the exact pre-apply pending-replace view.
	preApplyQuery       string
	preApplyReplacement string

	// restoreFn is the undo seam (defaults to replace.RestoreSnapshots). It rewrites
	// each snapshot path's original bytes through the SAME atomic writeFn ApplyFile
	// uses (renameio + WithExistingPermissions — RPL-07 carries to restore). Tests
	// inject a spy so the `u`-routing property (restore once on a non-input pane,
	// literal `u` in a field) is asserted with NO disk write, mirroring applyFn.
	restoreFn func(undo map[string][]byte) replace.ReplaceDoneMsg

	// openFileFn is the OS-opener seam used by ctrl+o (D-33). It defaults to
	// openInSystemApp (xdg-open/open/start, the path as a SEPARATE argv element, .Start()
	// not .Run() so it detaches and never blocks Update, and never modifies the file).
	// Tests inject a spy so the open path is asserted with NO real process launched
	// (T-05-13-OPEN), mirroring startSearchFn/saveFn/applyFn/restoreFn.
	openFileFn func(path string) error

	// copyFn is the clipboard seam used by Ctrl+Shift+C (preview text-selection
	// copy). It defaults to copyToClipboard (OSC 52 via tea.SetClipboard — the
	// terminal-portable path that works over SSH — plus a best-effort detached
	// system-clipboard tool: wl-copy/xclip/xsel/pbcopy). Tests inject a spy so the
	// copied text is asserted with NO terminal escape emitted and NO external
	// process launched, mirroring startSearchFn/saveFn/applyFn/openFileFn.
	copyFn func(text string) tea.Cmd

	// Phase 5.1 file-explorer slice.
	viewMode  int        // viewExplorer | viewResults — which model paints the bottom-left region (D-01/D-03)
	tree      panes.Tree // the file-explorer tree, the second render mode of the results region (no new pane)
	treeEpoch int        // bumped on every re-root (reRootTree); a DirListedMsg with a stale epoch is dropped (D-08)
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
	// D-28: restore the persisted replace-field text VERBATIM (D-01) alongside the
	// query. Restoring it BEFORE Init runs is the only new wiring the diff re-render
	// needs: Init's auto-run is driven by the restored query, and the established
	// reDeriveAfterRun (D-22) on search-complete re-derives the [old][new] diff iff this
	// restored replacement is non-empty — so the inline diff reappears with no retype.
	sb.SetReplacement(ws.LastSearch.Replace)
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

	// Seed the per-folder scope selector options from the SAME FolderPaths() origin
	// the search scope reads (D-21 amended). The scope is ALWAYS exactly one folder;
	// SetScopeFolders defaults the selection to the FIRST folder. SetRememberedScope
	// then restores the persisted folder if one is remembered (and still present), so
	// reopening the app re-selects the last-used folder; with no remembered value the
	// first-folder default stands (D-21 first-use default).
	sb.SetScopeFolders(fm.FolderPaths())
	sb.SetRememberedScope(ws.LastSearch.Scope)

	// The Confirm Replace dialog overlay (RPL-05/D-03) — the same render/centering
	// discipline as the folders modal; the app populates its summary on replace-all.
	cm := panes.NewConfirmModal(s)

	// Phase 5.1: build the file-explorer tree; New() seeds it at the selected scope via
	// the centralized reRootTree() below so the app launches painting the tree (D-01/D-05).
	tree := panes.NewTree(s)

	// Surface the corrupt-config notice on the status line (D-09); rendered in the
	// AccentCyan warning style above the help bar by the View code (OQ-3).
	var status string
	if corrupt {
		status = "workspace file was unreadable — backed up to default.toml.bak and reset to defaults"
	}

	m := Model{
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
		// Undo seam (D-12/D-13): default restore is replace.RestoreSnapshots, the
		// atomic-write-through-writeFn restore proven byte-for-byte in Plan 04 Task 1.
		// undoStore starts nil / hasUndo=false — nothing to undo before the first apply.
		restoreFn: replace.RestoreSnapshots,

		// D-33: the ctrl+o opener seam defaults to the real OS opener (detached, argv-safe).
		// Tests override it with a spy so no real process launches.
		openFileFn: openInSystemApp,

		// Ctrl+Shift+C copy seam: OSC 52 + best-effort system clipboard tool.
		copyFn: copyToClipboard,

		// Phase 5.1: launch in explorer view (D-01); reRootTree() below seeds the tree root
		// from ScopePath() and bumps treeEpoch to its initial generation (D-05).
		viewMode: viewExplorer,
		tree:     tree,
	}
	// Centralized re-root seeds the tree at the launch scope (D-05): SetRoot(ScopePath())
	// + treeEpoch bump, the SAME helper every scope-mutating site calls. New cannot
	// dispatch a Cmd, so the returned launch-listing Cmd is discarded here and re-fired by
	// Init() (which runs immediately after New) — that is where the root listing launches.
	_ = m.reRootTree()
	return m
}

// SelectedResult returns the last match the user selected with Enter on the
// results pane (SRCH-07). Phase 3 will scroll the preview to it.
func (m Model) SelectedResult() (search.Match, bool) { return m.selected, m.hasSelected }

// reRootTree is the SINGLE centralized re-root helper (D-05): it reads the current
// per-folder scope from searchbar.ScopePath() and resets the file-explorer tree root to
// it, clearing stale rows/expansion, then bumps treeEpoch so any in-flight ListDirCmd
// stamped with the OLD epoch is dropped by the Update-side stale guard (D-08). An empty
// ScopePath() (no folders) re-roots to the empty state, so the tree renders the Phase 4
// add-a-folder prompt (D-04 parity). It touches ONLY the tree — the search-bar layout and
// sub-focus cycle are untouched (D-09). It is called at launch (New) and after every scope
// mutation: CycleScope, AddCurrent, and confirmDeleteFolder.
//
// DEFECT FIX (05.1-04 checkpoint): SetRoot only seeds the (expanded) root ROW — it
// lists NOTHING. It must ALSO dispatch the off-loop root listing so the scoped folder's
// children load immediately, exactly as an expand does (handleTreeKey → ListDirCmd).
// Without this the tree launched (and re-rooted on every scope change) showing only an
// empty expanded root until the user manually re-expanded — the reported bug. An empty
// ScopePath (no folders) has nothing to list; it returns nil so the D-04 add-a-folder
// prompt renders. reRootTree therefore returns the tea.Cmd its callers must dispatch;
// New() discards it (New cannot dispatch — Init() fires the launch listing instead).
func (m *Model) reRootTree() tea.Cmd {
	root := m.searchbar.ScopePath()
	m.tree.SetRoot(root)
	m.treeEpoch++
	if root == "" {
		return nil
	}
	return explorer.ListDirCmd(m.treeEpoch, root)
}

// openPlainFile opens path into the preview from the TOP of the file with normal
// syntax highlighting and NO match highlight (D-10). It is the tree-open seam: unlike
// selectAndLoad it NEVER routes through the D-30 replaced preview, so a tree open always
// shows the plain on-disk bytes even while a replacement is pending (D-11). It builds a
// synthetic search.Match{Path, LineNumber:1} with nil Submatches (LineNumber:1 clamps the
// preview to the top; nil Submatches means no highlighted span), bumps previewEpoch so a
// slower prior load is dropped by the Update-side stale guard, and returns preview.LoadCmd.
// Setting m.selected/m.hasSelected also makes Ctrl+O (openSelected) open the tree-selected
// file for free (D-12).
func (m Model) openPlainFile(path string) (tea.Model, tea.Cmd) {
	m.selected = search.Match{Path: path, LineNumber: 1} // synthetic, no submatches → no highlight
	m.hasSelected = true
	m.previewEpoch++
	cmd := preview.LoadCmd(m.previewEpoch, m.selected, m.lastInnerW, m.lastInnerH, m.chromaStyle)
	return m, cmd
}

// selectAndLoad is the single reusable selection→load seam (D-02): it records the
// selection, bumps previewEpoch (so a slower prior load is dropped by the
// Update-side stale guard — Pitfall 6), and returns the load tea.Cmd that reads +
// classifies the file OFF the Update loop (SC-4). Phase 6 left-click will call
// this SAME helper rather than duplicating the open path.
func (m Model) selectAndLoad(sel search.Match) (tea.Model, tea.Cmd) {
	m.selected = sel
	m.hasSelected = true
	m.previewEpoch++

	// D-30 / D-06 (preview==apply): when the replace field is NON-EMPTY and a derive
	// exists for this file, preview the in-memory would-be result — apply the SAME
	// FileEdits the inline diff/on-disk apply use (udiff.ApplyBytes) and paint the
	// replaced spans highlighted. ReplaceLoadCmd writes NOTHING and falls back to the
	// original bytes on a Hash/TOCTOU mismatch. An EMPTY replacement (or no matching
	// derive) keeps the original-file LoadCmd path (D-10 unchanged).
	if m.searchbar.Replacement() != "" {
		for _, fe := range m.latestEdits {
			if fe.Path == sel.Path {
				cmd := preview.ReplaceLoadCmd(m.previewEpoch, sel, fe, m.lastInnerW, m.lastInnerH, m.chromaStyle)
				return m, cmd
			}
		}
	}

	cmd := preview.LoadCmd(m.previewEpoch, sel, m.lastInnerW, m.lastInnerH, m.chromaStyle)
	return m, cmd
}

// Init implements tea.Model. It auto-runs the restored search on launch ONLY
// when folders AND a non-empty query both exist (D-07): the user explicitly
// added those folders and ran that query in a prior session, so restoring their
// own state is the intended behavior. With empty folders or an empty query it
// returns nil — no implicit-CWD search, no stale query against unexpected roots.
//
// D-28: this SAME guard is the launch auto-run — the restored query (seeded in New)
// drives launchSearch so results repopulate, and the restored replace text (also
// seeded in New) drives the post-run diff re-derive via reDeriveAfterRun (D-22) on
// search-complete. No parallel launch path and no direct reDeriveAfterRun call here:
// the re-derive must continue to flow ONLY through the search-complete handler
// (the one-engine discipline, see SummaryMsg in Update). An EMPTY restored query →
// nil (no full-tree scan), regardless of whether a replace text was restored.
func (m Model) Init() tea.Cmd {
	var cmds []tea.Cmd
	// DEFECT FIX (05.1-04 checkpoint): dispatch the launch directory listing so the
	// explorer paints the scoped folder's children immediately (the app launches in
	// explorer view, D-01). New()'s reRootTree already SetRoot + bumped treeEpoch to its
	// launch generation but could not dispatch a Cmd — fire the matching listing here so
	// selecting a folder lists its files even with an empty query. An empty scope (no
	// folders) lists nothing; the D-04 add-a-folder prompt renders instead.
	if root := m.searchbar.ScopePath(); root != "" {
		cmds = append(cmds, explorer.ListDirCmd(m.treeEpoch, root))
	}
	if len(m.paths) > 0 && m.searchbar.Query() != "" {
		cmds = append(cmds, m.launchSearch())
	}
	return tea.Batch(cmds...)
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
			// D-22: a capped run is ALSO a terminal completion of the run (rg emits
			// no summary after the kill), so the inline diff must re-render over the
			// fresh capped results too. Re-arm the SAME debounced derive when the
			// replace field has text — batched with the stream drain. An empty
			// replacement leaves plain rows (D-18).
			return m, tea.Batch(search.WaitForMsg(m.streamCh), m.reDeriveAfterRun())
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
		// D-22: a search re-run Reset()s the results and streams plain matches,
		// wiping the inline [old][new] diff. When the replace field holds text,
		// re-arm the SAME debounced epoch-guarded derive (D-02) so deriveNow
		// recomputes the diff against the FRESH results — the diff re-renders
		// without the user retyping. An EMPTY replacement leaves plain rows (D-18).
		return m, m.reDeriveAfterRun()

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

	// --- File-explorer directory listing (epoch-drop guard FIRST, mirrors search) ----
	case explorer.DirListedMsg:
		if msg.Epoch != m.treeEpoch {
			return m, nil // a re-root bumped treeEpoch — this listing is for a stale root (D-08 / Pitfall 5)
		}
		if msg.Err != "" {
			// rg exit 2 (e.g. permission denied) → mark the dir's error row so View renders
			// the "(permission denied)" status line beneath it (Plan 02 render path).
			m.tree.SetDirError(msg.Path, msg.Epoch)
			return m, nil
		}
		// Insert the lazily-listed children under the still-expanded parent; the Tree
		// additionally ignores an insert whose parent is gone/collapsed (D-08).
		m.tree.InsertChildren(msg.Path, msg.Entries, msg.Epoch)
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

	// --- Live-search debounce (D-27, token-drop guard mirrors saveDebounceMsg) ----
	case searchDebounceMsg:
		if msg.token != m.searchToken {
			return m, nil // a newer query/glob/toggle change superseded this tick — drop (T-05-27)
		}
		// Run the debounced search through the EXISTING immediate path so the empty-query
		// short-circuit (Query()=="" → no launch) and the empty-scope short-circuit
		// (scopedPaths()==0 → ShowEmptyPrompt + nil) stay identical, and the save snapshot
		// is unchanged. afterControlChange bumps searchEpoch + cancels the in-flight ctx via
		// launchSearch — ONE search path, no parallel engine (T-05-27/T-05-28).
		return m.afterControlChange()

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

	case applyResultMsg:
		// Apply finished (RPL-07): surface the outcome on the status line with the
		// UI-SPEC copy. The success notice names the undo key so the user always knows
		// the batch is reversible (RPL-06); skip notices report TOCTOU/binary files so
		// "skip-and-report" is never silent (D-11/D-14). On any successful write store
		// the captured snapshot as the SINGLE undo batch, REPLACING any prior one
		// (D-13 single-level) and enabling the `u` command + help hint. A batch that
		// wrote nothing (OK==0 — all skipped/errored) leaves any prior undo intact.
		m.statusMsg = applyStatus(msg.done)
		if msg.done.OK > 0 {
			m.undoStore = msg.snapshot
			m.setHasUndo(true)
			// D-24 (amended): a successful write makes the replaced text no longer match
			// the original query, so the per-line [old][new] diff/context is STALE. Instead
			// of collapsing to affected file paths, RE-POINT the search at the replaced text
			// for verification: set the QUERY field ← the applied replacement, clear the
			// REPLACE field, and RE-RUN the search through the SAME launchSearch path. The
			// results then show the NEW text as plain matches (reDeriveAfterRun returns nil
			// since the replacement is now empty — D-18), letting the user confirm where the
			// replacements landed. The swap is placed AFTER undoStore/setHasUndo above so the
			// regression guard is STRUCTURAL (T-05-41): the swap never touches
			// undoStore/hasUndo, so the just-applied batch stays reversible. The replacement
			// is read BEFORE clearing it. The OK==0 path (all skipped/errored) wrote nothing
			// and falls through untouched — its query/replace fields, diff, and any prior undo
			// are unchanged.
			//
			// D-25 (T-05-42): SNAPSHOT the pre-apply query + replacement BEFORE the swap below
			// mutates them — the apply was fired via Ctrl+R, so Query() is still the original
			// search term and Replacement() is still the applied replacement at this point.
			// Captured alongside the byte snapshot (undoStore) so the three form one consistent
			// undo image; undo restores all three (D-25).
			m.preApplyQuery = m.searchbar.Query()
			m.preApplyReplacement = m.searchbar.Replacement()

			repl := m.searchbar.Replacement() // the applied replacement — captured before clearing
			m.searchbar.SetQuery(repl)
			m.searchbar.SetReplacement("")
			m.latestEdits = nil // the old derive is stale
			return m.rerunSearch()
		}
		return m, nil

	case replace.ReplaceDoneMsg:
		// Undo (restore) finished (RPL-06): the snapshot was rewritten through the
		// atomic path. Report the restored-file count and CONSUME the batch — undo is
		// single-use per apply (D-13), so it is cleared until the next apply re-arms it.
		m.statusMsg = undoStatus(msg)
		m.undoStore = nil
		m.setHasUndo(false)
		// D-25: restore the PRE-APPLY query + replacement (snapshotted in applyResultMsg
		// before the D-24 swap) so the re-run searches for the ORIGINAL term and the replace
		// field again holds the original replacement — letting reDeriveAfterRun (D-22) re-render
		// the [old][new] diff. This single restore covers BOTH undo paths (bare `u` and Ctrl+Z),
		// since both route through undoNow → this ReplaceDoneMsg (D-26). It MUST precede
		// rerunSearch so the restored fields are in place when the re-run launches.
		m.searchbar.SetQuery(m.preApplyQuery)
		m.searchbar.SetReplacement(m.preApplyReplacement)
		// D-25: the restored bytes re-match the original query, so re-run the search
		// through the SAME launchSearch path Enter uses (rerunSearch is its (model,cmd)
		// wrapper). launchSearch bumps searchEpoch + Reset()s the results; the already-
		// wired reDeriveAfterRun on search-complete (D-22) then re-renders the [old][new]
		// diff because the replace field still holds text — back to the pre-apply
		// pending-replace view. With an EMPTY replacement the re-run still happens but
		// reDeriveAfterRun returns nil, leaving plain rows (D-18). No parallel rg
		// invocation and no direct reDeriveAfterRun call here — the re-render flows only
		// through the search-complete path (T-05-31). An empty workspace short-circuits
		// launchSearch to ShowEmptyPrompt (nil Cmd) — fine, nothing to re-match.
		return m.rerunSearch()

	case spinner.TickMsg:
		if !m.inFlight {
			return m, nil // stopped — ignore stray ticks
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		m.results.SetSpinner(m.spinner.View())
		m.tree.SetSpinner(m.spinner.View()) // feed the same frame to the tree's loading rows (D-08)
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
	case tea.MouseMotionMsg:
		// Drag (cell-motion mode reports motion only while a button is held) —
		// extends the preview text-selection (handleMouse guards the state).
		return m.handleMouse(msg)
	case tea.MouseReleaseMsg:
		// Button up finishes a drag-selection; the highlight persists for copy.
		return m.handleMouse(msg)
	}
	return m, nil
}

// handleKey routes a keypress by focus: when the search bar is focused, Enter
// submits and every other key is forwarded to the query field (so `q` is
// literal — P2-D19); when the results pane is focused, nav keys drive the
// results model. Ctrl+C is the SOLE quit (D-28 amended); a bare `q` never quits.
func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Quit FLUSHES the pending debounced save before exit so a half-typed query
	// survives an immediate quit (D-10 / Pitfall 3 / OQ-2 / T-04-11). Ctrl+C is the
	// SOLE quit (D-28 amended 2026-06-29): the bare `q` quit binding is REMOVED, so
	// `q` types literally in inputs and is inert as a global hotkey. Ctrl+C remains
	// the unconditional quit from ANYWHERE — even inside a text field and even while
	// a modal is open — and it MUST still run the flush (the flush-on-quit seam is
	// NOT lost with the `q` removal: ctrl+c keeps tea.Sequence(quitFlush, tea.Quit)).
	// It is matched via isCtrlChord (the Text-resilient Code+ModCtrl matcher, same
	// robustness as the D-23 ctrl chords) so a terminal that puts the base letter in
	// the event Text still routes the quit; m.keys.Quit (now "ctrl+c" only) stays the
	// single source of truth for the chord identity + the help-bar copy. The flush
	// runs the write synchronously and surfaces a failure to stderr rather than via a
	// status message that tea.Quit would tear down before rendering (WR-02). This must
	// stay the very first branch — bar the Ctrl+SHIFT+C copy guard directly above it:
	// isCtrlChord only checks the Ctrl bit, so the shifted copy chord would otherwise
	// fall into this quit branch and exit the app mid-copy.
	//
	// Ctrl+Shift+C — copy the preview's mouse text-selection to the clipboard. It
	// needs terminal key disambiguation (Kitty keyboard protocol or XTerm
	// modifyOtherKeys — Bubble Tea v2 requests both by default; a legacy terminal
	// delivers ctrl+shift+c AS plain ctrl+c, which quits — the documented limitation,
	// alongside terminals that swallow the chord for their own copy; a bare `c` on
	// the focused preview is the terminal-proof fallback below). isCopyChord accepts
	// every encoding the protocols produce ('c' with the Shift bit, or the SHIFTED
	// rune 'C' — the XTerm modifyOtherKeys / tmux extended-keys form). The chord is
	// CONSUMED even with nothing selected (inert + hint, mirroring the ctrl+z
	// no-batch rule) so it never leaks a stray `c` into a focused text field. The
	// copy itself flows through the copyFn seam (default: OSC 52 + best-effort
	// system clipboard tool) so tests assert the copied text with NO terminal escape
	// or external process.
	if isCopyChord(msg) {
		return m.copySelection()
	}
	if isCtrlChord(msg, 'c') {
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

	// Ctrl+F — open the folders modal from ANYWHERE (focus-INDEPENDENT, D-29). Routed via
	// isCtrlChord(msg, 'f') — the Text-resilient Code+ModCtrl matcher — so a terminal that
	// puts the base letter in the event Text still routes it (the same robustness the D-23
	// fix added for Ctrl+R/Ctrl+Z). A Ctrl-combo is unambiguous even while a text field is
	// focused (D-15), so it drops the old `!inTextField` guard the bare `f` carried; placed
	// alongside the other isCtrlChord branches (after the modal-capture switch so an open
	// modal still owns input, before the pane-cycle switch). Re-validate the stored folders
	// so missing ones are flagged on open (D-08), then capture. The old bare `f` no longer
	// opens the modal — it falls through to the no-op pane switch in a non-input pane and
	// stays literal text inside a focused field.
	if isCtrlChord(msg, 'f') {
		return m.openFolders()
	}

	// Ctrl+Z — the SOLE undo trigger (D-26 amended: the bare `u` undo is removed). It undoes
	// the last applied replace batch regardless of focus (including while the search or
	// replace field is focused): a Ctrl-combo is unambiguous even inside a text field
	// (D-15), so it carries NO !inTextField guard. Bubble Tea runs the terminal in raw mode
	// (ISIG off), so ctrl+z arrives here as a key event, NOT SIGTSTP — returning the undo Cmd
	// (never tea.Suspend) keeps the app foregrounded. Placed alongside ReplaceTrigger: AFTER
	// the modal-capture switch (an open modal still owns input) and BEFORE the pane-cycle
	// switch. A bare `u` is now ALWAYS literal text (it falls through to handleSearchBarKey in
	// a focused field, or to the no-op pane switch from a non-input pane) and never undoes.
	//
	// D-23 DEFECT FIX (T-05-26/T-05-32): the chord is matched and CONSUMED (return) even
	// when no batch is armed (m.hasUndo false) — only the WRITE is conditioned on hasUndo.
	// Folding hasUndo into the `if` (as before) let a no-batch ctrl+z fall THROUGH to the
	// focused query textinput, which (for the Text-bearing terminal encoding — see
	// isCtrlChord) inserted a stray `z` into the query. Consuming the chord here makes it
	// inert-but-swallowed: with a batch it restores; with none it is a no-op that NEVER
	// edits the query and NEVER fires a restore/write.
	if isCtrlChord(msg, 'z') {
		if m.hasUndo {
			return m, m.undoNow()
		}
		return m, nil // no batch — inert, but swallow the chord (never leak to the textinput)
	}

	// Ctrl+R — the focus-INDEPENDENT find-&-replace trigger (D-23). It opens the
	// Confirm Replace modal (RPL-05/D-03) regardless of focus: a Ctrl-combo is
	// unambiguous even while a text field is focused (D-15), so unlike the bare-letter
	// commands above it carries NO !inTextField guard. It is placed AFTER the modal-
	// capture switch (so an open modal still owns input and ctrl+r cannot re-open over
	// itself) and BEFORE the pane-cycle switch, mirroring OpenFolders/Undo. GUARD
	// (T-05-22): it only opens when a derived batch with a non-empty replacement exists
	// — an empty replacement OR no included edits surfaces the type-a-replacement
	// affordance instead of an EMPTY confirm. openConfirm re-checks the included count
	// as defense-in-depth. It NEVER writes: openConfirm only sets modalConfirm; applyFn
	// fires solely on Enter inside handleConfirmKey (T-05-23). Enter in the search field
	// still only runs the search (unchanged); the results-pane Enter CTA stays too.
	if isCtrlChord(msg, 'r') {
		if m.searchbar.Replacement() == "" || len(m.results.IncludedFileEdits(m.latestEdits)) == 0 {
			m.statusMsg = "type a replacement, then ctrl+r to replace all"
			return m, nil
		}
		return m.openConfirm()
	}

	// Ctrl+O — open the SELECTED results row's file in the OS default app (D-33). It is
	// focus-INDEPENDENT and isCtrlChord-robust (a Ctrl-combo is unambiguous even while a
	// text field is focused, D-15 / D-23), placed alongside the other isCtrlChord branches
	// (after the modal-capture switch so an open modal still owns input, before the pane-
	// cycle switch). It NEVER modifies the file: the opener only reads + hands it to the OS
	// app, runs DETACHED (.Start()), and passes the path as a SEPARATE argv element — no
	// shell string, so a crafted filename cannot inject a command (T-05-13-OPEN). With no
	// selection it is an inert no-op with a brief status.
	if isCtrlChord(msg, 'o') {
		return m.openSelected()
	}

	// Ctrl+E — toggle the bottom-left region between the file-explorer tree and the search
	// results (D-03). Focus-INDEPENDENT and matched via isCtrlChord (Mod&ModCtrl && Code=='e')
	// BEFORE any input forwarding, in the SAME cluster as ctrl+f/r/z/o, so a focused textinput
	// never swallows it as literal text on the D-23 stray-Text encodings (T-51-06). It is a
	// PURE state flip — nothing in the results or tree is recomputed or cleared, so both views'
	// state survives the round-trip (D-04). Placed after the modal-capture switch (an open modal
	// still owns input) and before the pane-cycle switch.
	if isCtrlChord(msg, 'e') {
		if m.viewMode == viewExplorer {
			m.viewMode = viewResults
		} else {
			m.viewMode = viewExplorer
		}
		return m, nil
	}

	// D-01 AMENDED: the replace row is PERMANENT — there is no reveal/toggle key. The
	// field is always present under the query and is reached purely by sub-focus
	// navigation (Tab/↓ cycle: query→replace→include→exclude→toggles) or a mouse
	// click on the replace row (D-16). No focus-independent key opens it.

	// Pane-cycle works regardless of focus (Tab/Shift+Tab are non-printable chords).
	// WidenLeft/NarrowLeft are bound to `]`/`[` — their original Phase 2 split-resize
	// role, restored by D-17 AMENDED. Because `[`/`]` are PRINTABLE they must fire
	// ONLY when a non-input pane owns input (D-15): a focused text field captures them
	// as literal text in handleSearchBarKey before this point would matter, but they
	// are gated here on !inTextField for defensiveness and to keep the routing rule
	// explicit.
	switch {
	case key.Matches(msg, m.keys.NextField):
		// D-31: Tab cycles the SEARCH INPUTS (searchbar sub-focus), NOT pane focus. Focus
		// the searchbar FIRST (cycling inputs implies the searchbar is the active pane —
		// T-05-12-FD: never leave the model on a non-searchbar pane while editing inputs),
		// then advance its sub-focus query→replace→include→exclude→toggles→scope (wraps via
		// renderOrder). It MUST NOT set m.focus to results/preview.
		m.focus = FocusSearchBar
		m.searchbar.NextSubFocus()
		return m, nil
	case key.Matches(msg, m.keys.PrevPane):
		// D-31: Shift+Tab cycles PANE focus forward searchbar→results→preview→searchbar
		// (wraps). Next() advances in the documented pane order; Prev() would reverse it.
		m.focus = m.focus.Next()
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
		// D-07: while the app is in explorer view the results-pane band is the file
		// tree, so bare ↑/↓/→/←/Enter drive the tree (VS Code semantics) and return
		// BEFORE the results-key logic below — results-mode nav is left untouched. Bare
		// keys are legal here: results is a non-input pane (D-15).
		if m.viewMode == viewExplorer {
			return m.handleTreeKey(msg)
		}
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
		case key.Matches(msg, m.keys.Submit):
			// D-23 AMENDED: Ctrl+R is now the SOLE replace-all trigger. Enter on the
			// results pane NO LONGER opens the Confirm Replace modal — it ALWAYS loads the
			// selected row's file into the preview pane (select-to-preview), regardless of
			// whether a non-empty replacement is typed. This removes the confusing
			// "Enter in the results triggers replace" behavior; the destructive apply now
			// fires only through the Ctrl+R → confirm modal gate (handleKey, isCtrlChord).
			//
			// Open the selected result: set selection + emit the load Cmd off the
			// Update loop (SC-4). The center-on-match seam scrolls the preview to the
			// matched line. Other nav keys above fall through to `return m,nil` and emit
			// no load (D-01: load only on explicit open, never on cursor movement).
			// selectAndLoad is the single reusable seam Phase 6 left-click will call too (D-02).
			if sel, ok := m.results.SelectedMatch(); ok {
				return m.selectAndLoad(sel)
			}
			return m, nil
			// Quit is Ctrl+C only (D-28 amended), handled by the flush branch at the
			// top of handleKey — no bare tea.Quit here, or it would skip the
			// pending-save flush. A bare `q` over the results pane is now inert (the
			// q quit binding is removed): it falls through to `return m, nil`.
		}
		return m, nil

	default: // FocusPreview — quit is Ctrl+C only (D-28 amended), handled by the
		// flush branch at the top of handleKey.
		//
		// Bare `c` — copy the mouse text-selection: the TERMINAL-PROOF fallback for
		// Ctrl+Shift+C, which many emulators swallow for their own copy and legacy
		// encodings collapse into the ctrl+c quit. A bare letter is safe here per the
		// D-15 focus rule (the preview is a non-input pane, the same discipline as
		// x/X on the results pane), and a drag just left the preview focused (a click
		// focuses it), so drag → c copies with no extra navigation. Without a
		// selection it falls through inert.
		if msg.Code == 'c' && msg.Mod == 0 && m.preview.HasSelection() {
			return m.copySelection()
		}
		return m, nil
	}
}

// handleTreeKey routes a bare navigation key while the file-explorer tree owns the
// bottom-left region and the results pane is focused (D-07). It maps VS Code arrow
// semantics onto the PURE Tree model, keeping ALL directory I/O off the Update loop:
//   - ↑/↓ move the tree cursor one visible row.
//   - → on a collapsed dir expands it and fires explorer.ListDirCmd stamped with
//     treeEpoch (D-08 — the read fires on every expand); → on an expanded dir steps
//     the cursor to its first child; → on a file is a no-op.
//   - ← on an expanded dir collapses it; ← on a collapsed dir or a file jumps the
//     cursor to the parent row.
//   - Enter toggles a dir (expand fires ListDirCmd) or opens a file into the preview
//     via openPlainFile (Task 2).
//
// ExpandCursor stamps the dir's load token with treeEpoch so the Update-side treeEpoch
// stale-drop and the tree's per-path InsertChildren guard share one epoch space and
// agree. It is reached only when viewMode==viewExplorer, so results-mode nav is
// untouched (the caller returns before the results switch).
func (m Model) handleTreeKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.MoveDown):
		m.tree.MoveDown()
		return m, nil
	case key.Matches(msg, m.keys.MoveUp):
		m.tree.MoveUp()
		return m, nil

	case msg.String() == "right":
		_, isDir, expanded, ok := m.tree.CursorRow()
		if !ok || !isDir {
			return m, nil // a file (or empty tree) → → is a no-op
		}
		if expanded {
			m.tree.MoveDown() // step into an already-expanded dir → its first child
			return m, nil
		}
		if path, ok := m.tree.ExpandCursor(m.treeEpoch); ok {
			return m, explorer.ListDirCmd(m.treeEpoch, path) // off-loop read on every expand (D-08)
		}
		return m, nil

	case msg.String() == "left":
		_, isDir, expanded, ok := m.tree.CursorRow()
		if !ok {
			return m, nil
		}
		if isDir && expanded {
			m.tree.CollapseCursor()
			return m, nil
		}
		m.tree.SelectParent() // a collapsed dir or a file → jump to the parent
		return m, nil

	case key.Matches(msg, m.keys.Submit):
		path, isDir, expanded, ok := m.tree.CursorRow()
		if !ok {
			return m, nil
		}
		if isDir {
			if expanded {
				m.tree.CollapseCursor()
				return m, nil
			}
			if p, ok := m.tree.ExpandCursor(m.treeEpoch); ok {
				return m, explorer.ListDirCmd(m.treeEpoch, p)
			}
			return m, nil
		}
		return m.openPlainFile(path) // Enter on a file → plain top-of-file preview (D-10/D-11)
	}
	return m, nil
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
		// Enter on the SCOPE selector row opens the manage-folders modal instead of
		// running the search: the scope row IS the folder affordance, so "act on the
		// focused row" means managing the folders it selects among (the same modal
		// Ctrl+F opens, via the same openFolders seam — re-validated on open, D-08).
		// Every other sub-focus keeps Enter = run the search.
		if m.searchbar.SubFocus() == panes.SubFolderScope {
			return m.openFolders()
		}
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
		return m, m.toggleChangeCmd()
	case key.Matches(msg, m.keys.ToggleWord):
		m.searchbar.ToggleWord()
		return m, m.toggleChangeCmd()
	case key.Matches(msg, m.keys.ToggleRegex):
		m.searchbar.ToggleRegex()
		return m, m.toggleChangeCmd()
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
			return m, m.toggleChangeCmd()
		}
	}

	// Folder-scope sub-focus (D-21): the scope-cycle key (space) and ←/→ cycle the
	// selected scope and re-run the search on change when a query exists (via
	// afterControlChange). This fires ONLY when SubFolderScope is the sub-focus —
	// mirroring the toggle-bar gate — so the same key stays literal text in every
	// search field (D-15). Scope is NOT part of LastSearch, so nothing extra is
	// persisted; afterControlChange's immediate save is harmless (the query/globs it
	// snapshots are unchanged).
	if m.searchbar.SubFocus() == panes.SubFolderScope {
		switch {
		case key.Matches(msg, m.keys.CycleScope),
			key.Matches(msg, m.keys.ExpandCollapse) && (msg.String() == "left" || msg.String() == "right"):
			m.searchbar.CycleScope()
			treeCmd := m.reRootTree() // re-root + dispatch the new scope's listing (D-05)
			return m, tea.Batch(m.toggleChangeCmd(), treeCmd)
		}
	}

	// Forward every other key to the sub-focused field so `q` is literal (P2-D19).
	// Continuous query/glob typing ARMS the debounced save (D-10) — discrete actions
	// are never debounced, only continuous text is.
	// D-32: capture whether a replacement was active BEFORE this keystroke so the
	// empty<->non-empty transition (which flips the forced -s case mode) can be detected
	// after the field updates and a search re-run armed.
	replaceWasActive := m.searchbar.Replacement() != ""
	typeCmd := m.searchbar.Update(msg)

	// Typing in the replace field ARMS the debounced derive (D-02): the inline diff
	// recomputes ~250ms after the last keystroke, epoch-guarded so a stale derive is
	// dropped. The replace text is not persisted, so no save is armed here.
	if m.searchbar.SubFocus() == panes.SubReplace {
		// D-32: keep the case-lock render in sync with the replace field — a non-empty
		// replacement renders the case toggle locked / auto case-sensitive; clearing it
		// restores user control.
		replaceActive := m.searchbar.Replacement() != ""
		m.searchbar.SetCaseLocked(replaceActive)
		derive := m.scheduleDerive()
		// D-32: on the empty<->non-empty transition the forced -s case mode changes, so the
		// LIVE match set must be refreshed — arm a search re-run (reused debounce) so the
		// results reflect the new case mode. launchSearch reads Replacement() live, so the
		// re-run picks up the correct -s/-i. Mid-replacement keystrokes (no transition) only
		// re-derive, avoiding a needless rg storm.
		if replaceActive != replaceWasActive {
			return m, tea.Batch(typeCmd, derive, m.scheduleSearch())
		}
		return m, tea.Batch(typeCmd, derive)
	}

	save := m.scheduleSave()

	// D-27: a query or glob keystroke ARMS the debounced live search (no Enter needed)
	// rather than launching synchronously per keystroke. This replaces the prior
	// immediate-launch glob branch so a fast typist spawns at most ONE live rg (the
	// debounce coalesces the burst and the eventual launch cancels any in-flight run —
	// T-05-27). The run flows through afterControlChange → launchSearch on the tick, so
	// an empty/whitespace query never reaches rg (T-05-28); arming a tick for an empty
	// query is harmless — the tick's afterControlChange short-circuits before launch.
	if m.searchbar.SubFocus() == panes.SubQuery || onGlobField(m.searchbar.SubFocus()) {
		// D-02: typing a query/glob forces the results view so the live results are visible
		// (the app launches in explorer view, D-01). Editing globs/toggles while a query
		// exists likewise keeps the results view — a pure state set, no recompute.
		//
		// SYMMETRIC COUNTERPART (05.1-04 checkpoint, STATELESS): the query→view rule is decided
		// PURELY by whether the query field is empty AFTER this edit — not by a non-empty→empty
		// transition. An empty query field ⇒ explorer; a non-empty one ⇒ results (D-02). This
		// makes ANY number of backspaces on an already-empty query keep (or return to) the
		// explorer view: the transition-only rule bounced the view back to results on an extra
		// backspace (empty→empty), the reported defect. A glob edit never touches the query field,
		// so it always keeps results. Like D-02 / Ctrl+E it is a PURE view-mode set — nothing in
		// the results or tree is recomputed or cleared, so both views' state survives (D-04).
		if m.searchbar.SubFocus() == panes.SubQuery && m.searchbar.Query() == "" {
			m.viewMode = viewExplorer
		} else {
			m.viewMode = viewResults
		}
		searchCmd := m.scheduleSearch()
		return m, tea.Batch(typeCmd, searchCmd, save)
	}
	return m, tea.Batch(typeCmd, save)
}

// toggleChangeCmd is the shared tail for a discrete toggle/scope change under D-27: it
// saves IMMEDIATELY (a deliberate flip persists now, D-11) and ARMS the debounced live
// search (so the change re-runs the search after the ~250ms idle window, like a
// keystroke). It replaces the prior afterControlChange (which launched synchronously) so
// toggle/scope changes share the SAME single debounced launch path as query/glob typing
// (T-05-27) — Enter remains the only immediate trigger. Batches the immediate save with
// the search-debounce tick.
func (m *Model) toggleChangeCmd() tea.Cmd {
	return tea.Batch(m.saveNow(), m.scheduleSearch())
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
	status := fmt.Sprintf("replaced %d %s · ctrl+z to undo", done.OK, fileWord)
	if n := len(done.SkippedTOCTOU); n > 0 {
		status += fmt.Sprintf(" · skipped %d changed on disk", n)
	}
	if n := len(done.SkippedBinary); n > 0 {
		status += fmt.Sprintf(" · skipped %d binary/non-text", n)
	}
	return status
}

// undoStatus composes the post-undo status-line copy from the restore
// ReplaceDoneMsg (UI-SPEC §Copywriting: `undone — restored {n} files`). It
// singularizes the file word at 1, mirroring applyStatus.
func undoStatus(done replace.ReplaceDoneMsg) string {
	fileWord := "files"
	if done.OK == 1 {
		fileWord = "file"
	}
	return fmt.Sprintf("undone — restored %d %s", done.OK, fileWord)
}

// setHasUndo flips the hasUndo flag — the runtime guard the ctrl+z undo trigger reads
// (D-26 amended). The bare `u` undo binding (and its help-bar enable/disable gate) is
// removed, so there is no key.Binding to keep in lockstep here; ctrl+z is always shown in
// the help bar and the hasUndo flag alone decides whether it acts.
func (m *Model) setHasUndo(v bool) {
	m.hasUndo = v
}

// undoNow returns the restore Cmd (OFF the Update loop — D-12 never in Update). It
// hands the current undo snapshot to the restoreFn seam (default
// replace.RestoreSnapshots), which rewrites each path's ORIGINAL bytes through the
// SAME atomic writeFn ApplyFile uses (renameio + WithExistingPermissions — RPL-07
// carries to restore, T-05-11). The engine is non-clobbering and honors clobber
// protection per file. The resulting ReplaceDoneMsg is surfaced + the batch consumed
// in Update.
func (m Model) undoNow() tea.Cmd {
	undo := m.undoStore
	fn := m.restoreFn
	return func() tea.Msg {
		return fn(undo)
	}
}

// openSelected opens the currently-selected results row's file in the OS default app
// (D-33). With no selection it is an inert no-op with a brief status — the seam is NOT
// called. Otherwise it captures the selected path + the opener seam (pure values) and
// returns a tea.Cmd that runs the open OFF the Update loop, so even though the real
// opener is already non-blocking (.Start()), the call is defensively off-loop and
// Update never waits on it (T-05-13-OPEN). The opener reads the file and hands it to
// the OS app — it writes NOTHING (RPL/preview is read-only).
func (m Model) openSelected() (tea.Model, tea.Cmd) {
	if !m.hasSelected {
		m.statusMsg = "no file selected to open"
		return m, nil
	}
	path := m.selected.Path
	fn := m.openFileFn
	return m, func() tea.Msg {
		_ = fn(path) // a failed open is non-fatal; the TUI keeps running
		return nil
	}
}

// openInSystemApp is the default ctrl+o opener seam (D-33): it launches the OS default
// app for path using the per-GOOS opener (xdg-open on Linux, open on macOS, start on
// Windows). The path is passed as a SEPARATE argv element — NEVER interpolated into a
// shell string — so a filename containing spaces / `;` / `$` cannot inject a command
// (T-05-13-OPEN). On Windows the empty title arg keeps a quoted path safe. It calls
// .Start() (NOT .Run()/.Wait()) so the child process DETACHES and the TUI never blocks,
// and it only READS the file (it modifies nothing).
func openInSystemApp(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", path)
	default: // linux and other unixes
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Start()
}

// inTextField reports whether a typed letter (e.g. `f`) should be literal text
// rather than an app command. The search bar hosts textinput fields, so `f`
// there types a character; from the results/preview panes `f` opens the modal.
func inTextField(f Focus) bool { return f == FocusSearchBar }

// openFolders opens the manage-folders modal, re-validating the stored folders
// first so missing ones are flagged on open (D-08). It is the single open seam
// shared by Ctrl+F (focus-independent) and Enter on the scope selector row.
func (m Model) openFolders() (tea.Model, tea.Cmd) {
	m.foldersModal.SetFolders(workspace.ReValidate(m.foldersModal.FolderPaths()))
	m.modal = modalFolders
	return m, nil
}

// isCtrlChord reports whether msg is the Ctrl-combo for the given base letter
// (e.g. ctrl+r / ctrl+z), matched by the decoded Code+Mod DIRECTLY rather than via
// key.Matches/msg.String() (D-23 DEFECT FIX, T-05-25). THE REAL BUG: some terminals
// deliver a Ctrl-chord WITH the base letter in the event's Text field (legacy /
// modifyOtherKeys encodings). Bubble Tea's key.Matches compares msg.String(), and
// String() returns the BARE letter ("r"/"z") whenever Text is non-empty — so
// key.Matches(msg, ReplaceTrigger/UndoTrigger) returns FALSE for exactly those
// terminals, and the chord falls THROUGH to the focused query textinput, which inserts
// the letter (observed live: Ctrl+R appended/edited the query instead of opening the
// confirm modal). Matching on the raw Code (the rune) + the ModCtrl bit is robust to
// that stray Text: the focus-independent chords win BEFORE any textinput.Update,
// regardless of the terminal's key-encoding mode. The keys.go ReplaceTrigger/
// UndoTrigger bindings remain the single source of truth for the chord identity and
// the help-bar copy; this helper is just the Text-resilient matcher in the router.
func isCtrlChord(msg tea.KeyPressMsg, code rune) bool {
	return msg.Mod&tea.ModCtrl != 0 && msg.Code == code
}

// isCopyChord reports whether msg is Ctrl+Shift+C in ANY of the encodings the
// keyboard protocols produce. The Kitty protocol reports the UNSHIFTED rune with
// the Shift bit (Code 'c', Mod ctrl|shift); XTerm modifyOtherKeys — the form tmux
// extended-keys forwards — reports the SHIFTED rune (Code 'C'), sometimes with
// only the Ctrl bit set since Shift is already consumed producing the capital.
// Matching Code 'C' with Ctrl (shift bit optional) plus Code 'c' with Ctrl+Shift
// covers both, and none of it collides with the plain ctrl+c quit (Code 'c', Mod
// ctrl only). Like isCtrlChord, it matches the decoded Code/Mod directly — never
// key.Matches/String() — so a stray Text field cannot break it (D-23).
func isCopyChord(msg tea.KeyPressMsg) bool {
	if msg.Mod&tea.ModCtrl == 0 {
		return false
	}
	if msg.Code == 'C' {
		return true // shifted-rune encoding (modifyOtherKeys / tmux extended-keys)
	}
	return msg.Code == 'c' && msg.Mod&tea.ModShift != 0
}

// copySelection is the shared copy action behind Ctrl+Shift+C (focus-independent)
// and the bare `c` fallback on the focused preview: hand the selection to the
// copyFn seam with a status confirmation, or surface the how-to hint when nothing
// is selected. It never quits and never leaks the keystroke onward.
func (m Model) copySelection() (tea.Model, tea.Cmd) {
	if text := m.preview.SelectedText(); text != "" {
		m.statusMsg = "selection copied to clipboard"
		return m, m.copyFn(text)
	}
	m.statusMsg = "drag in the preview to select text, then ctrl+shift+c (or c) to copy"
	return m, nil
}

// handleModalKey routes a keypress while the folders modal owns input (the capture
// state — Pitfall 4). D-20 REDESIGNED (verification feedback 2026-06-28): the modal
// is a single selectable list of [folder rows + the "+ add new folder" row]. Routing
// is selection-aware:
//
//   - While ConfirmingDelete() (a folder-row delete awaits confirmation): `y`
//     confirms (confirmDeleteFolder reseeds + saves), `n` cancels, esc cancels (and
//     KEEPS the modal open), and EVERY other key is swallowed — the confirm is modal.
//   - esc with no pending confirm closes the modal.
//   - The ARROW KEYS (up/down) are the ONLY way to move the selection through the
//     N+1 rows (wrapping) — Tab is NOT a navigation key inside the modal (D-20
//     AMENDED 2026-06-28). This is scoped to the modal and never touches the global
//     Tab/Shift+Tab sub-focus model (D-31).
//   - When AddRowSelected(): Enter calls AddCurrent (reseed paths + scope + save on
//     success); Tab forwards to the add input so the textinput's built-in
//     ShowSuggestions completion ACCEPTS the directory autocomplete suggestion
//     (D-20 AMENDED); and every OTHER key forwards to the add input as LITERAL path
//     text (so `d`/`x` type a character, never a command — the delete can never fire
//     mid-type, the D-15 focus rule, T-05-13-DEL).
//   - On a FOLDER row: `delete` or `d` calls BeginDelete (start the y/n confirm);
//     other keys (including Tab) are inert (a folder row captures no printable text).
//
// This OVERRIDES Phase 4 D-11's no-confirmation remove for THIS modal — deletes are
// now explicit (BeginDelete → confirmDeleteFolder). Folder add/confirmed-remove
// re-seed m.paths AND the D-21 scope so a later search uses the updated, re-clamped
// scope (never a stale folder).
func (m Model) handleModalKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Delete-confirm capture: while a folder-row delete awaits y/n the confirm is
	// modal — only y/n/esc are meaningful, every other key is swallowed (D-20).
	if m.foldersModal.ConfirmingDelete() {
		switch msg.String() {
		case "y":
			return m.confirmDeleteFolder()
		case "n", "esc":
			m.foldersModal.CancelDelete()
			return m, nil
		}
		return m, nil // swallow everything else while confirming
	}

	switch {
	case msg.String() == "esc":
		m.modal = modalNone
		return m, nil

	// Arrow keys are the ONLY way to move the row selection (D-20 AMENDED 2026-06-28):
	// down advances, up reverses — through ALL N+1 rows (wrapping). Tab is deliberately
	// NOT a navigation key here so it can reach the add input's built-in directory
	// suggestion-completion on the add row (handled below); on a folder row it is inert.
	case msg.String() == "down":
		m.foldersModal.MoveDown()
		return m, nil
	case msg.String() == "up":
		m.foldersModal.MoveUp()
		return m, nil
	}

	// Add-row routing: Enter adds; every other key is literal path text (D-20).
	if m.foldersModal.AddRowSelected() {
		if key.Matches(msg, m.keys.Submit) {
			if m.foldersModal.AddCurrent() {
				m.paths = m.foldersModal.FolderPaths()
				m.searchbar.SetScopeFolders(m.foldersModal.FolderPaths()) // reseed + re-clamp scope (D-21)
				treeCmd := m.reRootTree()                                 // re-root + list the resulting scope (D-05)
				return m, tea.Batch(m.saveNow(), treeCmd)                 // immediate save (D-11) + tree listing
			}
			return m, nil // invalid path → inline error already set, no save
		}
		// d/x and any other printable key forward to the add input as LITERAL text —
		// the delete command can NEVER fire while typing a path (T-05-13-DEL).
		cmd := m.foldersModal.Update(msg)
		return m, cmd
	}

	// Folder-row routing: del/d START the y/n delete confirm (D-20). Other keys are
	// inert — a folder row captures no printable text.
	switch msg.String() {
	case "delete", "d":
		m.foldersModal.BeginDelete()
		return m, nil
	}
	return m, nil
}

// confirmDeleteFolder is the y-confirm tail of the D-20 delete flow: it runs
// ConfirmDelete (which calls RemoveSelected and clears the pending state) and, on a
// real removal, reseeds m.paths AND the searchbar scope options from the new
// FolderPaths() (D-21 — re-clamps so no stale folder scope survives) and fires an
// immediate (never debounced) save. A no-op removal leaves state untouched.
func (m Model) confirmDeleteFolder() (tea.Model, tea.Cmd) {
	if m.foldersModal.ConfirmDelete() {
		m.paths = m.foldersModal.FolderPaths()
		m.searchbar.SetScopeFolders(m.foldersModal.FolderPaths()) // reseed + re-clamp scope (D-21)
		treeCmd := m.reRootTree()                                 // re-root + list the resulting scope (D-05)
		return m, tea.Batch(m.saveNow(), treeCmd)                 // immediate save (D-11) + tree listing
	}
	return m, nil
}

// focusReplace lands focus on the always-present replace field (D-01 amended — the
// replace row is permanent, so there is nothing to open). It is the focus seam a
// mouse click on the replace row uses (handleMouse, D-16): it moves pane focus to
// the search bar, sub-focuses the replace field so it is immediately ready for
// typing, and kicks an initial derive when matches are present so the inline diff
// appears as soon as a replacement is typed (the D-18 empty-replacement guard in
// deriveNow still keeps the diff hidden until a non-empty replacement is entered).
func (m Model) focusReplace() (tea.Model, tea.Cmd) {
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

// applyResultMsg carries an apply outcome together with the in-memory snapshot of
// each included file's ORIGINAL pre-write bytes (D-12). The snapshot is captured
// INSIDE the apply Cmd — never in Update — immediately before the batch writes, so
// it is the exact pre-batch byte image. Update stores it as the single undo batch on
// success (D-13). It wraps replace.ReplaceDoneMsg rather than extending that engine
// type so the engine contract stays I/O-agnostic and the raw ReplaceDoneMsg (still
// emitted by the undo restore Cmd) keeps driving the status copy unchanged.
type applyResultMsg struct {
	done     replace.ReplaceDoneMsg
	snapshot map[string][]byte // path → original bytes, captured pre-write (D-12)
}

// applyNow returns the destructive-write Cmd (OFF the Update loop). It projects the
// latest derive down to the included edit set (RPL-04), captures each included file's
// ORIGINAL bytes into a fresh snapshot map INSIDE this Cmd immediately before writing
// (D-12 — never in Update, never after a write; the read happens here so it reflects
// the exact pre-batch bytes, T-05-10), then runs the batch through the applyFn seam
// (default replace.ApplyBatch) which enforces the per-file binary (D-14) / TOCTOU
// (D-11) gates and the atomic permission-preserving write (RPL-07) on the SAME edits
// the preview rendered (RPL-03). It returns an applyResultMsg carrying both the
// outcome (for the status line) and the snapshot (for the undo store).
func (m Model) applyNow() tea.Cmd {
	included := m.results.IncludedFileEdits(m.latestEdits)
	fn := m.applyFn
	read := m.readFileFn
	return func() tea.Msg {
		// D-12: snapshot each included file's ORIGINAL bytes BEFORE applyFn writes.
		// Reading here (inside the Cmd, before the write) guarantees the snapshot is
		// the pre-batch image — an unreadable file is simply omitted from the undo
		// set (it could not have been written either). A defensive copy detaches the
		// snapshot from any slice the read seam may reuse.
		snapshot := make(map[string][]byte, len(included))
		for _, fe := range included {
			b, rerr := read(fe.Path)
			if rerr != nil {
				continue
			}
			cp := make([]byte, len(b))
			copy(cp, b)
			snapshot[fe.Path] = cp
		}
		return applyResultMsg{done: fn(included), snapshot: snapshot}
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

// scheduleSearch arms a debounced live search (D-27): it bumps the search token,
// captures it, and returns a tea.Tick that fires after the SAME ~250ms idle window the
// save/derive debounces use. Only the latest token actually launches — a newer query/
// glob keystroke or toggle/scope change supersedes an in-flight tick (T-05-27). It only
// ARMS; the run flows through afterControlChange → launchSearch (the empty-query/empty-
// scope short-circuits and the searchEpoch/context cancellation are reused verbatim, so
// a debounce storm spawns at most one live rg). Mirrors scheduleSave/scheduleDerive
// exactly — no parallel debounce concept is introduced.
func (m *Model) scheduleSearch() tea.Cmd {
	m.searchToken++
	tok := m.searchToken
	return tea.Tick(saveDebounceInterval, func(time.Time) tea.Msg {
		return searchDebounceMsg{token: tok}
	})
}

// reDeriveAfterRun re-arms the inline diff derive after a search run terminates
// (SummaryMsg or the 2000-cap kill — both complete the run). It is the D-22 hook:
// a re-run Reset()s the results and streams plain matches, so the previously
// rendered [old][new] diff is gone; when the replace field still holds text we
// re-fire the SAME debounced, epoch-guarded derive (scheduleDerive) the replace
// field's typing arms (D-02) so deriveNow recomputes the diff against the FRESH
// results — the diff re-renders with no retype. An EMPTY replacement returns nil:
// plain match rows show (D-18). deriveNow itself also short-circuits an empty
// replacement to an empty PerFile, so skipping the arm here is the cheaper
// equivalent. No parallel debounce is introduced — scheduleDerive is reused verbatim.
func (m *Model) reDeriveAfterRun() tea.Cmd {
	// D-32: a search run terminates after a restore/apply query-swap or a launch auto-run,
	// any of which may have changed the replacement; resync the case-lock render so a
	// restored/cleared replacement updates the locked/auto-sensitive treatment.
	m.searchbar.SetCaseLocked(m.searchbar.Replacement() != "")
	if m.searchbar.Replacement() == "" {
		return nil
	}
	return m.scheduleDerive()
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
			Scope:    m.searchbar.RememberedScope(), // D-21: persist the selected per-folder scope (PERS-02)
			Replace:  m.searchbar.Replacement(),     // D-28: persist the replace-field text VERBATIM (PERS-02) so the quit flush + autosave carry it; restored on launch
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

// scopedPaths returns the search roots for the current scope selection (D-21 amended):
// the single selected folder when ScopePath() is non-empty (scope = exactly one folder
// — the normal case whenever any folder exists), else m.paths. After D-21 amended,
// ScopePath() is "" ONLY for an empty workspace, so the fallback only fires when there
// are no folders (m.paths is then also empty, short-circuiting launchSearch). It is the
// single place the per-folder scope narrows the rg path operands.
func (m Model) scopedPaths() []string {
	if p := m.searchbar.ScopePath(); p != "" {
		return []string{p}
	}
	return m.paths
}

// launchSearch bumps the epoch, cancels any prior context, resets the results to
// in-flight, builds the argv from the search bar's full toggle/glob state plus the
// Paths seam, and returns the rg stream (via the startSearchFn seam) + spinner
// tick batch (P2-D16 re-run on change; SRCH-03/04/05/08/09 threaded here).
func (m *Model) launchSearch() tea.Cmd {
	// D-21 (amended): scope the search roots to the single selected folder. scopedPaths()
	// returns the one selected path (or m.paths only when the workspace is empty).
	paths := m.scopedPaths()

	// D-04 / Pitfall 1: an empty workspace must NEVER spawn rg — rg with no path
	// operand searches the CWD recursively, silently reintroducing the implicit-
	// CWD root D-04 removes. Short-circuit before building argv and show the
	// add-a-folder prompt instead (T-04-09). The check is on the SCOPED paths so an
	// empty workspace still short-circuits (a stale scope can never reach here: an
	// empty folder list forces ScopePath()=="" → scopedPaths() returns the empty
	// m.paths, D-21 T-05-21).
	if len(paths) == 0 {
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
	m.tree.SetSpinner(m.spinner.View()) // keep the tree's loading indicator in sync (D-08)

	opts := search.SearchOpts{
		Query:         m.searchbar.Query(),
		CaseSensitive: m.searchbar.CaseSensitive(),
		WholeWord:     m.searchbar.WholeWord(),
		Regex:         m.searchbar.Regex(),
		Includes:      m.searchbar.Includes(),
		Excludes:      m.searchbar.Excludes(),
		Paths:         paths, // scoped to the selected folder or all (D-21)
		// D-32: a non-empty replacement forces case-sensitive matching (-s) so a replace
		// never lossily case-folds. Read live from Replacement() so the flag can never be
		// lost between a derive and the search — BuildArgs emits -s whenever this is true.
		ReplaceActive: m.searchbar.Replacement() != "",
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

	// Left column: search bar on top (fixed height — it always includes the permanent
	// replace row, D-01 amended), results fills the remainder.
	leftInner := lay.LeftInnerWidth
	sbHeight := searchBarHeight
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
	// The tree is the SECOND render mode of the SAME bottom-left region (D-09), so it
	// gets the identical inner dimensions as the results list — otherwise the tree View
	// would paint at zero width when viewMode==viewExplorer.
	m.tree.SetWidth(leftInner)
	m.tree.SetHeight(resultsInnerH)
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
		// D-09: the search-bar row above is IDENTICAL in both view modes — only the
		// bottom-left region branches between the tree and the results list (no new pane,
		// no layout change). The searchbar.View arg is left untouched.
		bottomRegion := m.results.View(m.focus == FocusResults)
		if m.viewMode == viewExplorer {
			bottomRegion = m.tree.View(m.focus == FocusResults)
		}
		leftCol := lipgloss.JoinVertical(
			lipgloss.Left,
			m.searchbar.View(m.focus == FocusSearchBar),
			bottomRegion,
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
	v.WindowTitle = m.windowTitle()       // terminal title tracks the app + search scope
	return v
}

// appTitleName is the app-name prefix of the terminal title (the invocation the
// user recognizes), kept distinct from the scope so the title reads
// "./tui-search .../parent/leaf".
const appTitleName = "./tui-search"

// windowTitle builds the terminal window title: the app name plus a compact form of
// the current search scope (its last two path segments), e.g.
// "./tui-search .../symphonize/gild". With no folder in the workspace there is no
// scope to show, so it is just the app name.
func (m Model) windowTitle() string {
	scope := m.searchbar.ScopePath()
	if scope == "" {
		return appTitleName
	}
	return appTitleName + " " + shortenScope(scope)
}

// shortenScope reduces an absolute folder path to its last two segments prefixed with
// ".../" so the title stays compact while still identifying the folder — e.g.
// "/home/bmilesp/projects/symphonize/gild" → ".../symphonize/gild". A path with two
// or fewer segments is returned cleaned-but-unshortened.
func shortenScope(path string) string {
	cleaned := filepath.Clean(path)
	var parts []string
	for _, s := range strings.Split(cleaned, string(filepath.Separator)) {
		if s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) <= 2 {
		return cleaned
	}
	return ".../" + parts[len(parts)-2] + "/" + parts[len(parts)-1]
}

// helpBar renders the bottom help row: the Bubbles help component produces the
// plain short-help text, then GradientHelpBar paints it with the signature
// pink→purple→cyan sunset gradient (D-07/D-10). The gradient lives ONLY here.
func (m Model) helpBar() string {
	text := m.help.View(m.keys)
	return m.styles.GradientHelpBar(text, m.width)
}
