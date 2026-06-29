package panes

import (
	"os"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"tui-search/internal/theme"
	"tui-search/internal/workspace"
)

// modalMaxWidth caps the dialog width so it never spans an ultra-wide terminal
// (UI-SPEC: clamp to min(width-8, 72)). The -8 leaves a margin around the
// centered overlay.
const modalMaxWidth = 72

// FoldersModal is the project's first reusable centered modal overlay, REDESIGNED
// for D-20 (verification feedback 2026-06-28) into a single SELECTABLE LIST: one
// row per workspace folder PLUS a final "+ add new folder" row. The cursor ranges
// over [0, len(folders)] — index len(folders) is the add row (AddRowSelected()).
// The ARROW KEYS move the selection through ALL rows (folders + add row, wrapping);
// Tab is NOT a navigation key — on the add row it completes the add-row directory
// suggestion (D-20 AMENDED 2026-06-28). While the add row is selected the path
// textinput is Focus()ed and captures
// printable keys (with directory suggestions, D-02); on a folder row the input is
// Blur()ed and captures NOTHING. A folder-row delete is now EXPLICIT: BeginDelete
// arms a pending y/n confirm and RemoveSelected fires ONLY on ConfirmDelete —
// overriding Phase 4 D-11's no-confirmation remove for THIS modal, since deletes
// are now an explicit action. The add row captures `del`/`d` as literal text, so a
// delete can NEVER fire mid-type (the D-15 focus rule). It owns ONLY its own state
// and renders a bordered dialog STRING — the app centers it via lipgloss.Place.
// Like every pane it consumes the injected theme.Styles and references no raw color
// (SC-5 — no hex literal, no lipgloss.Color in this file).
type FoldersModal struct {
	styles        theme.Styles
	folders       []workspace.FolderState // current folders + runtime missing flags (D-08)
	cursor        int                     // selected row: [0, len(folders)] — index len(folders) is the add row
	addInput      textinput.Model         // add-folder field with built-in suggestions (D-02)
	errMsg        string                  // inline add-validation error (D-03); empty when none
	pendingDelete bool                    // D-20 REDESIGNED: a folder-row delete awaits y/n confirmation
	width         int
	height        int
}

// NewFoldersModal builds the modal from the injected Styles. The add-folder
// input enables the built-in textinput completer (ShowSuggestions) so that, on the
// add row, Tab ACCEPTS the matched directory candidate (D-02 — no external completer
// dep; Tab reaches the input because it is not a modal navigation key, D-20 AMENDED
// 2026-06-28). The add
// input starts Blurred: on open the cursor sits on the first folder row (or the add
// row when the list is empty), and syncAddFocus drives the focus from the selection.
func NewFoldersModal(s theme.Styles) FoldersModal {
	ti := textinput.New()
	ti.Prompt = "add folder: "
	ti.Placeholder = "type a path"
	ti.ShowSuggestions = true // built-in Tab-completion (D-02)
	m := FoldersModal{
		styles:   s,
		addInput: ti,
	}
	m.syncAddFocus()
	return m
}

// addRowIndex is the cursor index of the "+ add new folder" row — always the slot
// just past the last folder (D-20 REDESIGNED).
func (m FoldersModal) addRowIndex() int { return len(m.folders) }

// AddRowSelected reports whether the cursor is on the "+ add new folder" row
// (D-20 REDESIGNED). The app router uses this to decide whether Enter adds a folder
// and whether printable keys forward to the add input as literal text.
func (m FoldersModal) AddRowSelected() bool { return m.cursor == m.addRowIndex() }

// ConfirmingDelete reports whether a folder-row delete is awaiting y/n confirmation
// (D-20 REDESIGNED). The app router reads it to gate `y`/`n` and to swallow other keys.
func (m FoldersModal) ConfirmingDelete() bool { return m.pendingDelete }

// BeginDelete arms the pending y/n confirmation for the selected FOLDER row
// (D-20 REDESIGNED). It is a no-op on the add row (nothing to delete) — so the
// destructive path can never start while the user is typing a path.
func (m *FoldersModal) BeginDelete() {
	if m.AddRowSelected() || len(m.folders) == 0 {
		return
	}
	m.pendingDelete = true
}

