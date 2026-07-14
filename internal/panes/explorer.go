package panes

import (
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tui-search/internal/explorer"
	"tui-search/internal/theme"
)

// treeIndent is the per-depth-level indent, in cells (matches results.go's 2-col
// match indent). Each nesting level adds this many leading cells; it is computed as
// depth*treeIndent, never a literal per level (UI-SPEC §Spacing).
const treeIndent = 2

// treeRow is one flattened node of the file-explorer tree (RESEARCH Pattern 1):
// its nesting depth (0 = the scoped-folder root), its display name and absolute
// path, and the dir/expand/loading flags the View and visibleRows() projection
// read. The model holds a flat []treeRow and the View paints only the visible
// slice, so render + navigation cost is O(viewport) — the exact shape results.go's
// Row uses, adapted from a file-header/match-boundary collapse to a depth-based one.
type treeRow struct {
	depth    int
	name     string
	path     string
	isDir    bool
	expanded bool
	loading  bool
	errored  bool // rg could not read this dir (exit 2) → "(permission denied)" status row
}

// Tree is the file-explorer's virtualized flattened-rows model — the second render
// mode of the left-bottom results region (no new pane). It mirrors Results: a flat
// []treeRow, a cursor over the VISIBLE projection, a scroll offset, and the
// visibleRows()/clampCursor()/SelectBodyRow machinery copied in shape from
// results.go, with collapse virtualized by DEPTH instead of by file-header
// boundary. The model is PURE: expansion only flips flags — the app fires the
// lazy explorer.ListDirCmd and feeds children back through InsertChildren.
type Tree struct {
	styles theme.Styles
	width  int
	height int

	rows         []treeRow
	cursor       int // index into the VISIBLE-row projection
	scrollOffset int // first visible row index (into the visible projection)

	root        string
	missing     bool   // the scoped root is absent/unreadable on disk (D-08 notice)
	spinnerView string // current spinner frame, injected like Results.SetSpinner

	// loadTokens is the per-path expansion generation used for stale-drop (D-06):
	// Expand bumps a dir's token and hands it to the app to stamp the ListDirCmd;
	// an InsertChildren whose epoch is older than the path's current token is a
	// stale read for a dir the user already collapsed/re-expanded and is dropped.
	loadTokens map[string]int
}

// NewTree builds the tree model from the injected Styles (SC-5 — the pane consumes
// injected theme.Styles only, never raw color).
func NewTree(s theme.Styles) Tree {
	return Tree{styles: s, loadTokens: make(map[string]int)}
}

// SetWidth records the resize width (border already subtracted by the caller).
func (t *Tree) SetWidth(w int) { t.width = w }

// SetHeight records the resize height.
func (t *Tree) SetHeight(h int) { t.height = h }

// SetSpinner injects the current spinner frame so a loading dir row can append it
// (reused exactly as Results.SetSpinner consumes the app's spinner.Model frame).
func (t *Tree) SetSpinner(frame string) { t.spinnerView = frame }

// SetRoot resets the tree to a single depth-0 root row for path, clearing all
// prior rows, cursor, scroll, and expansion tokens (D-05 re-root). An empty path
// signals an empty workspace (no folders) — rows stay empty so View renders the
// D-04 add-a-folder prompt instead of an empty box.
func (t *Tree) SetRoot(path string) {
	t.root = path
	t.missing = false
	t.cursor = 0
	t.scrollOffset = 0
	t.loadTokens = make(map[string]int)
	if path == "" {
		t.rows = nil
		return
	}
	t.rows = []treeRow{{
		depth:    0,
		name:     filepath.Base(path),
		path:     path,
		isDir:    true,
		expanded: true, // the root is always open so its children are visible
	}}
}

// SetMissingRoot marks the scoped root as absent/unreadable on disk (D-08): the app
// detects the folder is gone and the tree renders a "folder missing" notice pointing
// at the ctrl+f recovery instead of an empty box. It clears all rows and cursor state.
func (t *Tree) SetMissingRoot(path string) {
	t.root = path
	t.missing = true
	t.rows = nil
	t.cursor = 0
	t.scrollOffset = 0
	t.loadTokens = make(map[string]int)
}

