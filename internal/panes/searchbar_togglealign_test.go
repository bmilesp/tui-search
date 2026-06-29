package panes

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"tui-search/internal/theme"
)

// TestToggleBarMarkerSingleCell (D-32 alignment fix): the case-lock indicator must
// be a reliably single-cell glyph. A wide/emoji rune (display width 2, or width 1 in
// terminals that render emoji as text-presentation) makes lipgloss pad the row for a
// width the terminal does not honor, shifting the right pane border one cell early and
// printing "random chars". Every rune in the LOCKED case cell must measure EXACTLY one
// terminal cell via the project's ansi-aware width (no wide/zero-width runes).
func TestToggleBarMarkerSingleCell(t *testing.T) {
	b := NewSearchBar(theme.NewStyles(theme.Miami1984()))
	b.SetCaseLocked(true)
	// Strip styling, then walk the visible runes of the locked case cell.
	visible := ansi.Strip(b.caseCell())
	for _, r := range visible {
		if w := ansi.StringWidth(string(r)); w != 1 {
			t.Fatalf("locked case-cell rune %q has terminal width %d, want 1 (use a single-cell ASCII marker, not an emoji — D-32 alignment)", string(r), w)
		}
	}
}

// TestToggleBarRowAlignsBorder (D-32 / FIX B): the toggle-bar row must render to the
// SAME inner width as the query/include/exclude field rows in BOTH the unlocked
// (toggles free) and locked (case forced) states, so the right pane border `│` lines
// up across every row. Asserting every content line of the rendered pane has an
// identical display width is exactly the border-alignment invariant — a row that is
// one cell short pulls its right border one cell left.
func TestToggleBarRowAlignsBorder(t *testing.T) {
	for _, tc := range []struct {
		name   string
		locked bool
	}{
		{"unlocked", false},
		{"locked", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := NewSearchBar(theme.NewStyles(theme.Miami1984()))
			b.SetWidth(80)
			b.SetHeight(12)
			b.SetCaseLocked(tc.locked)

			view := b.View(true)
			lines := strings.Split(strings.TrimRight(view, "\n"), "\n")
			if len(lines) < 3 {
				t.Fatalf("expected a multi-row bordered pane, got %d lines", len(lines))
			}
			want := ansi.StringWidth(lines[0])
			for i, ln := range lines {
				if got := ansi.StringWidth(ln); got != want {
					t.Fatalf("row %d display width = %d, want %d (all rows incl. the toggle bar must share one inner width so the right border aligns — D-32/FIX B)\nrow: %q", i, got, want, ansi.Strip(ln))
				}
			}
		})
	}
}