// ConfirmDelete removes the cursored folder (RemoveSelected) and clears the pending
// state (D-20 REDESIGNED). It returns whether a folder was actually removed so the
// app reseeds + re-clamps the D-21 scope only on a real removal.
func (m *FoldersModal) ConfirmDelete() bool {
	if !m.pendingDelete {
		return false
	}
	removed := m.RemoveSelected()
	m.pendingDelete = false
	return removed
}

// CancelDelete clears the pending y/n confirmation without removing anything
// (D-20 REDESIGNED) — the n/esc path.
func (m *FoldersModal) CancelDelete() { m.pendingDelete = false }

// SelectRow selects row i (a folder row or the add row), clamped into
// [0, len(folders)] (D-20 REDESIGNED). It is the seam a mouse click uses to
// select/activate a row, and the test seam for positioning the cursor. It re-syncs
// the add-input focus so only the add row captures text.
func (m *FoldersModal) SelectRow(i int) {
	m.cursor = i
	m.clampCursor()
	m.syncAddFocus()
}

// syncAddFocus Focus()es the add textinput when the add row is selected and Blur()s
// it otherwise (D-20 REDESIGNED) — so only the add row blinks a cursor and only the
// add row captures printable keys. Called by every move/select helper.
func (m *FoldersModal) syncAddFocus() {
	if m.AddRowSelected() {
		m.addInput.Focus()
		return
	}
	m.addInput.Blur()
}

// SetAddInputForTest sets the add-folder input value directly — a test seam used by
// the app layer to stage a path before driving Enter (AddCurrent) without simulating
// each keystroke. Mirrors the AddInputValue read seam.
func (m *FoldersModal) SetAddInputForTest(v string) { m.addInput.SetValue(v) }

// SelectedIndexForTest exposes the current cursor index for tests asserting list
// navigation (D-20 REDESIGNED). It is a read-only test seam — the app never depends
// on the raw index.
func (m FoldersModal) SelectedIndexForTest() int { return m.cursor }

// AddInputFocusedForTest reports whether the add textinput is currently focused — a
// read-only test seam to assert that only the add row captures text (D-20 REDESIGNED).
func (m FoldersModal) AddInputFocusedForTest() bool { return m.addInput.Focused() }

// SetFolders replaces the folder list (the app passes the on-open re-validated
// FolderState slice from workspace.ReValidate — D-08) and clamps the cursor.
func (m *FoldersModal) SetFolders(fs []workspace.FolderState) {
	m.folders = fs
	m.clampCursor()
	m.syncAddFocus()
}

// Folders returns the current folder state slice (path + missing flag).
func (m FoldersModal) Folders() []workspace.FolderState { return m.folders }

// FolderPaths returns just the Path fields, in order — the app uses this to
// re-seed m.paths and to snapshot the Workspace (the missing flag is runtime-
// only and never persisted — D-08/T-04-10).
func (m FoldersModal) FolderPaths() []string {
	paths := make([]string, len(m.folders))
	for i, f := range m.folders {
		paths[i] = f.Path
	}
	return paths
}

// Err returns the current inline add-validation error (empty when none).
func (m FoldersModal) Err() string { return m.errMsg }

// AddInputValue returns the current text in the add-folder input (used by tests
// to assert that literal path characters reach the field rather than being
// swallowed as modal commands — CR-01 / D-20).
func (m FoldersModal) AddInputValue() string { return m.addInput.Value() }

// MoveUp moves the selection up one row (D-20 REDESIGNED — wraps across the N+1
// rows: from folder 0 it wraps to the add row).
func (m *FoldersModal) MoveUp() {
	n := len(m.folders) + 1 // N folders + the add row
	m.cursor = (m.cursor - 1 + n) % n
	m.syncAddFocus()
}

// MoveDown moves the selection down one row (D-20 REDESIGNED — wraps across the
// N+1 rows: from the add row it wraps to folder 0).
func (m *FoldersModal) MoveDown() {
	n := len(m.folders) + 1 // N folders + the add row
	m.cursor = (m.cursor + 1) % n
	m.syncAddFocus()
}

// clampCursor keeps the cursor within [0, len(folders)] — the add-row index is the
// upper bound now (D-20 REDESIGNED: +1 over the folder count).
func (m *FoldersModal) clampCursor() {
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor > len(m.folders) { // len(folders) IS the valid add-row index
		m.cursor = len(m.folders)
	}
}

