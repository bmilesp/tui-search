package panes

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	udiff "github.com/aymanbagabas/go-udiff"
	"github.com/charmbracelet/x/ansi"

	"tui-search/internal/replace"
	"tui-search/internal/search"
	"tui-search/internal/theme"
)

// resultState is the five-way state machine of the results pane (UI-SPEC
// §"State model"): exactly one of empty / in-flight / results / no-results /
// error is rendered, each mapping to the §Copywriting copy.
type resultState int

const (
	stateEmpty          resultState = iota // no search yet — the Phase-1 placeholder
	stateInFlight                          // streaming: count header + spinner
	stateResults                           // results present (with optional banner)
	stateNoResults                         // a finished run with zero matches
	stateErrored                           // rg exit 2 — stderr first line inline
	stateEmptyWorkspace                    // no folders in the workspace — add-a-folder prompt (D-04)
	stateApplied                           // post-apply summary: affected file paths only (D-24)
)

// rowKind discriminates a flattened tree row.
type rowKind int

const (
	rowFile    rowKind = iota // a file-group header
	rowMatch                  // a single match line under a header
	rowApplied                // a post-apply affected-file path row (D-24)
)

// Row is one entry in the flattened results tree (RESEARCH Pattern 4): either a
// file-group header (rowFile, with a collapse flag) or a match line (rowMatch).
// The model holds a flat []Row and the View paints only the visible slice, so
// render cost is O(viewport), not O(matches).
type Row struct {
	kind      rowKind
	path      string       // file path (both kinds carry it for grouping)
	match     search.Match // populated for rowMatch only
	collapsed bool         // file headers: hide their match rows when true

	// included marks whether this match row is part of the replace batch (RPL-04 /
	// D-09). It defaults to true on construction (opt-out) so a freshly populated
	// set replaces everything; ExcludeMatch/ExcludeFile flip it. An excluded row
	// stays VISIBLE (struck+faint) — unlike collapse, which hides rows — and is
	// dropped from the IncludedFileEdits projection handed to ApplyBatch.
	included bool

	// repl holds the replacement text for each of this match row's submatches,
	// in submatch order (D-07). It is nil until SetDiff assigns a derive result;
	// a nil/short repl makes renderRow fall back to the Phase 2 HighlightLine path.
	repl []string
}

// Results is the bottom of the left column: a virtualized flattened-row search
// results model. It owns the flattened rows, the cursor over VISIBLE rows, the
// scroll offset, the cap/truncation guard, and the five render states. Search
// content flows in via AddBegin/AddMatches/EndFile/Finish/SetError; the app
// drives navigation via the Move/Page/Home/End/ToggleCollapse methods.
type Results struct {
	styles theme.Styles
	width  int
	height int

	rows         []Row
	cursor       int // index into the VISIBLE-row projection
	scrollOffset int // first visible row index (into the visible projection)

	state       resultState
	truncated   bool
	errLine     string
	matches     int // running/total match count for the header
	files       int // running/total file count for the header
	matchCount  int // number of rowMatch rows held (maintained O(1) alongside rows)
	spinnerView string
}

// NewResults builds the results model from the injected Styles.
func NewResults(s theme.Styles) Results {
	return Results{styles: s, state: stateEmpty}
}

// SetWidth records the resize width (border already subtracted by the caller).
func (r *Results) SetWidth(w int) { r.width = w }

// SetHeight records the resize height.
func (r *Results) SetHeight(h int) { r.height = h }

// SetSpinner injects the current spinner frame (rendered by the app's
// spinner.Model) so the count header can append it while in-flight (P2-D08).
func (r *Results) SetSpinner(frame string) { r.spinnerView = frame }

// ShowEmptyPrompt forces the empty-workspace prompt: when the workspace has no
// folders the app short-circuits before rg and shows "add a folder" instead of
// running a search against an implicit CWD (D-04 / Pitfall 1).
func (r *Results) ShowEmptyPrompt() { r.state = stateEmptyWorkspace }

// Truncated reports whether the cap was hit and the truncation banner is shown.
func (r Results) Truncated() bool { return r.truncated }

// MatchRowCount returns the number of match rows currently held (test helper +
// cap assertion). It reads the maintained matchCount field — O(1), no scan.
func (r Results) MatchRowCount() int {
	return r.matchCount
}

// IncludedCount returns the number of match rows currently included in the replace
// batch (RPL-04). It is a test/affordance helper for the ExcludeMatch/ExcludeFile
// routing — O(rows), only called off the hot path.
func (r Results) IncludedCount() int {
	n := 0
	for _, row := range r.rows {
		if row.kind == rowMatch && row.included {
			n++
		}
	}
	return n
}

