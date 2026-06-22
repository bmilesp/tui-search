package preview

import (
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2"

	"tui-search/internal/theme"
)

// Wave 0 (plan 03-00) RED test for the theme-derived Chroma style (SC-1). It is
// the contract plan 03-02 turns GREEN by deriving every token color from the
// Miami-1984 theme fields instead of a stock Chroma palette.
//
// It fails RED against the Wave 0 stub (MiamiChromaStyle returns nil), which is
// the intended Wave 0 state.

// themeHex returns the "#rrggbb" form of a theme color via lipgloss's RGBA, so
// the test can compare the derived Chroma Background entry to the actual
// BgCharcoal anchor rather than hardcoding a hex literal (keeps SC-5 spirit).
func themeHex(c interface {
	RGBA() (r, g, b, a uint32)
}) string {
	r, g, b, _ := c.RGBA()
	// RGBA returns 16-bit channels; take the high byte of each.
	return strings.ToLower(
		"#" + hexByte(r>>8) + hexByte(g>>8) + hexByte(b>>8),
	)
}

func hexByte(v uint32) string {
	const digits = "0123456789abcdef"
	b := byte(v)
	return string([]byte{digits[b>>4], digits[b&0xf]})
}

// TestMiamiChromaStyle (SC-1): the style is derived from theme.Miami1984() — its
// Background entry must equal the theme's BgCharcoal hex (proving it is NOT a
// stock Chroma palette), and Keyword / NameFunction must carry the theme's
// lavender / cyan accents.
func TestMiamiChromaStyle(t *testing.T) {
	th := theme.Miami1984()
	st := MiamiChromaStyle(th)
	if st == nil {
		t.Fatalf("MiamiChromaStyle must return a non-nil theme-derived style (SC-1)")
	}

	wantBg := themeHex(th.BgCharcoal)
	gotBg := strings.ToLower(st.Get(chroma.Background).Background.String())
	if gotBg != wantBg {
		t.Fatalf("style Background must equal BgCharcoal %q (not a stock palette); got %q",
			wantBg, gotBg)
	}

	wantKw := themeHex(th.AccentLavender)
	gotKw := strings.ToLower(st.Get(chroma.Keyword).Colour.String())
	if gotKw != wantKw {
		t.Fatalf("Keyword color must derive from AccentLavender %q; got %q", wantKw, gotKw)
	}

	wantFn := themeHex(th.AccentCyan)
	gotFn := strings.ToLower(st.Get(chroma.NameFunction).Colour.String())
	if gotFn != wantFn {
		t.Fatalf("NameFunction color must derive from AccentCyan %q; got %q", wantFn, gotFn)
	}
}
