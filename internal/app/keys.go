package app

import "charm.land/bubbles/v2/key"

// keyMap is the application's key.Binding set. It is the single source of truth
// for keybindings and feeds the Bubbles help component (D-03) via the
// help.KeyMap interface (ShortHelp/FullHelp), so the help bar and the actual
// behavior can never drift apart.
//
// Bindings (UI-SPEC §Interaction Contract):
//   - NextField      : Tab        — advance the searchbar SUB-FOCUS (inputs) — D-31
//   - PrevPane       : Shift+Tab  — cycle PANE focus searchbar → results → preview — D-31
//   - WidenLeft      : ]          — grow the left column +5% (clamped 20–60%, D-02).
//     D-17 AMENDED reverted the temporary shift-arrow
//     rebind: `[`/`]` are the split-resize keys again (their
//     original Phase 2 role). Safe per D-15 — they fire ONLY
//     when a non-input pane is focused, so they stay literal
//     text inside a focused field. The results context window
//     is now FIXED at 25% of the pane width and is NOT key-
//     adjustable, so `[`/`]` no longer drive it.
//   - NarrowLeft     : [          — shrink the left column −5% (D-02; D-17 reverted off shift+left).
//   - Quit           : Ctrl+C — the SOLE quit (D-28 amended): the bare `q` quit is
//     removed, so `q` types literally in inputs and is inert elsewhere.
//   - Submit         : Enter      — run the search across the workspace (P2-D10)
//   - MoveDown/Up    : down,j / up,k — move the results cursor (P2-D17)
//   - PageDown/Up    : pgdown / pgup — page the results cursor (P2-D17)
//   - GoTop/GoBottom : home / end    — jump to the ends (P2-D17)
//   - ExpandCollapse : space,left,right — collapse/expand a file group (P2-D18)
type keyMap struct {
	NextField  key.Binding // tab — advance the searchbar sub-focus (inputs), D-31; never changes pane focus
	PrevPane   key.Binding // shift+tab — cycle pane focus searchbar→results→preview→searchbar, D-31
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
	OpenFolders  key.Binding // ctrl+f — open the folders modal overlay (WS-01/02/03, D-01/D-29). Routed via isCtrlChord(msg,'f') (Text-resilient, focus-independent — same class as Ctrl+R/Ctrl+Z, D-23); the old bare `f` is gone. This binding is the single source of truth for the chord identity + the help-bar copy.
	RemoveFolder key.Binding // delete — remove the selected folder while the modal is open (WS-02, D-11). NOT a bare letter: the modal's add-folder input owns text, so a literal-path char like `x` must never be a command (CR-01).

	// Phase 5 (replace-engine) bindings.
	ReplaceTrigger key.Binding // ctrl+r — the SOLE find-&-replace trigger (D-23 AMENDED). A Ctrl-combo is unambiguous even while a text field is focused (D-15), so it opens the Confirm Replace modal (RPL-05/D-03) from anywhere. Guarded on a non-empty replacement + a derived batch so it never opens an empty confirm. The results-pane Enter no longer opens the confirm modal — it loads the selected file into the preview (select-to-preview, D-23 amended).
	ExcludeMatch   key.Binding // x — exclude/include the focused match (RPL-04, D-09). Results-pane only (literal text in a field).
	ExcludeFile    key.Binding // X — exclude/include the whole focused file (RPL-04, D-09). Results-pane only.
	CycleScope     key.Binding // space — cycle the per-folder search scope (D-21). Fires ONLY when SubFolderScope is the sub-focus (mirrors the toggle-bar's space-to-act), so it stays literal text in every search field per D-15.
	UndoTrigger    key.Binding // ctrl+z — the SOLE undo of the last applied replace batch (D-26 amended: the bare `u` undo is removed). A Ctrl-combo is unambiguous even while a text field is focused (D-15), so it carries NO !inTextField guard; the runtime hasUndo guard gates whether it acts. Bubble Tea runs the terminal in raw mode (ISIG off) so ctrl+z is a key event, NOT SIGTSTP — the handler returns the undo Cmd and NEVER tea.Suspend, so the app does not background.
	OpenFile       key.Binding // ctrl+o — open the selected results row's file in the OS default app (D-33). Focus-independent (a Ctrl-combo is safe even while a text field is focused, D-15) and isCtrlChord-robust (D-23). The opener runs detached (Start, not Run) and modifies nothing. This binding is the single source of truth for the chord identity + the help-bar copy; isCtrlChord(msg,'o') is the Text-resilient matcher in the router.

	// Phase 5.1 (file-explorer) binding.
	ExplorerToggle key.Binding // ctrl+e — toggle the bottom-left region between the file-explorer tree and the search results (D-03). Focus-independent (a Ctrl-combo is unambiguous even while a text field is focused, D-15) and isCtrlChord-robust (D-23). This binding is the single source of truth for the chord identity + the help-bar copy; isCtrlChord(msg,'e') is the Text-resilient matcher in the router.

	// Preview text-selection copy binding.
	CopySelection key.Binding // ctrl+shift+c (focus-independent) OR bare `c` on the focused preview — copy the mouse-drag text-selection to the clipboard (OSC 52 + system tool via the copyFn seam). The chord is matched via isCopyChord BEFORE the ctrl+c quit branch (it accepts the Kitty 'c'+shift AND the modifyOtherKeys/tmux shifted-'C' encodings) and is consumed even with nothing selected (inert + hint) so it never leaks into a text field. The bare `c` is the terminal-proof fallback (many emulators swallow ctrl+shift+c for their own copy; legacy encodings collapse it into the ctrl+c quit) — safe on the preview per D-15 (non-input pane).
}