// contextPctNum / contextPctDen express the FIXED context-window width as a
// fraction of the results pane width: 75% — i.e. 25% NARROWER than the pane
// (D-17 AMENDED; the user's "25%" meant 25% less than pane width, not 25% of it).
// The window is NOT user-adjustable — the `[`/`]` keys reverted to pane-split
// resize (their original Phase 2 role) and no longer touch this. The match-centered
// windowing stays; only the width is now this constant fraction of the pane.
const (
	contextPctNum = 3
	contextPctDen = 4
)

// contextFloor is the minimum context-window width (cells) so the window never
// collapses below a readable span on a very narrow pane (D-17).
const contextFloor = 8

// contextWindowWidth returns the FIXED single-line context-window width: 75% of the
// current pane width (25% narrower than the pane), floored at contextFloor so a tiny
// pane still shows a readable span (D-17 AMENDED). It is computed from r.width on
// every render rather than held as adjustable state.
func (r Results) contextWindowWidth() int {
	w := r.width * contextPctNum / contextPctDen
	if w < contextFloor {
		w = contextFloor
	}
	return w
}

// Reset clears all rows and counters and moves to the in-flight state — called
// by the app on Enter before a fresh stream starts.
func (r *Results) Reset() {
	r.rows = nil
	r.cursor = 0
	r.scrollOffset = 0
	r.truncated = false
	r.errLine = ""
	r.matches = 0
	r.files = 0
	r.matchCount = 0
	r.state = stateInFlight
}

// AddBegin opens a new file group (rg "begin"). It appends a collapsible file
// header row and bumps the file counter.
func (r *Results) AddBegin(path string) {
	if r.truncated {
		return
	}
	r.rows = append(r.rows, Row{kind: rowFile, path: path})
	r.files++
	if r.state == stateEmpty {
		r.state = stateInFlight
	}
}

// AddMatches appends a batch of match rows, enforcing ResultCap. It returns true
// EXACTLY on the single call that appends the ResultCap-th (2000th) match — the
// app reads this true return to cancel the rg context (SC-4 cancel-on-cap). It
// returns false on every prior call and every call after the cap is already hit.
func (r *Results) AddMatches(ms []search.Match) bool {
	if r.truncated {
		return false // cap already hit — drop silently, never re-trigger
	}
	have := r.matchCount
	hitNow := false
	for _, m := range ms {
		if have >= search.ResultCap {
			break
		}
		// included defaults to true so the whole match set is in the batch (opt-out,
		// D-09); ExcludeMatch/ExcludeFile flip it.
		r.rows = append(r.rows, Row{kind: rowMatch, path: m.Path, match: m, included: true})
		have++
		if have == search.ResultCap {
			r.truncated = true
			hitNow = true
			break
		}
	}
	r.matchCount = have
	if r.state == stateEmpty || r.state == stateInFlight {
		r.state = stateInFlight
	}
	return hitNow
}

// EndFile records the per-file match count for a closed group (rg "end"). The
// header path already exists and totals come from the summary line, so this is a
// structural no-op kept explicit so the app's call site reads naturally.
func (r *Results) EndFile(path string, n int) { _ = path; _ = n }

// Finish finalizes the run with the authoritative total match count (rg
// "summary"). It picks the terminal state: no-results when zero, else results.
func (r *Results) Finish(matches int) {
	r.matches = matches
	if r.state == stateErrored {
		return // an error already won; do not overwrite it
	}
	if matches == 0 || r.MatchRowCount() == 0 {
		r.state = stateNoResults
		return
	}
	r.state = stateResults
}

// SetError moves to the error state surfacing the rg stderr first line inline
// (P2-D13). An empty line is treated as a no-op so callers can guard cheaply.
func (r *Results) SetError(line string) {
	if line == "" {
		return
	}
	r.errLine = line
	r.state = stateErrored
}

// --- Navigation over VISIBLE rows -----------------------------------------

// visibleRows projects the flattened rows to those currently visible: a
// collapsed file header hides all of its match rows until the next header.
func (r Results) visibleRows() []int {
	out := make([]int, 0, len(r.rows))
	collapsed := false
	for i, row := range r.rows {
		switch row.kind {
		case rowFile:
			collapsed = row.collapsed
			out = append(out, i)
		case rowMatch:
			if !collapsed {
				out = append(out, i)
			}
		case rowApplied:
			// Post-apply path rows (D-24) are always visible — there is no collapse in
			// the summary state.
			out = append(out, i)
		}
	}
	return out
}