// Update forwards a message (a typed key while the add row owns input) to the
// add-folder textinput, then repopulates the directory suggestions from the new
// value's parent dir (D-02). The app routes navigation/commands directly and sends
// every OTHER key here ONLY while the add row is selected, so Tab is suggestion-
// accept (NOT pane-cycle — Pitfall 4) and d/x are literal path text (D-20).
func (m *FoldersModal) Update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	m.addInput, cmd = m.addInput.Update(msg)
	refreshSuggestions(&m.addInput)
	return cmd
}

// SetWidth fans the resize width into the add input and records the clamped
// modal width (min(width-8, 72) per UI-SPEC).
func (m *FoldersModal) SetWidth(w int) {
	m.width = clampModalWidth(w)
	inner := m.width - 6 // border (2) + interior L/R padding (4)
	if inner < 1 {
		inner = 1
	}
	m.addInput.SetWidth(inner)
}

// SetHeight records the allotted height.
func (m *FoldersModal) SetHeight(h int) { m.height = h }

// clampModalWidth applies the UI-SPEC min(width-8, 72) clamp with a small floor
// so a tiny terminal still yields a usable (if narrow) dialog.
func clampModalWidth(termWidth int) int {
	w := termWidth - 8
	if w > modalMaxWidth {
		w = modalMaxWidth
	}
	if w < 20 {
		w = 20
	}
	return w
}

// refreshSuggestions repopulates the textinput's suggestion list from the
// directory of the currently-typed value (RESEARCH Pattern 3). It splits the
// value into dir/frag, defaults the dir to ".", reads the dir, keeps only
// child DIRECTORIES whose name has the typed fragment as a prefix, and sets the
// suggestions to FULL candidate paths (dir+name) — NEVER bare basenames, since
// textinput matches a suggestion only when the whole value is a prefix of it
// (Pitfall 2).
func refreshSuggestions(ti *textinput.Model) {
	dir, frag := filepath.Split(ti.Value())
	if dir == "" {
		dir = "."
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		ti.SetSuggestions(nil)
		return
	}
	var sugg []string
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), frag) {
			sugg = append(sugg, filepath.Join(dir, e.Name())) // FULL path (Pitfall 2)
		}
	}
	ti.SetSuggestions(sugg)
}

// AddCurrent validates and adds the path currently in the add input (D-03). It
// returns true ONLY when a folder was appended (telling the app a save +
// paths-reseed is due). It resolves the typed value to an ABSOLUTE path FIRST,
// then validates and stores that same absolute path — so the validated entity
// and the persisted entity always agree, even if the process CWD later changes
// (WR-04; the phase removed the implicit-CWD assumption, D-04). A path that does
// not exist sets errMsg "path not found: <abs>" and returns false; a path that
// exists but is not a directory sets "not a directory: <abs>" and returns false;
// a path already in the list sets "already added: <abs>" and returns false so
// the same folder can never be added twice (CR-02 — duplicate path operands
// would otherwise be passed to ripgrep, doubling every match). On success it
// appends a FolderState, clears the input and the error, and returns true.
func (m *FoldersModal) AddCurrent() bool {
	value := strings.TrimSpace(m.addInput.Value())
	if value == "" {
		return false
	}
	// Absolutize first, then validate the absolute path so what we stat is what
	// we store (WR-04). filepath.Abs already cleans the path, normalizing e.g.
	// trailing slashes and "." segments before the duplicate comparison.
	abs, err := filepath.Abs(value)
	if err != nil {
		m.errMsg = "path not found: " + value
		return false
	}
	fi, err := os.Stat(abs)
	if err != nil {
		m.errMsg = "path not found: " + abs
		return false
	}
	if !fi.IsDir() {
		m.errMsg = "not a directory: " + abs
		return false
	}
	// Reject a folder already present (compared on the absolutized path that is
	// actually persisted) so ripgrep never receives duplicate path operands (CR-02).
	for _, f := range m.folders {
		if f.Path == abs {
			m.errMsg = "already added: " + abs
			return false
		}
	}
	m.folders = append(m.folders, workspace.FolderState{Path: abs})
	m.addInput.SetValue("")
	m.addInput.SetSuggestions(nil)
	m.errMsg = ""
	// The cursor stays on the add row (now the slot past the freshly-appended folder)
	// so the user can immediately add another; clampCursor keeps it in range.
	m.clampCursor()
	m.syncAddFocus()
	return true
}

