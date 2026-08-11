package preview

import (
	"fmt"
	"image/color"

	"github.com/alecthomas/chroma/v2"

	"tui-search/internal/theme"
)

// MiamiChromaStyle derives a Chroma highlighting style from the active theme so
// the preview's syntax colors follow Miami-1984 instead of a stock palette
// (SC-1). Every token color maps from a theme.Theme field — keywords/operators
// from AccentLavender, function/class names from AccentCyan, text/names from
// FgText, background from BgCharcoal, comments from BorderMuted (italic), strings
// from a SunsetPink-derived pastel, numbers/literals from a muted cyan↔lavender
// blend (UI-SPEC §Chroma → Miami-1984 mapping). It does NOT import a built-in
// Chroma style (that would violate SC-1).
//
// All color → hex conversion goes through colorToHex so the only hex literals
// remain in theme.go's Miami1984() — this factory derives, never hardcodes (SC-5).
func MiamiChromaStyle(t theme.Theme) *chroma.Style {
	b := chroma.NewStyleBuilder("miami1984")

	// Surface matches the pane so Chroma's background never clashes with BgCharcoal.
	b.Add(chroma.Background, "bg:"+colorToHex(t.BgCharcoal))

	// Plain text and bare names take the body foreground.
	b.Add(chroma.Text, colorToHex(t.FgText))
	b.Add(chroma.Name, colorToHex(t.FgText))

	// Keywords / operators → lavender accent.
	b.Add(chroma.Keyword, colorToHex(t.AccentLavender))
	b.Add(chroma.Operator, colorToHex(t.AccentLavender))

	// Function / class names → cyan accent.
	b.Add(chroma.NameFunction, colorToHex(t.AccentCyan))
	b.Add(chroma.NameClass, colorToHex(t.AccentCyan))

	// Strings → a soft pastel pink derived toward SunsetPink, desaturated for calm.
	b.Add(chroma.LiteralString, colorToHex(stringPastel(t)))

	// Numbers / literals → a muted blend between cyan and lavender.
	numLit := colorToHex(blend(t.AccentCyan, t.AccentLavender, 0.5))
	b.Add(chroma.LiteralNumber, numLit)
	b.Add(chroma.Literal, numLit)

	// Comments recede but stay legible: a muted gray-purple lightened toward the
	// body text (BorderMuted alone read too dark), italic.
	b.Add(chroma.Comment, colorToHex(commentMuted(t))+" italic")

	s, err := b.Build()
	if err != nil {
		// NewStyleBuilder + valid entries cannot realistically fail; fall back to a
		// minimal theme-derived style rather than a stock palette (SC-1) so a future
		// entry typo degrades to plain-but-themed instead of panicking.
		s, _ = chroma.NewStyleBuilder("miami1984").
			Add(chroma.Background, "bg:"+colorToHex(t.BgCharcoal)).
			Add(chroma.Text, colorToHex(t.FgText)).
			Build()
	}
	return s
}

// colorToHex renders an image/color.Color to a lowercase "#rrggbb" string using
// the high byte of each 16-bit RGBA channel — the SAME conversion the SC-1 test
// (chromastyle_test.go themeHex) uses — so the derived Background/Keyword entries
// compare exactly to the theme anchors. No hex literal appears here; the value is
// computed from the theme color, keeping all raw hex in theme.go (SC-5).
func colorToHex(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

// stringPastel derives the LiteralString color: SunsetPink desaturated toward the
// body FgText so strings read as a calm pastel rather than neon (UI-SPEC §mapping).
func stringPastel(t theme.Theme) color.Color {
	return blend(t.SunsetPink, t.FgText, 0.35)
}

// commentMuted derives the Comment color: the muted gray-purple BorderMuted anchor
// lightened well toward the body FgText so comments read clearly while still
// receding below plain text. Raw BorderMuted was too dark — it read as near-black on
// the charcoal base AND collided with the dim match-highlight block (a matched
// comment vanished). Lightening past the halfway point keeps it legible on the
// terminal bg AND on both match-block backgrounds while staying visibly dimmer than
// FgText. Blending keeps all raw hex in theme.go (no new anchor — SC-5), mirroring
// stringPastel.
func commentMuted(t theme.Theme) color.Color {
	return blend(t.BorderMuted, t.FgText, 0.55)
}

// blend linearly interpolates two colors in 8-bit sRGB space by t in [0,1]
// (0 = a, 1 = b). It is a small, dependency-free mix used to derive the
// number/literal and string pastels from existing theme accents (no new anchors).
func blend(a, b color.Color, t float64) color.Color {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	mix := func(x, y uint32) uint8 {
		xv := float64(x >> 8)
		yv := float64(y >> 8)
		return uint8(xv + (yv-xv)*t)
	}
	return color.RGBA{
		R: mix(ar, br),
		G: mix(ag, bg),
		B: mix(ab, bb),
		A: 0xff,
	}
}