// SetDirError marks the directory at path as a permission/read error (rg exit 2),
// clearing its loading flag and dropping any children so View renders a
// "(permission denied)" status row at child indent. Stale reads (epoch older than
// the path's current load token) and absent paths are dropped, mirroring
// InsertChildren's D-06 guard.
func (t *Tree) SetDirError(path string, epoch int) {
	if epoch < t.loadTokens[path] {
		return
	}
	for i := range t.rows {
		if t.rows[i].path != path {
			continue
		}
		t.rows[i].loading = false
		t.rows[i].errored = true
		end := t.descendantEnd(i)
		t.rows = append(t.rows[:i+1], t.rows[end:]...)
		t.clampCursor()
		return
	}
}

// bodyHeight is the pure viewport height for the tree body. Unlike Results the tree
// has no count header or truncation banner, so the whole inner height is body; it
// floors at 1 so a tiny pane never yields a zero/negative viewport.
func (t Tree) bodyHeight() int {
	if t.height < 1 {
		return 1
	}
	return t.height
}

// visibleRows projects the flattened rows to those currently visible: the entire
// subtree of a collapsed directory is skipped by depth (RESEARCH Pattern 1's
// hideDepth variant), exactly mirroring results.go's collapse virtualization so
// navigation and rendering stay O(viewport).
func (t Tree) visibleRows() []int {
	out := make([]int, 0, len(t.rows))
	hideDepth := -1 // when >=0, skip rows deeper than a collapsed dir
	for i, r := range t.rows {
		if hideDepth >= 0 && r.depth > hideDepth {
			continue
		}
		hideDepth = -1
		out = append(out, i)
		if r.isDir && !r.expanded {
			hideDepth = r.depth // hide this dir's descendants
		}
	}
	return out
}

// clampCursor keeps the cursor within the visible-row range and pins the scroll
// offset so the cursor stays inside the body viewport and the last row never
// scrolls off the bottom — copied in shape from results.go clampCursor.
func (t *Tree) clampCursor() {
	vis := t.visibleRows()
	if len(vis) == 0 {
		t.cursor = 0
		t.scrollOffset = 0
		return
	}
	if t.cursor < 0 {
		t.cursor = 0
	}
	if t.cursor > len(vis)-1 {
		t.cursor = len(vis) - 1
	}
	body := t.bodyHeight()
	if t.cursor < t.scrollOffset {
		t.scrollOffset = t.cursor
	}
	if t.cursor >= t.scrollOffset+body {
		t.scrollOffset = t.cursor - body + 1
	}
	if maxOffset := len(vis) - body; t.scrollOffset > maxOffset {
		t.scrollOffset = maxOffset
	}
	if t.scrollOffset < 0 {
		t.scrollOffset = 0
	}
}

// MoveDown advances the cursor one visible row (D-07 ↓).
func (t *Tree) MoveDown() { t.cursor++; t.clampCursor() }

// MoveUp retreats the cursor one visible row (D-07 ↑).
func (t *Tree) MoveUp() { t.cursor--; t.clampCursor() }

// rowIndexAt resolves a VISIBLE-projection index to its index in the raw rows
// slice. ok=false when visIdx is out of range.
func (t Tree) rowIndexAt(visIdx int) (int, bool) {
	vis := t.visibleRows()
	if visIdx < 0 || visIdx >= len(vis) {
		return 0, false
	}
	return vis[visIdx], true
}

// descendantEnd returns the exclusive end index of the contiguous descendant block
// of the row at ri (all following rows deeper than ri's depth).
func (t Tree) descendantEnd(ri int) int {
	parentDepth := t.rows[ri].depth
	end := ri + 1
	for end < len(t.rows) && t.rows[end].depth > parentDepth {
		end++
	}
	return end
}

// Expand opens the collapsed directory at the given VISIBLE index (D-07 →): it sets
// expanded+loading and bumps the dir's load token, returning the dir path and the
// fresh token so the app can stamp explorer.ListDirCmd for the D-06 stale-drop.
// ok=false when the index is out of range, not a directory, or already expanded (the
// app treats an already-expanded → as "move to first child", not a re-expand).
func (t *Tree) Expand(visIdx int) (path string, token int, ok bool) {
	ri, in := t.rowIndexAt(visIdx)
	if !in {
		return "", 0, false
	}
	row := &t.rows[ri]
	if !row.isDir || row.expanded {
		return "", 0, false
	}
	row.expanded = true
	row.loading = true
	t.loadTokens[row.path]++
	t.clampCursor()
	return row.path, t.loadTokens[row.path], true
}

