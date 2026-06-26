package app

import "charm.land/bubbles/v2/key"

// keyMap is the application's key.Binding set. It is the single source of truth
// for keybindings and feeds the Bubbles help component (D-03) via the
// help.KeyMap interface (ShortHelp/FullHelp), so the help bar and the actual
// behavior can never drift apart.
//
// Bindings (UI-SPEC §Interaction Contract):
//   - NextPane       : Tab        — cycle focus searchbar → results → preview
//   - PrevPane       : Shift+Tab  — cycle focus in reverse
//   - WidenLeft      : ]          — grow the left column +5% (clamped 20–60%, D-02).
//     D-17 AMENDED reverted the temporary shift-arrow
//     rebind: `[`/`]` are the split-resize keys again (their
//     original Phase 2 role). Safe per D-15 — they fire ONLY
//     when a non-input pane is focused, so they stay literal
//     text inside a focused field. The results context window
//     is now FIXED at 25% of the pane width and is NOT key-
//     adjustable, so `[`/`]` no longer drive it.
//   - NarrowLeft     : [          — shrink the left column −5% (D-02; D-17 reverted off shift+left).
//   - Quit           : q / Ctrl+C — exit cleanly (q only when NOT typing — P2-D19)
//   - Submit         : Enter      — run the search across the workspace (P2-D10)
//   - MoveDown/Up    : down,j / up,k — move the results cursor (P2-D17)
//   - PageDown/Up    : pgdown / pgup — page the results cursor (P2-D17)
//   - GoTop/GoBottom : home / end    — jump to the ends (P2-D17)
//   - ExpandCollapse : space,left,right — collapse/expand a file group (P2-D18)
type keyMap struct {
	NextPane   key.Binding
	PrevPane   key.Binding
	WidenLeft  key.Binding
	NarrowLeft key.Binding
	Quit       key.Binding

	// Phase 2 (search-core) bindings.
	Submit         key.Binding
	MoveDown       key.Binding
	MoveUp         key.Binding
	PageDown       key.Binding
	PageUp         key.Binding
	GoTop          key.Binding
	GoBottom       key.Binding
	ExpandCollapse key.Binding

	// Plan 02-03 search-control bindings.
	ToggleCase   key.Binding // alt+c — flip case-sensitive (SRCH-03, P2-D16)
	ToggleWord   key.Binding // alt+w — flip whole-word (SRCH-04, P2-D16)
	ToggleRegex  key.Binding // alt+r — flip regex (SRCH-05, P2-D16)
	SubFocusDown key.Binding // down — move sub-focus down within the search bar (P2-D15)
	SubFocusUp   key.Binding // up   — move sub-focus up within the search bar (P2-D15)

	// Phase 4 (workspace-persistence) bindings.
	OpenFolders  key.Binding // f — open the folders modal overlay (WS-01/02/03, D-01)
	RemoveFolder key.Binding // delete — remove the selected folder while the modal is open (WS-02, D-11). NOT a bare letter: the modal's add-folder input owns text, so a literal-path char like `x` must never be a command (CR-01).

	// Phase 5 (replace-engine) bindings.
	ReplaceAll     key.Binding // enter — the replace-all CTA (RPL-05, D-03). The replace field is always present (D-01 amended); shares "enter" with Submit, disambiguated by a non-empty replacement + results focus in handleKey, so it never opens the confirm gate while merely selecting a result.
	ReplaceTrigger key.Binding // ctrl+r — focus-INDEPENDENT find-&-replace trigger (D-23). A Ctrl-combo is unambiguous even while a text field is focused (D-15), so it opens the Confirm Replace modal (RPL-05/D-03) from anywhere — distinct from ReplaceAll ("enter", the results-pane CTA). Guarded on a non-empty replacement + a derived batch so it never opens an empty confirm.
	ExcludeMatch   key.Binding // x — exclude/include the focused match (RPL-04, D-09). Results-pane only (literal text in a field).
	ExcludeFile    key.Binding // X — exclude/include the whole focused file (RPL-04, D-09). Results-pane only.
	CycleScope     key.Binding // space — cycle the per-folder search scope (D-21). Fires ONLY when SubFolderScope is the sub-focus (mirrors the toggle-bar's space-to-act), so it stays literal text in every search field per D-15.
	Undo           key.Binding // u — undo the last applied replace batch (RPL-06, D-12/D-13). Non-input pane only: a literal `u` typed in a focused field is text (D-15), never a command. Surfaced in the help bar only after an apply (hasUndo).
	UndoTrigger    key.Binding // ctrl+z — focus-INDEPENDENT undo of the last applied replace batch (D-26, revised from ctrl+u). A Ctrl-combo is unambiguous even while a text field is focused (D-15), so unlike the bare `u` it carries NO !inTextField guard; the runtime hasUndo guard gates whether it acts. Added ALONGSIDE `u` (results-pane only), mirroring how ReplaceTrigger (ctrl+r) sits beside the results-pane Enter CTA. Bubble Tea runs the terminal in raw mode (ISIG off) so ctrl+z is a key event, NOT SIGTSTP — the handler returns the undo Cmd and NEVER tea.Suspend, so the app does not background.
}

