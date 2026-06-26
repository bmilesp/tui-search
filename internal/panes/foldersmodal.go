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

// FoldersModal is the project's first reusable centered modal overlay (D-01): a
// folder list with per-folder missing flags, an add-folder textinput with
// built-in path tab-completion (D-02), and an inline add-validation error
// (D-03). It owns ONLY its own state and renders a bordered dialog STRING — the
// app centers it via lipgloss.Place (the modal does not place itself). Like
// every pane it consumes the injected theme.Styles and references no raw color
// (SC-5 — no hex literal, no lipgloss.Color in this file).
//
// It is built as the reusable dialog pattern Phase 5 (confirm) and Phase 7
// (named-workspace) reuse.
type FoldersModal struct {
	styles   theme.Styles
	folders  []workspace.FolderState // current folders + runtime missing flags (D-08)
	cursor   int                     // selected folder row (clamped to range)
	addInput textinput.Model         // add-folder field with built-in suggestions (D-02)
	errMsg   string                  // inline add-validation error (D-03); empty when none
	focus    modalFocus              // which surface (input vs list) owns input (D-20)
	width    int
	height   int
}

// modalFocus is the folders-modal's input/list focus discriminator (D-20). It
// applies the D-15 focus rule INSIDE the modal: while the path INPUT is focused a
// printable key (`d`/`x`) types literally; only while the folder LIST is focused
// can a delete command fire. This makes the accidental-mid-typing-delete bug
// structurally impossible — the app router (handleModalKey) reads FocusedList() to
// decide whether d/x are a remove command or literal text.
type modalFocus int

const (
	focusInput modalFocus = iota // the add-folder path input owns input (default on open)
	focusList                    // the folder list owns input — d/x delete here
)

// NewFoldersModal builds the modal from the injected Styles. The add-folder
// input enables the built-in textinput completer (ShowSuggestions) so Tab
// accepts/cycles directory candidates (D-02 — no external completer dep).
func NewFoldersModal(s theme.Styles) FoldersModal {
	ti := textinput.New()
	ti.Prompt = "add folder: "
	ti.Placeholder = "type a path"
	ti.ShowSuggestions = true // built-in Tab-completion (D-02)
	ti.Focus()
	return FoldersModal{
		styles:   s,
		addInput: ti,
		focus:    focusInput, // input is the default focus (type-a-path-first flow, D-20)
	}
}

// FocusedList reports whether the folder LIST currently owns input (D-20). The app
// router calls this to gate the delete command: d/delete/x remove the selected
// folder ONLY when this returns true; while the input is focused those keys are
// literal path text.
func (m FoldersModal) FocusedList() bool { return m.focus == focusList }

// InputFocused reports whether the add-folder PATH INPUT currently owns input
// (the inverse of FocusedList) — the predicate the app router uses to forward
// d/x to the textinput as literal text rather than treating them as commands (D-20).
func (m FoldersModal) InputFocused() bool { return m.focus == focusInput }

// ToggleFocus flips focus between the add-folder input and the folder list (D-20,
// driven by Tab). It Focus()es the add input when switching to the input and
// Blur()s it when switching to the list, so the textinput cursor only blinks on the
// live surface and the list keys (d/x to delete, arrows to navigate) are reachable
// without the input swallowing them.
func (m *FoldersModal) ToggleFocus() {
	if m.focus == focusInput {
		m.focus = focusList
		m.addInput.Blur()
		return
	}
	m.focus = focusInput
	m.addInput.Focus()
}

// SetAddInputForTest sets the add-folder input value directly — a test seam used by
// the app layer to stage a path before driving Enter (AddCurrent) without simulating
// each keystroke. Mirrors the AddInputValue read seam.
func (m *FoldersModal) SetAddInputForTest(v string) { m.addInput.SetValue(v) }

// SelectedIndexForTest exposes the current cursor index for tests asserting list
// navigation while the list is focused (D-20). It is a read-only test seam — the
// app never depends on the raw index.
func (m FoldersModal) SelectedIndexForTest() int { return m.cursor }