// RemoveSelected drops the folder under the cursor and re-clamps the cursor into
// the new [0, len(folders)] range (D-20 REDESIGNED). It returns true when a folder
// was removed (a save + reseed is due), false when the cursor is not on a folder row
// (the add row) or the list is empty. The actual user-facing remove is gated behind
// ConfirmDelete (the y/n confirm) — RemoveSelected itself is the unguarded primitive.
func (m *FoldersModal) RemoveSelected() bool {
	if m.cursor < 0 || m.cursor >= len(m.folders) {
		return false
	}
	m.folders = append(m.folders[:m.cursor], m.folders[m.cursor+1:]...)
	m.clampCursor()
	m.syncAddFocus()
	return true
}

// View renders the bordered dialog STRING (the app centers it via lipgloss.Place —
// the modal never places itself). It paints the Title-Case title, each folder row
// (▸ cursor + " (missing)" suffix), then the final "+ add new folder" row (bold/
// selected when AddRowSelected, with the add input shown beneath it while selected),
// an inline error under the input when set, the inline delete-confirm line
// `delete <path>? (y/n)` while ConfirmingDelete(), and the selection-aware hint
// lines. Color comes ONLY from the injected Styles (SC-5).
func (m FoldersModal) View() string {
	var rows []string

	// Title (Title Case per UI-SPEC) — reuse the bold-lavender field label role.
	rows = append(rows, m.styles.FieldLabelActive.Render("Workspace Folders"))

	// Folder list (or the empty-list copy).
	if len(m.folders) == 0 {
		rows = append(rows, m.styles.Banner.Render("(no folders yet — select the add row below)"))
	} else {
		for i, f := range m.folders {
			rows = append(rows, m.renderFolderRow(i, f))
		}
	}

	// The "+ add new folder" row, selected/bold when the cursor is on it.
	rows = append(rows, m.renderAddRow())
	// While the add row is selected, show the path input beneath it.
	if m.AddRowSelected() {
		rows = append(rows, m.addInput.View())
		if m.errMsg != "" {
			rows = append(rows, m.styles.ModalError.Render(m.errMsg))
		}
	}

	// Inline delete-confirm line (themed via ModalError) when awaiting y/n.
	if m.pendingDelete && m.cursor >= 0 && m.cursor < len(m.folders) {
		confirm := "delete " + m.folders[m.cursor].Path + "? (y/n)"
		rows = append(rows, "")
		rows = append(rows, m.styles.ModalError.Render(confirm))
	}

	rows = append(rows, "")

	// Selection-aware hint lines (BorderMuted via the Banner role).
	switch {
	case m.pendingDelete:
		rows = append(rows, m.styles.Banner.Render("y to delete · n/esc to cancel"))
	case m.AddRowSelected():
		rows = append(rows, m.styles.Banner.Render("type a path · tab complete · enter to add · ↑/↓ select"))
		rows = append(rows, m.styles.Banner.Render("esc to close"))
	default:
		rows = append(rows, m.styles.Banner.Render("del/d remove · ↑/↓ select · esc to close"))
	}

	body := lipgloss.JoinVertical(lipgloss.Left, rows...)

	style := m.styles.Modal
	if m.width > 0 {
		style = style.Width(m.width)
	}
	return style.Render(body)
}

// renderFolderRow renders one folder row with a ▸ cursor on the selected row
// (bold lavender via SelectedRow) and a " (missing)" Missing-styled suffix when
// the folder no longer resolves to a directory (D-08). The add-row selection never
// highlights a folder row (the cursor is on the add row then).
func (m FoldersModal) renderFolderRow(i int, f workspace.FolderState) string {
	marker := "  "
	selected := i == m.cursor && !m.AddRowSelected()
	if selected {
		marker = "▸ "
	}
	text := marker + f.Path
	var rendered string
	if selected {
		rendered = m.styles.SelectedRow.Bold(true).Render(text)
	} else {
		rendered = m.styles.Base.Render(text)
	}
	if f.Missing {
		rendered += m.styles.Missing.Render(" (missing)")
	}
	return rendered
}

// renderAddRow renders the final "+ add new folder" row, highlighted (SelectedRow +
// bold) when the cursor is on it, otherwise plain (D-20 REDESIGNED).
func (m FoldersModal) renderAddRow() string {
	marker := "  "
	if m.AddRowSelected() {
		marker = "▸ "
	}
	text := marker + "+ add new folder"
	if m.AddRowSelected() {
		return m.styles.SelectedRow.Bold(true).Render(text)
	}
	return m.styles.Base.Render(text)
}
