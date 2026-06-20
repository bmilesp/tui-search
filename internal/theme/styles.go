package theme

import (
	"strings"

	"charm.land/lipgloss/v2"
)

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

// GradientHelpBar renders text with the signature Miami-1984 sunset gradient —
// a per-rune pink→purple→cyan ramp (D-07). It is the ONLY place the gradient
// appears: ambient branding on the bottom help bar, deliberately decoupled from
// focus (which is shown by border color per D-08). It is NOT a pane or focus
// style (D-10).
//
// width is the cell budget for the ramp (typically the help-bar width). The ramp
// is computed once with lipgloss.Blend1D over the three sunset stops and each
// rune of text is painted with its corresponding stop's Foreground color. When
// text is longer than the ramp, trailing runes hold the final (cyan) stop. A
// non-positive width (or empty text) returns text unchanged so callers never
// crash on a zero-size layout (e.g. the minimum-size guard).
func (s Styles) GradientHelpBar(text string, width int) string {
	runes := []rune(text)
	if width < 1 || len(runes) == 0 {
		return text
	}

	stops := lipgloss.Blend1D(width, s.theme.SunsetPink, s.theme.SunsetPurple, s.theme.SunsetCyan)
	if len(stops) == 0 {
		return text
	}

	var b strings.Builder
	for i, r := range runes {
		idx := i
		if idx > len(stops)-1 {
			idx = len(stops) - 1
		}
		b.WriteString(lipgloss.NewStyle().Foreground(stops[idx]).Render(string(r)))
	}
	return b.String()
}
