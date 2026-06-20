package theme

import "charm.land/lipgloss/v2"

// Styles holds the concrete lipgloss.Style values built from a Theme. Panes
// consume these injected values and never reference raw hex (SC-5). Focused vs
// blurred panes differ ONLY in border color (D-08/D-09 — no content dimming).
type Styles struct {
	theme       Theme
	Base        lipgloss.Style
	FocusedPane lipgloss.Style
	BlurredPane lipgloss.Style
	HelpBar     lipgloss.Style
}

// NewStyles builds the per-pane Styles from a Theme.
//
// UNIMPLEMENTED: Wave 0 RED stub. Plan 02 fills in the real factory (base
// fg/bg, rounded borders, distinct focused/blurred BorderForeground, help bar).
// Returning zero-value styles makes focused/blurred borders identical, so
// TestNewStylesDistinctBorders fails by design until plan 02.
func NewStyles(t Theme) Styles {
	return Styles{theme: t}
}
