// Package theme defines the Miami-1984 palette (Theme) and the Theme→Styles
// factory (THM-01). Every pane consumes injected Styles and MUST NOT hardcode a
// color (success criterion SC-5); this package is the single source of truth for
// color.
package theme

import "image/color"

// Theme is the pure Miami-1984 palette. Hex values are D-04/D-06 starting points
// and may be tuned for legibility on the charcoal base.
type Theme struct {
	BgCharcoal     color.Color // ~#0d0a14 near-black charcoal w/ faint purple tint (D-04)
	FgText         color.Color // soft off-white body text
	AccentLavender color.Color // ~#b794f6 focused-pane border accent (D-06)
	AccentCyan     color.Color // ~#7dd3fc secondary accent (D-06)
	BorderMuted    color.Color // muted gray-purple unfocused-pane border (D-08)
	SunsetPink     color.Color // sunset gradient stop (D-07)
	SunsetPurple   color.Color // sunset gradient stop (D-07)
	SunsetCyan     color.Color // sunset gradient stop (D-07)
}

// Miami1984 returns the default theme palette.
//
// UNIMPLEMENTED: Wave 0 RED stub. Plan 02 fills in the real palette values.
// Returning the zero Theme makes the focused/blurred border colors identical,
// so TestNewStylesDistinctBorders fails by design until plan 02.
func Miami1984() Theme {
	return Theme{}
}
