// Package theme defines the Miami-1984 palette (Theme) and the Theme→Styles
// factory (THM-01). Every pane consumes injected Styles and MUST NOT hardcode a
// color (success criterion SC-5); this package is the single source of truth for
// color.
package theme

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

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

	// Match-highlight background anchors (Phase 3, D-04/D-05). Both are dark-mid so
	// any Chroma token foreground — pale strings, bright keywords, dim comments —
	// stays readable on top (SC-3); MatchBgActive reads clearly brighter than
	// MatchBgDim. These are the ONLY new raw-hex anchors and live here, never in
	// styles.go or the panes (SC-5).
	MatchBgDim    color.Color // background under EVERY visible match occurrence (dim)
	MatchBgActive color.Color // background under the OPENED match span (bright)

	// Diff span anchors (Phase 5, D-07). The lavender+cyan Miami-1984 palette owns
	// neither red nor green, but CONTEXT D-07 mandates an old=red / new=green diff
	// convention — so these are the ONLY new raw-hex anchors this phase, added here
	// (never in styles.go or the panes — SC-5) exactly as MatchBgDim/MatchBgActive
	// were. Both are AA-legible foreground tints on BgCharcoal and over a
	// BorderMuted-faint context line; rose-vs-mint lightness contrast keeps old↔new
	// distinguishable for color-vision users without relying on hue alone.
	DiffOld color.Color // found/removed span in the inline diff (synth-rose red)
	DiffNew color.Color // replacement/added span in the inline diff (mint green)
}

// Miami1984 returns the default theme palette: a restrained pastel-synth
// outrun look (D-05) on a near-black charcoal base with a faint purple tint
// (D-04), anchored by a lavender + cyan accent pairing (D-06) and a single
// pink→purple→cyan sunset gradient (D-07, rendered on the help bar per D-10).
//
// Hex values are the D-04/D-06 starting-point anchors (Assumption A4). They are
// tuned for AA-equivalent legibility of FgText on BgCharcoal during long
// sessions while keeping the lavender+cyan pastel identity (D-05); they are not
// contractual and may be retuned without breaking callers (panes consume the
// derived Styles, never these raw values — SC-5).
func Miami1984() Theme {
	return Theme{
		BgCharcoal:     lipgloss.Color("#0d0a14"), // near-black charcoal, faint purple tint (D-04)
		FgText:         lipgloss.Color("#e6e0f0"), // soft off-white body text (legible on charcoal)
		AccentLavender: lipgloss.Color("#b794f6"), // focused-pane border accent (D-06/D-08)
		AccentCyan:     lipgloss.Color("#7dd3fc"), // secondary accent (D-06)
		BorderMuted:    lipgloss.Color("#4a3f63"), // muted gray-purple unfocused border (D-08)
		SunsetPink:     lipgloss.Color("#ff7eb6"), // sunset gradient stop 1 (D-07)
		SunsetPurple:   lipgloss.Color("#b794f6"), // sunset gradient stop 2 (D-07)
		SunsetCyan:     lipgloss.Color("#7dd3fc"), // sunset gradient stop 3 (D-07)

		// Match-block backgrounds (D-04/D-05 starting anchors): dim cyan-purple and a
		// brighter darkened-cyan, both kept dark-mid for token-fg legibility (SC-3).
		MatchBgDim:    lipgloss.Color("#3a3a5c"), // dim block under all visible matches
		MatchBgActive: lipgloss.Color("#2d6a8a"), // bright block under the opened match

		// Diff anchors (D-07 starting points, retunable like the others): a
		// synth-rose red and a soft mint-green, both AA-legible on the charcoal base
		// and chosen for strong lightness contrast so old↔new survives without hue.
		DiffOld: lipgloss.Color("#f38ba8"), // found/removed span (synth-rose red, D-07)
		DiffNew: lipgloss.Color("#a6e3a1"), // replacement/added span (mint green, D-07)
	}
}
