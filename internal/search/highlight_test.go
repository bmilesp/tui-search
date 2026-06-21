package search

import (
	"strings"
	"testing"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
)

// Wave 0 RED tests for P2-D05: byte→rune→cell highlight. The critical case is the
// accented line (héllo): rg reports byte offset 3 for the "llo" match, which is
// rune index 2 — painting at byte index 3 would be off-by-one. FAILS until
// highlight.go implements HighlightLine.
//
// To assert the painted span deterministically we use distinctive sentinel
// styles: the match style wraps runes in «...» (via SetString is not used; we use
// foreground escape detection is brittle), so instead we make the match style
// render an explicit marker by transforming through a known ANSI sequence. The
// simplest robust assertion: the match style applies bold; we check the matched
// substring is wrapped in SGR while the rest is not, by stripping ANSI and
// confirming the visible text is unchanged AND the raw output contains styling
// only around the matched runes.

// markStyles returns a match style that prefixes each styled group so we can
// locate exactly which runes were painted, plus a no-op normal style.
func markStyles() (match, normal lipgloss.Style) {
	// Bold is enough to inject an SGR escape; we detect the escape boundary.
	match = lipgloss.NewStyle().Bold(true)
	normal = lipgloss.NewStyle()
	return
}

// visible strips ANSI SGR sequences to recover the displayed text.
func visible(s string) string {
	var b strings.Builder
	inEsc := false
	for _, r := range s {
		switch {
		case r == '\x1b':
			inEsc = true
		case inEsc && r == 'm':
			inEsc = false
		case inEsc:
			// skip
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func TestHighlightLine(t *testing.T) {
	match, normal := markStyles()

	t.Run("no submatches returns line unchanged", func(t *testing.T) {
		got := HighlightLine("hello world", nil, 80, match, normal)
		if got != "hello world" {
			t.Fatalf("expected unchanged line, got %q", got)
		}
	})

	t.Run("width < 1 returns line unchanged", func(t *testing.T) {
		got := HighlightLine("hello", []ByteRange{{0, 1}}, 0, match, normal)
		if got != "hello" {
			t.Fatalf("expected unchanged line on width<1, got %q", got)
		}
	})

	t.Run("ASCII span paints the exact match", func(t *testing.T) {
		// "hello": match "ell" at bytes 1..4.
		got := HighlightLine("hello", []ByteRange{{1, 4}}, 80, match, normal)
		if visible(got) != "hello" {
			t.Fatalf("visible text changed: %q", visible(got))
		}
		// The matched substring "ell" must be inside an SGR (bold) escape.
		if !strings.Contains(got, "\x1b[") {
			t.Fatalf("expected SGR styling in output, got %q", got)
		}
		// "ell" should appear styled; "h" prefix should be unstyled (precede first escape).
		firstEsc := strings.Index(got, "\x1b[")
		if firstEsc <= 0 {
			t.Fatalf("expected unstyled 'h' before first escape, got %q", got)
		}
		if got[:firstEsc] != "h" {
			t.Fatalf("expected 'h' unstyled prefix, got prefix %q", got[:firstEsc])
		}
	})

	t.Run("accented line héllo: byte offset 3 maps to rune index 2", func(t *testing.T) {
		// "héllo": h=1B, é=2B, l l o. "llo" is bytes 3..6, rune indices 2..5.
		line := "héllo"
		got := HighlightLine(line, []ByteRange{{3, 6}}, 80, match, normal)
		if visible(got) != line {
			t.Fatalf("visible text changed: %q want %q", visible(got), line)
		}
		// The unstyled prefix must be "hé" (the 2 runes before the match), proving
		// rune-index conversion (NOT a naive byte index that would split é or start
		// the highlight at the wrong rune).
		firstEsc := strings.Index(got, "\x1b[")
		if firstEsc < 0 {
			t.Fatalf("expected styling, got %q", got)
		}
		if got[:firstEsc] != "hé" {
			t.Fatalf("accent off-by-N: unstyled prefix = %q, want %q", got[:firstEsc], "hé")
		}
	})

	t.Run("CJK line paints the correct rune span", func(t *testing.T) {
		// "日本語x": each CJK rune is 3 bytes. Match "x" at bytes 9..10 → rune index 3.
		line := "日本語x"
		got := HighlightLine(line, []ByteRange{{9, 10}}, 80, match, normal)
		if visible(got) != line {
			t.Fatalf("visible text changed: %q want %q", visible(got), line)
		}
		firstEsc := strings.Index(got, "\x1b[")
		if firstEsc < 0 {
			t.Fatalf("expected styling, got %q", got)
		}
		if got[:firstEsc] != "日本語" {
			t.Fatalf("CJK off: unstyled prefix = %q, want %q", got[:firstEsc], "日本語")
		}
	})

	t.Run("tab-prefixed line expands tabs and still aligns", func(t *testing.T) {
		// "\tfoo": tab then foo. Match "foo" at bytes 1..4. Tabs expanded to spaces
		// must not crash and the visible text must contain "foo".
		line := "\tfoo"
		got := HighlightLine(line, []ByteRange{{1, 4}}, 80, match, normal)
		if !strings.Contains(visible(got), "foo") {
			t.Fatalf("expected 'foo' visible, got %q", visible(got))
		}
		if !strings.Contains(got, "\x1b[") {
			t.Fatalf("expected styling around foo, got %q", got)
		}
	})

	t.Run("line longer than maxCells is truncated with ellipsis", func(t *testing.T) {
		line := strings.Repeat("a", 200)
		got := HighlightLine(line, []ByteRange{{0, 3}}, 10, match, normal)
		if w := len([]rune(visible(got))); w > 10 {
			t.Fatalf("truncated visible width = %d runes, want <= 10", w)
		}
		if !strings.Contains(visible(got), "…") {
			t.Fatalf("expected ellipsis in truncated output, got %q", visible(got))
		}
	})

	t.Run("submatch end inside the truncation ellipsis clamps to a rune boundary", func(t *testing.T) {
		// A line of ASCII 'a's truncated to maxCells appends "…" (U+2026, 3 UTF-8
		// bytes). With maxCells=10 the truncated string is 9 'a' + "…" = 12 bytes
		// and exactly 10 runes. A submatch whose end is 11 falls INSIDE the "…":
		// utf8.RuneCountInString(line[:11]) wrongly returns 11 (counting 2 partial
		// ellipsis bytes as RuneError replacements), one past the 10-rune line.
		// Without the rune-boundary clamp, rEnd=11 produces an out-of-range rune
		// index for lipgloss.StyleRunes (WR-03). The clamp must bring end to 10 so
		// rEnd never exceeds the line's rune count.
		line := strings.Repeat("a", 200)
		got := HighlightLine(line, []ByteRange{{0, 11}}, 10, match, normal)
		vis := visible(got)

		// Guard the assumption that this maxCells yields a sub-byte split point.
		truncated := strings.Repeat("a", 9) + "…"
		if got := len(truncated); got != 12 {
			t.Fatalf("test premise broken: truncated len = %d, want 12", got)
		}

		if !utf8.ValidString(vis) {
			t.Fatalf("highlighted output is not valid UTF-8: %q", vis)
		}
		if strings.ContainsRune(vis, utf8.RuneError) {
			t.Fatalf("output contains RuneError from a split multibyte ellipsis: %q", vis)
		}
		if w := len([]rune(vis)); w != utf8.RuneCountInString(truncated) {
			t.Fatalf("visible rune width = %d, want %d (no extra/dropped runes)", w, utf8.RuneCountInString(truncated))
		}
		if !strings.Contains(vis, "…") {
			t.Fatalf("expected an intact ellipsis, got %q", vis)
		}
	})
}