// clampCursor keeps the cursor within the visible-row range and scrolls so the
// cursor stays inside the body viewport.
func (r *Results) clampCursor() {
	vis := r.visibleRows()
	if len(vis) == 0 {
		r.cursor = 0
		r.scrollOffset = 0
		return
	}
	if r.cursor < 0 {
		r.cursor = 0
	}
	if r.cursor > len(vis)-1 {
		r.cursor = len(vis) - 1
	}
	_, body, _ := computeResultsLayout(r.height, r.truncated)
	if r.cursor < r.scrollOffset {
		r.scrollOffset = r.cursor
	}
	if r.cursor >= r.scrollOffset+body {
		r.scrollOffset = r.cursor - body + 1
	}
	// Clamp the scroll offset so the LAST visible row can never scroll past the
	// bottom of the viewport (the "falls off the screen" bug): the maximum offset is
	// max(0, totalVisibleRows - body). Without this a long list could push the final
	// rows above the fold, leaving blank cells below and content scrolled out of view.
	if maxOffset := len(vis) - body; r.scrollOffset > maxOffset {
		r.scrollOffset = maxOffset
	}
	if r.scrollOffset < 0 {
		r.scrollOffset = 0
	}
}

// MoveDown advances the cursor one visible row.
func (r *Results) MoveDown() { r.cursor++; r.clampCursor() }

// MoveUp retreats the cursor one visible row.
func (r *Results) MoveUp() { r.cursor--; r.clampCursor() }

// PageDown advances the cursor by one body-height page.
func (r *Results) PageDown() {
	_, body, _ := computeResultsLayout(r.height, r.truncated)
	r.cursor += body
	r.clampCursor()
}

// PageUp retreats the cursor by one body-height page.
func (r *Results) PageUp() {
	_, body, _ := computeResultsLayout(r.height, r.truncated)
	r.cursor -= body
	r.clampCursor()
}

// Home jumps the cursor to the first visible row.
func (r *Results) Home() { r.cursor = 0; r.clampCursor() }

// End jumps the cursor to the last visible row.
func (r *Results) End() {
	r.cursor = len(r.visibleRows()) - 1
	r.clampCursor()
}

// ToggleCollapse flips the collapse flag on the file header under the cursor (or
// the file header owning the match under the cursor), then re-clamps.
func (r *Results) ToggleCollapse() {
	vis := r.visibleRows()
	if r.cursor < 0 || r.cursor >= len(vis) {
		return
	}
	idx := vis[r.cursor]
	// Walk back to the owning file header if the cursor is on a match row.
	for idx >= 0 && r.rows[idx].kind != rowFile {
		idx--
	}
	if idx >= 0 && r.rows[idx].kind == rowFile {
		r.rows[idx].collapsed = !r.rows[idx].collapsed
	}
	r.clampCursor()
}

// ExcludeMatch toggles the included flag on the match row under the cursor (RPL-04
// / D-09). The row stays VISIBLE (it is not removed from visibleRows like collapse);
// renderRow paints it struck+faint when excluded. A cursor on a file header is a
// no-op (use ExcludeFile for the whole group). Inclusion is independent of collapse.
func (r *Results) ExcludeMatch() {
	vis := r.visibleRows()
	if r.cursor < 0 || r.cursor >= len(vis) {
		return
	}
	idx := vis[r.cursor]
	if r.rows[idx].kind != rowMatch {
		return
	}
	r.rows[idx].included = !r.rows[idx].included
}

// ExcludeFile toggles the included flag on EVERY match row under the focused file
// (RPL-04 / D-09). It walks back to the owning file header exactly like
// ToggleCollapse, then flips all match rows from that header up to (but not
// including) the next header. The new state is the inverse of the file's FIRST
// match row, so a mixed group flips coherently to all-excluded then all-included.
func (r *Results) ExcludeFile() {
	vis := r.visibleRows()
	if r.cursor < 0 || r.cursor >= len(vis) {
		return
	}
	idx := vis[r.cursor]
	// Walk back to the owning file header (mirrors ToggleCollapse).
	for idx >= 0 && r.rows[idx].kind != rowFile {
		idx--
	}
	if idx < 0 || r.rows[idx].kind != rowFile {
		return
	}
	// Determine the new state from the file's first match row, then apply it to all
	// of this file's match rows.
	newState := true
	for j := idx + 1; j < len(r.rows) && r.rows[j].kind != rowFile; j++ {
		newState = !r.rows[j].included
		break
	}
	for j := idx + 1; j < len(r.rows) && r.rows[j].kind != rowFile; j++ {
		r.rows[j].included = newState
	}
}

