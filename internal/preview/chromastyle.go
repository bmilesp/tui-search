package preview

import (
	"github.com/alecthomas/chroma/v2"

	"tui-search/internal/theme"
)

// MiamiChromaStyle derives a Chroma highlighting style from the active theme so
// the preview's syntax colors follow Miami-1984 instead of a stock palette
// (SC-1). Every token color maps from a theme.Theme field — keywords/operators
// from AccentLavender, function/class names from AccentCyan, text from FgText,
// background from BgCharcoal, comments from BorderMuted, strings from a
// SunsetPink-derived pastel (UI-SPEC §Chroma mapping). It must NOT import a
// built-in Chroma style (that would violate SC-1).
//
// STUB (Wave 0): returns nil so the package compiles and the seeded RED
// TestMiamiChromaStyle can reference the real symbol; the theme→style derivation
// (and the color.Color → "#rrggbb" helper it needs) lands in plan 03-02.
func MiamiChromaStyle(t theme.Theme) *chroma.Style {
	// TODO(03-02): build a chroma.StyleBuilder, Add each token type from the
	//   theme fields above (via a colorToHex(color.Color) helper, since
	//   chroma.StyleBuilder.Add wants a Pygments hex string), and return the
	//   built *chroma.Style. Background entry must equal t.BgCharcoal's hex.
	_ = t
	return nil
}