// Collapse closes the expanded directory at the given VISIBLE index (D-07 ←): it
// clears expanded and drops the dir's descendant rows so the whole subtree is
// hidden, then re-clamps the cursor into the shrunken visible range. A no-op on a
// file row or an already-collapsed dir.
func (t *Tree) Collapse(visIdx int) {
	ri, in := t.rowIndexAt(visIdx)
	if !in {
		return
	}
	row := &t.rows[ri]
	if !row.isDir || !row.expanded {
		return
	}
	row.expanded = false
	end := t.descendantEnd(ri)
	t.rows = append(t.rows[:ri+1], t.rows[end:]...)
	t.clampCursor()
}

// InsertChildren inserts the lazily-listed children of path at parentDepth+1,
// directly after the parent row, clearing the parent's loading flag (D-06). It is
// idempotent per read: any existing descendants of the parent are replaced so a
// re-expand re-read never duplicates rows. A stale insert — epoch older than the
// path's current load token — is DROPPED (the user already collapsed/re-expanded, or
// the tree was re-rooted). An insert for a path no longer present is also dropped.
func (t *Tree) InsertChildren(path string, kids []explorer.Child, epoch int) {
	if epoch < t.loadTokens[path] {
		return // stale read for a dir whose token has since advanced
	}
	pi := -1
	for i := range t.rows {
		if t.rows[i].path == path {
			pi = i
			break
		}
	}
	if pi == -1 {
		return // parent gone (re-rooted / collapsed away)
	}
	t.rows[pi].loading = false
	t.rows[pi].errored = false // a successful read clears a prior permission error

	parentDepth := t.rows[pi].depth
	end := t.descendantEnd(pi)

	inserted := make([]treeRow, 0, len(kids))
	for _, k := range kids {
		inserted = append(inserted, treeRow{
			depth: parentDepth + 1,
			name:  k.Name,
			path:  filepath.Join(path, k.Name),
			isDir: k.IsDir,
		})
	}

	// Splice: rows[:pi+1] + inserted + rows[end:]. Build a fresh slice so the
	// append at pi+1 can never overwrite the tail we still need.
	tail := append([]treeRow(nil), t.rows[end:]...)
	t.rows = append(t.rows[:pi+1], inserted...)
	t.rows = append(t.rows, tail...)
	t.clampCursor()
}

// SelectBodyRow moves the cursor to the row rendered at bodyRowOffset (0-based) from
// the TOP of the tree body viewport (mouse click hit-test), resolving against the
// SAME start renderBody paints from so the click maps to the row under the cursor
// even at a non-zero scroll offset. Copied in shape from results.go SelectBodyRow.
func (t *Tree) SelectBodyRow(bodyRowOffset int) {
	t.SelectVisibleRow(t.visibleStart() + bodyRowOffset)
}

// visibleStart returns the visible-projection index of the FIRST row the body
// paints, reproducing the render start clamp so a hit-test resolves against the same
// top row the user sees (not a stale scrollOffset).
func (t Tree) visibleStart() int {
	vis := t.visibleRows()
	body := t.bodyHeight()
	start := t.scrollOffset
	if maxStart := len(vis) - body; start > maxStart {
		start = maxStart
	}
	if start < 0 {
		start = 0
	}
	return start
}

// SelectVisibleRow moves the cursor to the i-th VISIBLE row (clamped by clampCursor,
// so an out-of-range click selects the nearest valid row rather than panicking) and
// re-syncs the scroll offset, mirroring keyboard navigation.
func (t *Tree) SelectVisibleRow(i int) { t.cursor = i; t.clampCursor() }

// Selected returns the path and dir/file kind of the row under the cursor. ok=false
// when the tree is empty or the cursor is out of range (D-07 selection accessor,
// same shape as Results.SelectedMatch).
func (t Tree) Selected() (path string, isDir bool, ok bool) {
	vis := t.visibleRows()
	if t.cursor < 0 || t.cursor >= len(vis) {
		return "", false, false
	}
	row := t.rows[vis[t.cursor]]
	return row.path, row.isDir, true
}