// IncludedFileEdits projects perFile down to only the INCLUDED matches (RPL-04
// "drop excluded from the edit set"). It reconciles the same two coordinate systems
// SetDiff does — the per-file edits are in document order and a file's match rows
// are likewise in document order, so the n-th edit pairs with the n-th match row —
// keeping an edit only when its paired match row is included. A file with every
// match excluded is dropped entirely; an unknown path (no rows) passes through
// untouched (defensive). The result is what the app hands ApplyBatch.
func (r Results) IncludedFileEdits(perFile []replace.FileEdits) []replace.FileEdits {
	// Gather, per path, the included flags of its match rows in document order.
	includedByPath := make(map[string][]bool, len(perFile))
	for _, row := range r.rows {
		if row.kind != rowMatch {
			continue
		}
		includedByPath[row.path] = append(includedByPath[row.path], row.included)
	}

	out := make([]replace.FileEdits, 0, len(perFile))
	for _, fe := range perFile {
		flags, ok := includedByPath[fe.Path]
		if !ok {
			out = append(out, fe) // no rows for this path — pass through (defensive)
			continue
		}
		kept := make([]udiff.Edit, 0, len(fe.Edits))
		for i, e := range fe.Edits {
			if i < len(flags) && !flags[i] {
				continue // this match was excluded — drop its edit
			}
			kept = append(kept, e)
		}
		if len(kept) == 0 {
			continue // whole file excluded — drop it from the batch
		}
		out = append(out, replace.FileEdits{Path: fe.Path, Edits: kept, Hash: fe.Hash})
	}
	return out
}

// SetDiff ingests a derive result (one FileEdits per changed file) and assigns,
// to every match row, the replacement text for each of its submatches (D-07).
//
// The edits carry WHOLE-FILE byte offsets while a match row's submatches are
// LINE-relative, so the two coordinate systems are reconciled POSITIONALLY: the
// engine derives edits per line in document order, and the match rows for a file
// are likewise in document order, so the n-th submatch across a file's rows maps
// to the n-th edit. Excess submatches (no corresponding edit) leave that span on
// the Phase 2 highlight path; this is deliberately defensive rather than fatal.
//
// Passing an empty/nil slice clears all diff data (back to the Phase 2 render).
func (r *Results) SetDiff(perFile []replace.FileEdits) {
	// Flatten each path's edits (a path normally has one FileEdits entry; the
	// append guards the rare split) into one ordered []udiff.Edit per path.
	byPath := make(map[string][]udiff.Edit, len(perFile))
	for _, fe := range perFile {
		byPath[fe.Path] = append(byPath[fe.Path], fe.Edits...)
	}

	// Per-file running cursor into that file's edit list.
	editCursor := make(map[string]int, len(byPath))

	for i := range r.rows {
		row := &r.rows[i]
		if row.kind != rowMatch {
			continue
		}
		row.repl = nil
		edits, ok := byPath[row.path]
		if !ok {
			continue // file not in the derive set — Phase 2 fallback
		}
		c := editCursor[row.path]
		n := len(row.match.Submatches)
		repl := make([]string, 0, n)
		for j := 0; j < n; j++ {
			if c >= len(edits) {
				break
			}
			repl = append(repl, edits[c].New)
			c++
		}
		editCursor[row.path] = c
		if len(repl) > 0 {
			row.repl = repl
		}
	}
}

// HasDiff reports whether any match row currently carries derive-replacement data
// (i.e. SetDiff painted the inline diff). Used to assert replace-mode render state.
func (r Results) HasDiff() bool {
	for _, row := range r.rows {
		if row.kind == rowMatch && len(row.repl) > 0 {
			return true
		}
	}
	return false
}

// MatchPaths returns the DISTINCT file paths that have at least one match row, in
// first-seen order. The debounced derive (D-02) reads exactly these files off the
// Update loop to compute edits.
func (r Results) MatchPaths() []string {
	seen := make(map[string]struct{}, len(r.rows))
	var out []string
	for _, row := range r.rows {
		if row.kind != rowMatch {
			continue
		}
		if _, ok := seen[row.path]; ok {
			continue
		}
		seen[row.path] = struct{}{}
		out = append(out, row.path)
	}
	return out
}

// SetAppliedFiles collapses the results to the POST-APPLY summary state (D-24
// refined): after a successful replace the per-line match/diff/context rows are
// removed entirely (they would render the now-STALE pre-replace lines, which no
// longer match the original query) and replaced with ONE selectable path row per
// affected file, in the given order. The pane moves to stateApplied so the header
// reads "replaced N files — select to preview" instead of the live match count.
// The cursor/scroll reset to the top so the first affected file is focused. Passing
// an empty/nil slice is a defensive no-op (nothing was written → leave the prior
// view), since the app only calls this on a successful write (OK>0).
func (r *Results) SetAppliedFiles(paths []string) {
	if len(paths) == 0 {
		return
	}
	rows := make([]Row, 0, len(paths))
	for _, p := range paths {
		rows = append(rows, Row{kind: rowApplied, path: p})
	}
	r.rows = rows
	r.cursor = 0
	r.scrollOffset = 0
	r.matchCount = 0
	r.files = len(paths)
	r.state = stateApplied
	r.clampCursor()
}

// PostApply reports whether the results pane is in the post-apply summary state
// (D-24): the affected-file path rows are showing and Enter selects a path to preview
// rather than firing the replace-all CTA. The app reads this to suppress the Enter→
// confirm route while the just-applied summary is up (the inline diff is gone, so there
// is nothing to re-confirm until a new search/derive runs).
func (r Results) PostApply() bool { return r.state == stateApplied }

