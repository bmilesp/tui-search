package app

import "charm.land/bubbles/v2/key"

// keyMap is the application's key.Binding set. It is the single source of truth
// for keybindings and feeds the Bubbles help component (D-03) via the
// help.KeyMap interface (ShortHelp/FullHelp), so the help bar and the actual
// behavior can never drift apart.
//
// Bindings (UI-SPEC §Interaction Contract):
//   - NextPane  : Tab        — cycle focus searchbar → results → preview
//   - PrevPane  : Shift+Tab  — cycle focus in reverse
//   - WidenLeft : ]          — grow the left column +5% (clamped 20–60%, D-02)
//   - NarrowLeft: [          — shrink the left column −5%
//   - Quit      : q / Ctrl+C — exit cleanly
type keyMap struct {
	NextPane   key.Binding
	PrevPane   key.Binding
	WidenLeft  key.Binding
	NarrowLeft key.Binding
	Quit       key.Binding
}

// newKeyMap returns the default bindings. Key strings match the Bubble Tea v2
// Keystroke form ("tab", "shift+tab", "[", "]", "q", "ctrl+c") so key.Matches
// resolves them against tea.KeyPressMsg.
func newKeyMap() keyMap {
	return keyMap{
		NextPane: key.NewBinding(
			key.WithKeys("tab"),
			key.WithHelp("tab", "focus next"),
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
	}
}

// ShortHelp implements help.KeyMap — the one-line hint set shown in the bottom
// help bar: "tab/shift+tab focus · [ ] resize · q quit" (UI-SPEC copy).
func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.NextPane, k.PrevPane, k.NarrowLeft, k.WidenLeft, k.Quit}
}

// FullHelp implements help.KeyMap — the expanded, column-grouped help set.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.NextPane, k.PrevPane},
		{k.NarrowLeft, k.WidenLeft},
		{k.Quit},
	}
}