// CursorRow reports the path, dir/file kind, and expanded state of the row under the
// cursor (D-07 arrow-key routing). It mirrors Selected() but additionally exposes
// expanded so the app can distinguish → expand (a collapsed dir) from → step-into (an
// expanded dir), and ← collapse (an expanded dir) from ← jump-to-parent (a collapsed
// dir or a file). ok=false when the tree is empty or the cursor is out of range.
func (t Tree) CursorRow() (path string, isDir, expanded, ok bool) {
	vis := t.visibleRows()
	if t.cursor < 0 || t.cursor >= len(vis) {
		return "", false, false, false
	}
	row := t.rows[vis[t.cursor]]
	return row.path, row.isDir, row.expanded, true
}

// ExpandCursor opens the collapsed directory under the cursor (D-07 →). It sets
// expanded+loading and STAMPS the dir's load token with epoch (the app's treeEpoch)
// rather than an independent per-path counter, so the Update-side treeEpoch stale-drop
// and this per-path InsertChildren/SetDirError guard share one epoch space and AGREE —
// a re-read on every expand (D-08) is never wrongly dropped after a collapse+re-expand.
// It returns the dir path so the app can fire explorer.ListDirCmd(epoch, path). ok=false
// on a file row, an already-expanded dir, or an out-of-range cursor.
func (t *Tree) ExpandCursor(epoch int) (path string, ok bool) {
	ri, in := t.rowIndexAt(t.cursor)
	if !in {
		return "", false
	}
	row := &t.rows[ri]
	if !row.isDir || row.expanded {
		return "", false
	}
	row.expanded = true
	row.loading = true
	t.loadTokens[row.path] = epoch
	t.clampCursor()
	return row.path, true
}

// CollapseCursor closes the expanded directory under the cursor (D-07 ←), dropping its
// subtree and re-clamping the cursor. A no-op on a file row or an already-collapsed dir.
func (t *Tree) CollapseCursor() { t.Collapse(t.cursor) }

// SelectParent moves the cursor to the nearest ancestor row — the closest preceding
// VISIBLE row shallower than the cursor row (D-07 ← "jump to parent" on a collapsed dir
// or a file). It is a no-op at the root (depth 0) or when the tree is empty; the parent
// is always visible because the cursor row itself is visible.
func (t *Tree) SelectParent() {
	vis := t.visibleRows()
	if t.cursor < 0 || t.cursor >= len(vis) {
		return
	}
	curDepth := t.rows[vis[t.cursor]].depth
	if curDepth == 0 {
		return
	}
	for i := t.cursor - 1; i >= 0; i-- {
		if t.rows[vis[i]].depth < curDepth {
			t.cursor = i
			t.clampCursor()
			return
		}
	}
}

// --- Layout + render -------------------------------------------------------

// View renders the bordered tree pane into the SAME left-bottom box region as the
// results pane (no new pane). Focus changes ONLY the border color (D-08/D-09) via the
// shared paneStyle/paneOuter helpers. The body is virtualized — only the visible row
// slice is painted (O(viewport)). A missing root shows the recovery notice; an empty
// workspace (no root) reuses the verbatim D-04 add-a-folder prompt.
func (t Tree) View(focused bool) string {
	style := paneStyle(t.styles, focused).Width(paneOuter(t.width))
	if t.height > 0 {
		style = style.Height(paneOuter(t.height))
	}

	var body string
	switch {
	case t.missing:
		body = t.renderMissingRoot()
	case len(t.rows) == 0:
		body = t.renderEmptyWorkspace()
	default:
		body = t.renderBody(t.bodyHeight())
	}
	return style.Render(body)
}

// renderEmptyWorkspace reuses the VERBATIM results.go empty-workspace copy (D-04
// parity) so the two view-modes speak identically — the tree never authors new copy.
func (t Tree) renderEmptyWorkspace() string {
	return lipgloss.JoinVertical(
		lipgloss.Left,
		t.styles.Base.Render("No folders in this workspace"),
		t.styles.Banner.Render("Press f to add a folder to search."),
	)
}