// AppliedPaths returns the affected file paths held in the post-apply summary state
// (D-24), in row order. It is empty outside stateApplied. Used by the app/tests to
// assert the post-apply collapse.
func (r Results) AppliedPaths() []string {
	out := make([]string, 0, len(r.rows))
	for _, row := range r.rows {
		if row.kind == rowApplied {
			out = append(out, row.path)
		}
	}
	return out
}

// SelectedPath returns the affected file path under the cursor in the post-apply
// summary state (D-24): when the cursor sits on a path row it returns that path so
// the app can drive the preview-load seam (selectAndLoad) to show the REPLACED
// content. It returns ok=false outside stateApplied or when the cursor is off a
// path row.
func (r Results) SelectedPath() (string, bool) {
	vis := r.visibleRows()
	if r.cursor < 0 || r.cursor >= len(vis) {
		return "", false
	}
	row := r.rows[vis[r.cursor]]
	if row.kind != rowApplied {
		return "", false
	}
	return row.path, true
}

// SelectedMatch returns the match under the cursor, if the cursor is on a match
// row (Enter-select). It returns ok=false when the cursor is on a file header.
func (r Results) SelectedMatch() (search.Match, bool) {
	vis := r.visibleRows()
	if r.cursor < 0 || r.cursor >= len(vis) {
		return search.Match{}, false
	}
	row := r.rows[vis[r.cursor]]
	if row.kind != rowMatch {
		return search.Match{}, false
	}
	return row.match, true
}

// --- Layout + render -------------------------------------------------------

// computeResultsLayout is the PURE height budget for the results pane body
// (mirrors app/layout.computeLayout). It reserves 1 row for the count header
// always, 1 row for the truncation banner only when truncated, and gives the
// remainder to the list body, which floors at 1 so a tiny pane never produces a
// negative or zero viewport (Pitfall 6: the border is already subtracted by the
// caller — do NOT double-count it here).
func computeResultsLayout(innerH int, truncated bool) (headerH, bodyH, bannerH int) {
	headerH = 1
	if truncated {
		bannerH = 1
	}
	bodyH = innerH - headerH - bannerH
	if bodyH < 1 {
		bodyH = 1
	}
	return headerH, bodyH, bannerH
}

// View renders the bordered results pane for the current state. Focus changes
// only the border color (D-08/D-09). The body is virtualized: only the visible
// row slice is painted (O(viewport)).
func (r Results) View(focused bool) string {
	// r.width/r.height are INNER content dims (the app subtracted the border in
	// computeLayout); the bordered box must render at content + border so it fills the
	// full reserved column and its right border aligns with the search bar above and
	// the preview beside it (FIX B). paneOuter adds the border back exactly once.
	style := paneStyle(r.styles, focused).Width(paneOuter(r.width))
	if r.height > 0 {
		style = style.Height(paneOuter(r.height))
	}

	var body string
	switch r.state {
	case stateEmpty:
		body = r.styles.Base.Render("No search yet — type a query and press Enter.")
	case stateEmptyWorkspace:
		body = r.renderEmptyWorkspace()
	case stateErrored:
		body = r.renderError()
	case stateNoResults:
		body = r.renderNoResults()
	default: // stateInFlight / stateResults / stateApplied
		body = r.renderList()
	}
	return style.Render(body)
}

// renderEmptyWorkspace composes the verbatim empty-workspace prompt (D-04): a
// heading plus the "press f to add a folder" call to action. It fires when the
// workspace has no folders so a query never spawns rg against an implicit CWD.
func (r Results) renderEmptyWorkspace() string {
	return lipgloss.JoinVertical(
		lipgloss.Left,
		r.styles.Base.Render("No folders in this workspace"),
		r.styles.Banner.Render("Press f to add a folder to search."),
	)
}

// renderNoResults composes the verbatim no-results copy (P2-D11).
func (r Results) renderNoResults() string {
	return lipgloss.JoinVertical(
		lipgloss.Left,
		r.styles.Base.Render("No matches."),
		r.styles.Banner.Render("Adjust your query, globs, or toggles."),
	)
}

// renderError composes the inline rg error copy (P2-D13).
func (r Results) renderError() string {
	return lipgloss.JoinVertical(
		lipgloss.Left,
		r.styles.Base.Render(fmt.Sprintf("Search failed: %s.", r.errLine)),
		r.styles.Banner.Render("Check your query/regex and try again."),
	)
}