// newKeyMap returns the default bindings. Key strings match the Bubble Tea v2
// Keystroke form ("tab", "shift+tab", "[", "]", "q", "ctrl+c", "enter", "up",
// "down", "pgup", "pgdown", "home", "end", "space", "left", "right") so
// key.Matches resolves them against tea.KeyPressMsg.
func newKeyMap() keyMap {
	return keyMap{
		NextPane: key.NewBinding(
			key.WithKeys("tab"),
			key.WithHelp("tab", "fields"),
		),
		PrevPane: key.NewBinding(
			key.WithKeys("shift+tab"),
			key.WithHelp("shift+tab", "focus prev"),
		),
		WidenLeft: key.NewBinding(
			key.WithKeys("]"),
			key.WithHelp("]", "wider"),
		),
		NarrowLeft: key.NewBinding(
			key.WithKeys("["),
			key.WithHelp("[", "narrower"),
		),
		Quit: key.NewBinding(
			key.WithKeys("q", "ctrl+c"),
			key.WithHelp("q", "quit"),
		),
		Submit: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "search"),
		),
		// INVARIANT (WR-05): MoveDown/MoveUp share `down`/`up` with SubFocusDown/
		// SubFocusUp; they are disambiguated ONLY by focus context (results pane vs
		// search bar, which are mutually exclusive arms in handleKey). They must
		// NEVER be matched in the focus-independent pre-switch (the NextPane/resize
		// block in handleKey) or in any shared handler, or `down`/`up` would fire two
		// semantic actions at once. The `j`/`k` aliases are results-only and must
		// likewise never be matched while a text field owns input (they are literal
		// text there — see handleModalKey CR-01 and handleSearchBarKey).
		MoveDown: key.NewBinding(
			key.WithKeys("down", "j"),
			key.WithHelp("↓", "move"),
		),
		MoveUp: key.NewBinding(
			key.WithKeys("up", "k"),
			key.WithHelp("↑", "move"),
		),
		PageDown: key.NewBinding(
			key.WithKeys("pgdown"),
			key.WithHelp("pgdn", "page down"),
		),
		PageUp: key.NewBinding(
			key.WithKeys("pgup"),
			key.WithHelp("pgup", "page up"),
		),
		GoTop: key.NewBinding(
			key.WithKeys("home"),
			key.WithHelp("home", "top"),
		),
		GoBottom: key.NewBinding(
			key.WithKeys("end"),
			key.WithHelp("end", "bottom"),
		),
		ExpandCollapse: key.NewBinding(
			key.WithKeys("space", "left", "right"),
			key.WithHelp("space", "expand"),
		),
		ToggleCase: key.NewBinding(
			key.WithKeys("alt+c"),
			key.WithHelp("⌥c", "case"),
		),
		ToggleWord: key.NewBinding(
			key.WithKeys("alt+w"),
			key.WithHelp("⌥w", "word"),
		),
		ToggleRegex: key.NewBinding(
			key.WithKeys("alt+r"),
			key.WithHelp("⌥r", "regex"),
		),
		SubFocusDown: key.NewBinding(
			key.WithKeys("down"),
			key.WithHelp("↓", "next field"),
		),
		SubFocusUp: key.NewBinding(
			key.WithKeys("up"),
			key.WithHelp("↑", "prev field"),
		),
		OpenFolders: key.NewBinding(
			key.WithKeys("f"),
			key.WithHelp("f", "folders"),
		),
		RemoveFolder: key.NewBinding(
			key.WithKeys("delete"),
			key.WithHelp("del", "remove"),
		),
		ReplaceAll: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("⏎", "replace all"),
		),
		ReplaceTrigger: key.NewBinding(
			key.WithKeys("ctrl+r"),
			key.WithHelp("ctrl+r", "replace all"),
		),
		ExcludeMatch: key.NewBinding(
			key.WithKeys("x"),
			key.WithHelp("x", "exclude"),
		),
		ExcludeFile: key.NewBinding(
			key.WithKeys("X"),
			key.WithHelp("X", "exclude file"),
		),
		CycleScope: key.NewBinding(
			key.WithKeys("space"),
			key.WithHelp("space", "scope"),
		),
		Undo: key.NewBinding(
			key.WithKeys("u"),
			key.WithHelp("u", "undo last replace"),
			// Starts disabled: the undo hint surfaces in the help bar ONLY after an
			// apply stores a batch (hasUndo). The model flips this via SetEnabled when
			// undoStore is set/cleared, so the help bar and the live `u` routing can
			// never drift (D-13).
			key.WithDisabled(),
		),
		UndoTrigger: key.NewBinding(
			key.WithKeys("ctrl+z"),
			key.WithHelp("ctrl+z", "undo"),
			// No WithDisabled: unlike the bare `u` help hint, ctrl+z is a fixed chord;
			// the runtime hasUndo guard in handleKey gates whether it acts (D-26).
		),
	}
}

// toggleHint is a render-only binding that surfaces the option-toggle group in
// the one-line help bar as a single "⌥ toggles" hint (the three Alt bindings are
// detailed in FullHelp). It carries no keys so it never matches input.
var toggleHint = key.NewBinding(key.WithHelp("⌥", "toggles"))

// ShortHelp implements help.KeyMap — the one-line search-context hint set shown
// in the bottom help bar: "enter search · tab fields · ↑↓ move · ⌥ toggles ·
// space expand · q quit" (UI-SPEC §Copywriting P2-D14 + P2-D16).
func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Submit, k.ReplaceAll, k.Undo, k.OpenFolders, k.NextPane, k.MoveDown, toggleHint, k.ExpandCollapse, k.Quit}
}

// FullHelp implements help.KeyMap — the expanded, column-grouped help set.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Submit, k.NextPane, k.PrevPane},
		{k.SubFocusDown, k.SubFocusUp, k.MoveDown, k.MoveUp},
		{k.ToggleCase, k.ToggleWord, k.ToggleRegex},
		{k.PageDown, k.PageUp, k.GoTop, k.GoBottom, k.ExpandCollapse},
		{k.ReplaceAll, k.ReplaceTrigger, k.ExcludeMatch, k.ExcludeFile, k.Undo, k.UndoTrigger, k.OpenFolders, k.CycleScope},
		{k.NarrowLeft, k.WidenLeft, k.Quit},
	}
}