// newKeyMap returns the default bindings. Key strings match the Bubble Tea v2
// Keystroke form ("tab", "shift+tab", "[", "]", "q", "ctrl+c", "enter", "up",
// "down", "pgup", "pgdown", "home", "end", "space", "left", "right") so
// key.Matches resolves them against tea.KeyPressMsg.
func newKeyMap() keyMap {
	return keyMap{
		NextField: key.NewBinding(
			key.WithKeys("tab"),
			key.WithHelp("tab", "fields"),
		),
		PrevPane: key.NewBinding(
			key.WithKeys("shift+tab"),
			key.WithHelp("shift+tab", "panes"),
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
			key.WithKeys("ctrl+c"),
			key.WithHelp("ctrl+c", "quit"),
		),
		Submit: key.NewBinding(
			key.WithKeys("enter"),
			// D-29: "run/open" covers BOTH Enter roles — run the search from the query
			// field, open the selected file in the preview from a results row (D-23
			// amended). The stale literal "search" (which no longer covers results-Enter
			// = preview) is gone.
			key.WithHelp("enter", "run/open"),
		),
		// INVARIANT (WR-05): MoveDown/MoveUp share `down`/`up` with SubFocusDown/
		// SubFocusUp; they are disambiguated ONLY by focus context (results pane vs
		// search bar, which are mutually exclusive arms in handleKey). They must
		// NEVER be matched in the focus-independent pre-switch (the NextField/PrevPane/resize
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
			key.WithKeys("ctrl+f"),
			key.WithHelp("ctrl+f", "folders"),
		),
		RemoveFolder: key.NewBinding(
			key.WithKeys("delete"),
			key.WithHelp("del", "remove"),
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
		UndoTrigger: key.NewBinding(
			key.WithKeys("ctrl+z"),
			key.WithHelp("ctrl+z", "undo"),
			// No WithDisabled: ctrl+z is a fixed chord and the SOLE undo (D-26 amended);
			// the runtime hasUndo guard in handleKey gates whether it acts.
		),
		OpenFile: key.NewBinding(
			key.WithKeys("ctrl+o"),
			key.WithHelp("ctrl+o", "open"),
		),
		ExplorerToggle: key.NewBinding(
			key.WithKeys("ctrl+e"),
			key.WithHelp("ctrl+e", "explorer"),
		),
		CopySelection: key.NewBinding(
			key.WithKeys("ctrl+shift+c", "c"),
			key.WithHelp("ctrl+shift+c/c", "copy selection"),
		),
	}
}

// toggleHint is a render-only binding that surfaces the option-toggle group in
// the one-line help bar as a single "⌥ toggles" hint (the three Alt bindings are
// detailed in FullHelp). It carries no keys so it never matches input.
var toggleHint = key.NewBinding(key.WithHelp("⌥", "toggles"))

// resizeHint is a render-only binding that surfaces the split-resize pair `[`/`]`
// (NarrowLeft/WidenLeft) as a single "[/] resize" hint on the one-line bar (the two
// individual bindings stay detailed in FullHelp). Carries no keys so it never matches
// input. Added for the D-29 help-bar refresh so the final keymap's resize affordance is
// advertised without two separate entries crowding the line.
var resizeHint = key.NewBinding(key.WithHelp("[/]", "resize"))

// ShortHelp implements help.KeyMap — the one-line help set, refreshed to the FINAL
// keymap (D-29/D-26/D-28): "enter run/open · ctrl+f folders · ctrl+r replace all · ctrl+z undo ·
// tab fields · ↑↓ move · ⌥ toggles · space expand · [/] resize · ctrl+c quit". D-26 amended: the
// bare `u` undo is REMOVED, so ctrl+z is the only undo hint. D-28 amended: the bare `q` quit is
// REMOVED, so ctrl+c is the only quit hint. No stale bare-`f` or ambiguous "enter search" hint.
func (k keyMap) ShortHelp() []key.Binding {
	// D-33: `ctrl+o open` is added to the one-line bar. To keep the bar within the
	// terminal width, the lower-priority bare-nav hints (↓ move, space expand) drop from
	// the one-line set — they remain in FullHelp — while the chord cluster (ctrl+f/ctrl+r/
	// ctrl+z/ctrl+o), the focus hints (tab/shift+tab), and quit stay on the one line.
	// Phase 5.1: `ctrl+e explorer` joins the chord cluster; per D-29 help-bar hygiene the
	// render-only `[/] resize` hint drops from the one-liner (the NarrowLeft/WidenLeft pair
	// stays detailed in FullHelp) so the line does not overflow.
	return []key.Binding{k.Submit, k.OpenFolders, k.ReplaceTrigger, k.UndoTrigger, k.OpenFile, k.ExplorerToggle, k.NextField, k.PrevPane, toggleHint, k.Quit}
}

// FullHelp implements help.KeyMap — the expanded, column-grouped help set.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Submit, k.NextField, k.PrevPane},
		{k.SubFocusDown, k.SubFocusUp, k.MoveDown, k.MoveUp},
		{k.ToggleCase, k.ToggleWord, k.ToggleRegex},
		{k.PageDown, k.PageUp, k.GoTop, k.GoBottom, k.ExpandCollapse},
		{k.ReplaceTrigger, k.ExcludeMatch, k.ExcludeFile, k.UndoTrigger, k.OpenFolders, k.CycleScope, k.OpenFile, k.ExplorerToggle, k.CopySelection},
		{k.NarrowLeft, k.WidenLeft, k.Quit},
	}
}