// renderMissingRoot composes the two-line missing-root notice (D-08): a calm-cyan
// warning heading plus the ctrl+f recovery sub-line, mirroring the Phase 4
// two-line empty-workspace pattern. It never dead-ends — it points at the fix.
func (t Tree) renderMissingRoot() string {
	return lipgloss.JoinVertical(
		lipgloss.Left,
		t.styles.Missing.Render("folder missing"),
		t.styles.Banner.Render("Check the folder still exists, or pick another with ctrl+f."),
	)
}

// renderBody paints only rows[start : start+bodyHeight] of the VISIBLE projection —
// the virtualization (render cost O(bodyHeight)). A non-selectable status row
// ("(empty)"/"(permission denied)") is emitted at child indent beneath its dir so
// the surrounding tree stays visible. Copied in shape from results.go renderBody.
func (t Tree) renderBody(bodyHeight int) string {
	vis := t.visibleRows()
	start := t.scrollOffset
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

	bodyWidth := t.width
	if bodyWidth < 1 {
		bodyWidth = 1
	}

	var lines []string
	for i := start; i < end; i++ {
		ri := vis[i]
		row := t.rows[ri]
		lines = append(lines, t.renderRow(row, i == t.cursor, bodyWidth))
		if status := t.statusLine(ri, row); status != "" {
			lines = append(lines, status)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n")
}

// renderRow renders one tree row: a depth*2 indent, a fixed 2-cell prefix column
// (▾ / ▸ for an expanded/collapsed dir, two spaces for a file), then the label (a
// trailing "/" on dirs). Every label passes through stripControls BEFORE styling so
// a crafted filename cannot emit terminal escapes (T-51-04 / V5). The style is
// TreeSelected for the cursored row, else TreeDir/TreeFile. A loading dir appends one
// gap cell + the injected spinner frame. Every glyph is single-cell (▾/▸ only — no
// emoji, per the commit-66a8006 alignment regression).
func (t Tree) renderRow(row treeRow, selected bool, bodyWidth int) string {
	prefix := "  " // file: two-space alignment column (fixed-width prefix, no ragged edge)
	if row.isDir {
		if row.expanded {
			prefix = "▾ "
		} else {
			prefix = "▸ "
		}
	}

	label := stripControls(row.name) // untrusted filename display data (T-51-04)
	if row.isDir {
		label += "/"
	}
	text := strings.Repeat(" ", row.depth*treeIndent) + prefix + label

	style := t.styles.TreeFile
	if row.isDir {
		style = t.styles.TreeDir
	}
	if selected {
		style = t.styles.TreeSelected
	}

	if bodyWidth > 0 {
		text = truncateCells(text, bodyWidth)
	}
	rendered := style.Render(text)
	if row.loading && t.spinnerView != "" {
		rendered += " " + t.spinnerView // one gap cell + the spinner frame
	}
	return rendered
}

// statusLine returns the non-selectable status row rendered at child indent beneath
// an expanded directory, or "" when none applies. A permission error yields
// "(permission denied)" (calm-cyan warning); an expanded, done-loading dir with no
// children yields "(empty)" (muted banner). A still-loading dir has no status row —
// its spinner is shown on the dir row itself.
func (t Tree) statusLine(ri int, row treeRow) string {
	if !row.isDir || !row.expanded {
		return ""
	}
	childIndent := strings.Repeat(" ", (row.depth+1)*treeIndent)
	if row.errored {
		return t.styles.Missing.Render(childIndent + "(permission denied)")
	}
	if row.loading {
		return ""
	}
	if t.descendantEnd(ri) == ri+1 { // no descendant rows → empty directory
		return t.styles.Banner.Render(childIndent + "(empty)")
	}
	return ""
}

// stripControls removes ANSI escape sequences then drops any remaining control
// characters — C0 (incl. a bare ESC 0x1b), DEL (0x7f), and the 8-bit C1 controls
// (U+0080–U+009F, incl. the 8-bit CSI U+009B) — while preserving tabs. It is the
// tree's row-label sanitizer (T-51-04 / V5): filenames are untrusted display data, so
// a crafted name cannot emit a terminal escape. The logic is IDENTICAL to
// preview/load.go stripControls, replicated here so panes never imports preview.
func stripControls(s string) string {
	s = ansi.Strip(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\t' {
			b.WriteRune(r)
			continue
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
