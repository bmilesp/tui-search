package panes

import (
	"path/filepath"

	"tui-search/internal/explorer"
	"tui-search/internal/theme"
)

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
