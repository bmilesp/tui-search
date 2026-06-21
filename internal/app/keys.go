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
//   - WidenLeft      : ]          — grow the left column +5% (clamped 20–60%, D-02)
//   - NarrowLeft     : [          — shrink the left column −5%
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
			key.WithHelp("]", "widen"),
		),
		NarrowLeft: key.NewBinding(
			key.WithKeys("["),
			key.WithHelp("[", "narrow"),
		),
		Quit: key.NewBinding(
			key.WithKeys("q", "ctrl+c"),
			key.WithHelp("q", "quit"),
		),
		Submit: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "search"),
		),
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
	}
}

// ShortHelp implements help.KeyMap — the one-line search-context hint set shown
// in the bottom help bar: "enter search · tab fields · ↑↓ move · space expand ·
// q quit" (UI-SPEC §Copywriting P2-D14).
func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Submit, k.NextPane, k.MoveDown, k.ExpandCollapse, k.Quit}
}

// FullHelp implements help.KeyMap — the expanded, column-grouped help set.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Submit, k.NextPane, k.PrevPane},
		{k.MoveDown, k.MoveUp, k.PageDown, k.PageUp},
		{k.GoTop, k.GoBottom, k.ExpandCollapse},
		{k.NarrowLeft, k.WidenLeft, k.Quit},
	}
}