// renderList composes the count header, the virtualized body slice, and the
// optional truncation banner.
func (r Results) renderList() string {
	_, body, bannerH := computeResultsLayout(r.height, r.truncated)

	parts := []string{r.renderHeader(), r.renderBody(body)}
	if bannerH > 0 {
		parts = append(parts, r.styles.Banner.Render(
			fmt.Sprintf("Showing first %d matches — narrow your search to see more.", search.ResultCap)))
	}
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

// renderHeader renders the live count header, singularizing at 1, with the
// spinner frame appended while in-flight (P2-D02/D08).
func (r Results) renderHeader() string {
	// Post-apply summary header (D-24): the per-line diff is gone; show how many files
	// were replaced and how to inspect/undo. No spinner/match count in this state.
	if r.state == stateApplied {
		fileWord := "files"
		if r.files == 1 {
			fileWord = "file"
		}
		copyLine := fmt.Sprintf("replaced %d %s — select to preview · u/ctrl+z to undo", r.files, fileWord)
		return r.styles.CountHeader.Bold(true).Render(copyLine)
	}

	matchWord := "matches"
	if r.matches == 1 {
		matchWord = "match"
	}
	fileWord := "files"
	if r.files == 1 {
		fileWord = "file"
	}
	count := fmt.Sprintf("%d %s in %d %s", r.matches, matchWord, r.files, fileWord)
	header := r.styles.CountHeader.Bold(true).Render(count)
	if r.state == stateInFlight && r.spinnerView != "" {
		header = header + " " + r.spinnerView
	}
	return header
}

// renderBody paints only rows[scrollOffset : scrollOffset+bodyHeight] of the
// VISIBLE projection — the virtualization (render cost O(bodyHeight)).
func (r Results) renderBody(bodyHeight int) string {
	vis := r.visibleRows()
	start := r.scrollOffset
	// Clamp the start so the LAST row never scrolls past the bottom of the viewport
	// (the "falls off the screen" bug): a stale/oversized scrollOffset (e.g. after a
	// height shrink or a collapse reducing the visible count) would otherwise paint a
	// near-empty body with content scrolled out of view. Pin start to at most
	// len(vis)-bodyHeight so a full viewport always renders when the list allows it.
	if maxStart := len(vis) - bodyHeight; start > maxStart {
		start = maxStart
	}
	if start < 0 {
		start = 0
	}
	end := start + bodyHeight
	if end > len(vis) {
		end = len(vis)
	}

	bodyWidth := r.width
	if bodyWidth < 1 {
		bodyWidth = 1
	}

	var lines []string
	for i := start; i < end; i++ {
		row := r.rows[vis[i]]
		selected := i == r.cursor
		lines = append(lines, r.renderRow(row, selected, bodyWidth))
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n")
}

// renderRow renders one flattened row: a file header (with a collapse caret) or
// a 2-col-indented, highlighted match line (P2-D04/D05/D07).
func (r Results) renderRow(row Row, selected bool, bodyWidth int) string {
	// Post-apply path row (D-24): a single selectable line per affected file, no
	// gutter/diff/context. The selected row carries the lavender SelectedRow accent so
	// cursor position reads; others use the FileHeader band so the affected-files list
	// scans like a compact file index. Both are themed (no raw color, SC-5).
	if row.kind == rowApplied {
		style := r.styles.FileHeader
		if selected {
			style = r.styles.SelectedRow
		}
		text := row.path
		if bodyWidth > 0 {
			text = truncateCells(text, bodyWidth)
			style = style.Width(bodyWidth)
		}
		return style.Render(text)
	}

	if row.kind == rowFile {
		caret := "▾ "
		if row.collapsed {
			caret = "▸ "
		}
		text := caret + row.path
		// D-19: file-group headers get a lighter themed BACKGROUND (FileHeader) so they
		// read as a distinct band above their per-line rows. The label is cell-truncated
		// to the pane width and the style fills the row to that width so the surface tone
		// spans the whole header line (a selected header keeps the lavender SelectedRow
		// foreground over the same surface so focus still reads).
		style := r.styles.FileHeader
		if selected {
			style = r.styles.FileHeaderSelected
		}
		if bodyWidth > 0 {
			text = truncateCells(text, bodyWidth)
			style = style.Width(bodyWidth)
		}
		return style.Render(text)
	}

	// Match row (D-17): a line-number gutter prefix, then ONE line of content,
	// truncated with an ellipsis and never wrapped. The gutter replaces the old
	// 2-col indent so every match/diff row reads on a single line with its line
	// number (UI-SPEC §Spacing: gutter-marker + line-number + 1 cell + line).
	gutter := r.renderGutter(row.match.LineNumber, selected)
	gutterCells := gutterWidth + 1 // right-aligned number column + 1 separating cell

	// The effective single-line content width is the pane width minus the gutter,
	// clamped to the FIXED 25%-of-pane context window (D-17 AMENDED — not
	// user-adjustable). The window keeps the matched span visible via
	// windowAroundMatch below.
	avail := bodyWidth - gutterCells
	if cw := r.contextWindowWidth(); cw < avail {
		avail = cw
	}
	if avail < 1 {
		avail = 1
	}

	// Center the window on the matched span when it would fall past the truncation
	// point so the [old][new]/highlighted span is always visible (D-17). Returns a
	// possibly-clipped copy of the line + shifted submatches + a leading-ellipsis
	// flag; when the match already fits, the line is returned unchanged.
	line, subs, lead := windowAroundMatch(row.match.Line, row.match.Submatches, avail)
	wm := row.match
	wm.Line = line
	wm.Submatches = subs
	leadStr := ""
	contentWidth := avail
	if lead {
		// Reserve one cell for the leading ellipsis that marks the left clip.
		leadStr = r.styles.Banner.Render("…")
		contentWidth = avail - 1
		if contentWidth < 1 {
			contentWidth = 1
		}
	}

	// D-09: an excluded match row stays VISIBLE but renders struck + faint via the
	// injected DiffExcluded style (owned by Plan 05-01, BorderMuted + strikethrough +
	// faint) — consumed here, never a raw literal (SC-5). It takes precedence over the
	// selected/diff renders so the excluded state always reads as struck.
	if !row.included {
		return gutter + leadStr + r.styles.DiffExcluded.Render(truncateCells(wm.Line, contentWidth))
	}
	if selected {
		// The whole selected row carries the SelectedRow lavender foreground
		// uniformly (P2-D07) — plain cell-truncated text, no per-span highlight.
		return gutter + leadStr + r.styles.SelectedRow.Render(truncateCells(wm.Line, contentWidth))
	}
	// D-07: when a derive replacement is set for this row, the line becomes the
	// inline [old][new] diff surface; otherwise it falls back to the Phase 2
	// HighlightLine match render. Both compose with the windowed single-line content.
	if len(row.repl) > 0 {
		return gutter + leadStr + r.renderInlineDiff(wm, row.repl, contentWidth)
	}
	line = search.HighlightLine(
		wm.Line, wm.Submatches, contentWidth,
		r.styles.MatchHighlight, r.styles.Base,
	)
	return gutter + leadStr + line
}

// renderInlineDiff paints one match line as the inline diff (D-07): the unchanged
// context in the muted Banner style, each matched span in DiffOldSpan, and its
// replacement IMMEDIATELY adjacent in DiffNewSpan with ZERO cells between old and
// new (UI-SPEC tight=0). Spans are walked left-to-right; a submatch without a
// paired replacement is painted as plain context (defensive). Byte spans are
// sliced on UTF-8 rune boundaries so multibyte lines stay intact.
func (r Results) renderInlineDiff(m search.Match, repl []string, maxCells int) string {
	muted := r.styles.Banner    // BorderMuted + faint context (UI-SPEC Typography)
	old := r.styles.DiffOldSpan // removed/found span (rose fg)
	neu := r.styles.DiffNewSpan // added/replacement span (mint fg)

	line := m.Line
	lineLen := len(line)
	var b strings.Builder
	cursor := 0 // byte offset walked so far

	for i, sm := range m.Submatches {
		start, end := sm.Start, sm.End
		if start < cursor {
			start = cursor // skip overlaps defensively
		}
		if end > lineLen {
			end = lineLen
		}
		if start < 0 || start > lineLen || start >= end {
			continue
		}
		// Snap to rune boundaries so we never slice a multibyte rune (mirrors the
		// HighlightLine boundary discipline).
		for start > 0 && start < lineLen && !utf8.RuneStart(line[start]) {
			start--
		}
		for end > 0 && end < lineLen && !utf8.RuneStart(line[end]) {
			end--
		}
		if start < cursor || start >= end {
			continue
		}
		// muted context preceding this span.
		if start > cursor {
			b.WriteString(muted.Render(line[cursor:start]))
		}
		// old span then new span — ZERO cells between (tight=0, D-07).
		b.WriteString(old.Render(line[start:end]))
		if i < len(repl) {
			b.WriteString(neu.Render(repl[i]))
		}
		cursor = end
	}
	// trailing muted context.
	if cursor < lineLen {
		b.WriteString(muted.Render(line[cursor:]))
	}
	out := b.String()
	// Cell-truncate the composed (already-styled) line to fit the pane width,
	// preserving SGR escapes (ansi-aware, mirrors HighlightLine's TruncateWc).
	if maxCells > 0 && ansi.StringWidth(out) > maxCells {
		out = ansi.TruncateWc(out, maxCells, "…")
	}
	return out
}

// truncateCells returns s with newlines stripped and trimmed to at most maxCells
// runes (a coarse cell approximation adequate for the single-foreground selected
// row; HighlightLine does precise cell math for the unselected path).
func truncateCells(s string, maxCells int) string {
	runes := []rune(strings.ReplaceAll(s, "\n", ""))
	if len(runes) > maxCells {
		runes = runes[:maxCells]
	}
	return string(runes)
}

// gutterWidth is the fixed cell width of the right-aligned line-number column on
// every match/diff row (D-17). Five digits cover lines up to 99999; larger numbers
// overflow gracefully (the column just widens for that row, still single-line).
const gutterWidth = 5

// renderGutter renders the right-aligned line-number column for a match row plus
// one separating cell (D-17 / UI-SPEC §Spacing). The number is painted through the
// injected Gutter style (BorderMuted faint) so there is NO raw color (SC-5); a
// selected row reuses the GutterMatchLine accent so the focused line's number reads
// stronger. The separating cell is plain so it never inherits the gutter color.
func (r Results) renderGutter(lineNumber int, selected bool) string {
	num := fmt.Sprintf("%*d", gutterWidth, lineNumber)
	style := r.styles.Gutter
	if selected {
		style = r.styles.GutterMatchLine
	}
	return style.Render(num) + r.styles.Base.Render(" ")
}

// windowAroundMatch keeps the FIRST matched span visible on a single line (D-17).
// When the whole line already fits within maxCells it returns the line and its
// submatches unchanged (lead=false). Otherwise it computes a byte window centered
// on the first submatch — so a match far past the truncation point is not hidden —
// and returns the windowed line, the submatches shifted into the window's
// coordinate space (and clipped to it), and lead=true when the window starts after
// byte 0 (the caller prepends a leading "…"). Windows snap to UTF-8 rune boundaries
// so a multibyte rune is never split. Trailing truncation/ellipsis is still applied
// downstream by the existing ansi-aware render path; this only handles the LEFT clip
// needed to bring a far-right match into view.
func windowAroundMatch(line string, subs []search.ByteRange, maxCells int) (string, []search.ByteRange, bool) {
	if maxCells < 1 {
		return line, subs, false
	}
	// Fast path: the line already fits — no windowing needed (trailing truncation,
	// if any, is handled by the downstream render).
	if len([]rune(line)) <= maxCells || len(subs) == 0 {
		return line, subs, false
	}

	// Find the first span's start; if it already lies within the first maxCells
	// runes there is nothing to bring into view — the existing trailing truncation
	// keeps it visible.
	firstStart := subs[0].Start
	if firstStart < 0 {
		firstStart = 0
	}
	if firstStart > len(line) {
		firstStart = len(line)
	}
	startRunes := utf8.RuneCountInString(line[:firstStart])
	if startRunes < maxCells {
		return line, subs, false
	}

	// Center the window on the match: place the span start roughly one-third in so
	// both leading context and the replacement that follows the span stay visible.
	// On a tight (fixed-25%) window the matched span itself must still fit, so the
	// lead is capped to leave room for the full first span (plus one cell the
	// downstream trailing-ellipsis truncation may consume) — otherwise a wide match
	// would be clipped on the right and hidden (D-17 "keep the matched span visible").
	lead := maxCells / 3
	endRunes := utf8.RuneCountInString(line[:clampByte(line, subs[0].End)])
	spanRunes := endRunes - startRunes
	if spanRunes < 0 {
		spanRunes = 0
	}
	// Reserve two cells: one for the leading "…" the caller prepends when lead>0,
	// one for the trailing "…" the downstream ansi truncation may add — so the full
	// matched span survives both clips on a tight window.
	if maxLead := maxCells - spanRunes - 2; lead > maxLead {
		lead = maxLead
	}
	if lead < 0 {
		lead = 0
	}
	winStartRunes := startRunes - lead
	if winStartRunes < 0 {
		winStartRunes = 0
	}

	// Convert the rune window-start back to a byte offset on a rune boundary.
	winStartByte := byteOffsetForRune(line, winStartRunes)
	if winStartByte <= 0 {
		return line, subs, false
	}

	windowed := line[winStartByte:]
	shifted := make([]search.ByteRange, 0, len(subs))
	for _, sm := range subs {
		s := sm.Start - winStartByte
		e := sm.End - winStartByte
		if e <= 0 {
			continue // span entirely before the window — dropped
		}
		if s < 0 {
			s = 0
		}
		shifted = append(shifted, search.ByteRange{Start: s, End: e})
	}
	return windowed, shifted, true
}

// clampByte clamps a byte offset into [0, len(s)] so a span end past the line end
// (defensive) never slices out of range when measuring its rune width.
func clampByte(s string, off int) int {
	if off < 0 {
		return 0
	}
	if off > len(s) {
		return len(s)
	}
	return off
}

// byteOffsetForRune returns the byte offset of the nth rune in s (clamped to the
// string length), so a rune-based window start maps to a valid UTF-8 boundary.
func byteOffsetForRune(s string, n int) int {
	count := 0
	for i := range s {
		if count == n {
			return i
		}
		count++
	}
	return len(s)
}