// SetFolders replaces the folder list (the app passes the on-open re-validated
// FolderState slice from workspace.ReValidate — D-08) and clamps the cursor.
func (m *FoldersModal) SetFolders(fs []workspace.FolderState) {
	m.folders = fs
	m.clampCursor()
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
// swallowed as modal commands — CR-01).
func (m FoldersModal) AddInputValue() string { return m.addInput.Value() }

// MoveUp moves the selection up one folder row (clamped at the top).
func (m *FoldersModal) MoveUp() {
	m.cursor--
	m.clampCursor()
}

// MoveDown moves the selection down one folder row (clamped at the bottom).
func (m *FoldersModal) MoveDown() {
	m.cursor++
	m.clampCursor()
}

// clampCursor keeps the cursor within the folder-row range.
func (m *FoldersModal) clampCursor() {
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor > len(m.folders)-1 {
		m.cursor = len(m.folders) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

// Update forwards a message (a typed key while the modal owns input) to the
// add-folder textinput, then repopulates the directory suggestions from the new
// value's parent dir (D-02). The app routes Esc/Enter/x/↑/↓ directly and sends
// every OTHER key here, so Tab is suggestion-accept (NOT pane-cycle — Pitfall 4).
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
	return true
}

// RemoveSelected drops the folder under the cursor (D-11 remove; reversible, no
// confirmation). It returns true when a folder was removed (a save + reseed is
// due), false when the list is empty. The cursor is re-clamped after removal.
func (m *FoldersModal) RemoveSelected() bool {
	if m.cursor < 0 || m.cursor >= len(m.folders) {
		return false
	}
	m.folders = append(m.folders[:m.cursor], m.folders[m.cursor+1:]...)
	m.clampCursor()
	return true
}

// View renders the bordered dialog STRING (the app centers it via
// lipgloss.Place — the modal never places itself). It paints the Title-Case
// title, the folder list with a ▸ cursor on the active row and a " (missing)"
// suffix on missing rows, the empty-list copy when there are no folders, the
// add input, the inline error directly under it when set, and the faint hint
// lines. Color comes ONLY from the injected Styles (SC-5).
func (m FoldersModal) View() string {
	var rows []string

	// Title (Title Case per UI-SPEC) — reuse the bold-lavender field label role.
	rows = append(rows, m.styles.FieldLabelActive.Render("Workspace Folders"))

	// A "Folders" list header that renders lavender (FieldLabelActive) when the LIST
	// owns focus, otherwise plain bold — so the user can see which surface is live
	// (D-20). Color comes only from the injected styles (SC-5).
	if m.focus == focusList {
		rows = append(rows, m.styles.FieldLabelActive.Render("Folders"))
	} else {
		rows = append(rows, m.styles.Base.Bold(true).Render("Folders"))
	}

	// Folder list (or the empty-list copy).
	if len(m.folders) == 0 {
		rows = append(rows, m.styles.Banner.Render("(no folders yet — type a path above and press enter)"))
	} else {
		for i, f := range m.folders {
			rows = append(rows, m.renderFolderRow(i, f))
		}
	}
	rows = append(rows, "")

	// Add-input label: lavender when the INPUT owns focus (D-20), else plain bold.
	if m.focus == focusInput {
		rows = append(rows, m.styles.FieldLabelActive.Render("Add Folder"))
	} else {
		rows = append(rows, m.styles.Base.Bold(true).Render("Add Folder"))
	}

	// Add input + inline error directly under it (no blank row) when set.
	rows = append(rows, m.addInput.View())
	if m.errMsg != "" {
		rows = append(rows, m.styles.ModalError.Render(m.errMsg))
	}
	rows = append(rows, "")

	// Faint hint lines (BorderMuted via the Banner role) — reflect the focus model
	// (D-20): while the input is focused the hints show the add/list-toggle keys;
	// while the list is focused they show the delete/select/toggle keys.
	if m.focus == focusList {
		rows = append(rows, m.styles.Banner.Render("d/del remove · ↑/↓ select · tab to input"))
		rows = append(rows, m.styles.Banner.Render("esc to close"))
	} else {
		rows = append(rows, m.styles.Banner.Render("tab to folder list · enter to add · esc to close"))
		rows = append(rows, m.styles.Banner.Render("type a path · ↑/↓ to complete"))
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
// the folder no longer resolves to a directory (D-08).
func (m FoldersModal) renderFolderRow(i int, f workspace.FolderState) string {
	marker := "  "
	if i == m.cursor {
		marker = "▸ "
	}
	text := marker + f.Path
	var rendered string
	if i == m.cursor {
		rendered = m.styles.SelectedRow.Bold(true).Render(text)
	} else {
		rendered = m.styles.Base.Render(text)
	}
	if f.Missing {
		rendered += m.styles.Missing.Render(" (missing)")
	}
	return rendered
}
