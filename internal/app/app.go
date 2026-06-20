// Package app holds the root Bubble Tea v2 AppModel: the 3-pane layout, focus
// state machine, and window-resize fan-out. It follows the v2 idiom where
// View() returns a tea.View struct (alt-screen/mouse are fields on that struct),
// NOT a string.
package app

import (
	tea "charm.land/bubbletea/v2"

	"tui-search/internal/theme"
)

// Model is the root application model. It owns focus and window dimensions;
// child panes (added in plan 03) own their own scroll/input state.
type Model struct {
	width, height int
	styles        theme.Styles
}

// New constructs the root Model with the injected Styles (single source of color).
//
// UNIMPLEMENTED: Wave 0 RED stub. Plan 03 wires the panes, focus FSM, and layout.
func New(s theme.Styles) Model {
	return Model{styles: s}
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
//
// UNIMPLEMENTED: Wave 0 RED stub. Plan 03 implements WindowSizeMsg 30/70
// fan-out (SC-3) and Tab/Shift+Tab focus cycling (SC-2).
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return m, nil
}

// View implements tea.Model. Returns a tea.View struct (v2 idiom), never a string.
//
// UNIMPLEMENTED: Wave 0 RED stub. Plan 03 renders the 3-pane layout (SC-1)
// styled by the injected Styles and sets AltScreen on the returned View.
func (m Model) View() tea.View {
	return tea.NewView("")
}

// computeLayout returns the left-column and preview widths for a given terminal
// size, targeting a ~30/70 split (D-02, SC-3) with no horizontal overflow.
//
// UNIMPLEMENTED: Wave 0 RED stub. Plan 03 implements the real split (subtracting
// border thickness, clamping leftPct). Returning zeros makes TestLayoutSplit
// fail by design until then.
func computeLayout(width, height int) (leftW, rightW int) {
	return 0, 0
}
