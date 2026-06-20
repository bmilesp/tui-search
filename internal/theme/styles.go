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

// NewStyles builds the per-pane Styles from a Theme. This is the single place
// (alongside theme.go) where palette colors are turned into concrete
// lipgloss.Style values; panes consume the result and never reference raw hex
// (SC-5).
//
// Base sets the body Foreground (FgText) on the BgCharcoal Background. The
// focused and blurred pane styles are both derived from one rounded-bordered
// base and differ ONLY in BorderForeground — focused gets AccentLavender, blurred
// gets BorderMuted (D-08) — with no foreground/background/dim difference
// (D-09, no content dimming). HelpBar is the Base style; its signature sunset
// gradient is applied per-rune at render time via GradientHelpBar (D-07/D-10).
func NewStyles(t Theme) Styles {
	base := lipgloss.NewStyle().Foreground(t.FgText).Background(t.BgCharcoal)
	// One bordered base so focused/blurred can only diverge on border color (D-09).
	pane := base.Border(lipgloss.RoundedBorder())
	return Styles{
		theme:       t,
		Base:        base,
		FocusedPane: pane.BorderForeground(t.AccentLavender), // bright accent (D-08)
		BlurredPane: pane.BorderForeground(t.BorderMuted),    // muted gray-purple (D-08)
		HelpBar:     base,                                    // gradient applied at render (D-10)
	}
}
