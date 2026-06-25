package panes

import (
	"regexp"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"tui-search/internal/search"
	"tui-search/internal/theme"
)

// bgSGRPattern matches a truecolor background introducer (48;2;R;G;B) inside an
// SGR escape, so a test can extract the exact background bytes a style emits.
var bgSGRPattern = regexp.MustCompile(`48;2;\d+;\d+;\d+`)

// backgroundSGR renders a probe through style and returns its truecolor background
// SGR fragment (empty when the style sets no background), so the test asserts the
// FileHeader band by the bytes the INJECTED style actually emits — never a literal.
func backgroundSGR(style lipgloss.Style) string {
	return bgSGRPattern.FindString(style.Render("probe"))
}

// Wave 5 test for D-19: the file-group header row is painted on the lighter
// themed FileHeader surface (a background) so it separates file groups from their
// per-line rows. The per-line match rows must NOT carry that surface.

// TestFileHeaderBackground asserts the file-header row renders through the
// FileHeader style (background-bearing SGR present) while a match row does not.
func TestFileHeaderBackground(t *testing.T) {
	s := theme.NewStyles(theme.Miami1984())
	path := "/tmp/h.go"
	m := search.Match{Path: path, LineNumber: 3, Line: "alpha beta", Submatches: []search.ByteRange{{Start: 0, End: 5}}}

	r := NewResults(s)
	r.SetWidth(60)
	r.SetHeight(20)
	r.Reset()
	r.AddBegin(path)
	r.AddMatches([]search.Match{m})
	r.Finish(1)

	// The header row is the first visible row (index 0).
	header := r.renderRow(r.rows[0], false, r.width)

	// The FileHeader surface paints the row on the BorderMuted background (the D-19
	// "lighter than the row bg" band). We assert that specific background SGR appears
	// on the header but NOT on a per-line match row — proving the band is applied to
	// the file header only. The injected style is the source of truth for the bytes,
	// so we derive the expected background SGR from it rather than hardcoding hex.
	if !strings.Contains(stripSGR(header), "h.go") {
		t.Fatalf("file header should contain the path; got %q", stripSGR(header))
	}
	bandSGR := backgroundSGR(s.FileHeader)
	if bandSGR == "" {
		t.Fatalf("FileHeader style must define a background (D-19)")
	}
	if !strings.Contains(header, bandSGR) {
		t.Fatalf("file header row should carry the FileHeader background %q (D-19); got %q", bandSGR, header)
	}

	// A match row (index 1) must NOT carry that lighter band — only the header does.
	match := r.renderRow(r.rows[1], false, r.width)
	if strings.Contains(match, bandSGR) {
		t.Fatalf("a per-line match row must NOT carry the file-header background %q; got %q", bandSGR, match)
	}
}
