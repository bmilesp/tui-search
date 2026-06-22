package panes

import (
	"strconv"
	"strings"
	"testing"

	"charm.land/bubbles/v2/viewport"
	"github.com/charmbracelet/x/ansi"

	"tui-search/internal/preview"
	"tui-search/internal/search"
	"tui-search/internal/theme"
)

// Wave 0 (plan 03-00) RED tests for the preview pane render contract. They mirror
// results_layout_test.go: construct the pane via NewPreview(theme.NewStyles(...)),
// set inner dims, feed a canned preview.PreviewLoadedMsg / error, and assert on
// View(focused) substrings + the center-on-match YOffset math.
//
// They reference pane methods that DON'T EXIST in Wave 0 — Preview.Load,
// Preview.SetError, Preview.YOffset — so they FAIL to compile (RED) until plan
// 03-01 (gutter + center + state) adds them. That compile-RED is the intended
// Wave 0 state. NO real file I/O — canned msgs only.

// newTestPreview builds a preview pane wide/tall enough that single-line copy is
// not soft-wrapped, mirroring newTestResults.
func newTestPreview() Preview {
	s := theme.NewStyles(theme.Miami1984())
	p := NewPreview(s)
	p.SetWidth(60)
	p.SetHeight(20) // inner height H — center math uses H/2
	return p
}

// mkLines returns n numbered plain lines so center/clamp math is deterministic.
func mkLines(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "line content row"
	}
	return out
}

// TestPreviewCenterOnMatch (PRV-02 / SC-2): after Load with a mid-file match and
// inner height H, the viewport YOffset must center the match (matchLine0 - H/2)
// so context lines appear above and below it.
func TestPreviewCenterOnMatch(t *testing.T) {
	p := newTestPreview() // H = 20
	const matchLine = 50  // 1-based, mid-file
	p.Load(preview.PreviewLoadedMsg{
		Epoch:      1,
		Lines:      mkLines(100),
		LineNumber: matchLine,
		Submatches: []search.ByteRange{{Start: 0, End: 4}},
		Lexed:      true,
	})

	matchLine0 := matchLine - 1 // 0-based
	want := matchLine0 - 20/2   // H/2 above the match
	if got := p.YOffset(); got != want {
		t.Fatalf("center-on-match: YOffset = %d, want %d (matchLine0 %d - H/2)",
			got, want, matchLine0)
	}
}

// TestPreviewCenterClamp (D-10): a match on line 1 clamps YOffset to 0 (no scroll
// above top); a match near EOF clamps to the max offset (no scroll past bottom).
func TestPreviewCenterClamp(t *testing.T) {
	// Match at line 1 → cannot scroll above the top.
	top := newTestPreview()
	top.Load(preview.PreviewLoadedMsg{
		Epoch: 1, Lines: mkLines(100), LineNumber: 1, Lexed: true,
	})
	if got := top.YOffset(); got != 0 {
		t.Fatalf("match at line 1 must clamp YOffset to 0 (D-10); got %d", got)
	}

	// Match at the last line → clamp to the maximum offset (lines - H), never past.
	bottom := newTestPreview() // H = 20
	bottom.Load(preview.PreviewLoadedMsg{
		Epoch: 1, Lines: mkLines(100), LineNumber: 100, Lexed: true,
	})
	maxOffset := 100 - 20
	if got := bottom.YOffset(); got != maxOffset {
		t.Fatalf("match near EOF must clamp YOffset to max (%d) (D-10); got %d",
			maxOffset, got)
	}
}

// TestPreviewGutter (D-07): View shows right-aligned line numbers and the matched
// line carries the marker glyph in the GutterMatchLine style.
func TestPreviewGutter(t *testing.T) {
	p := newTestPreview()
	p.Load(preview.PreviewLoadedMsg{
		Epoch: 1, Lines: mkLines(30), LineNumber: 5, Lexed: true,
	})
	out := p.View(true)
	// A line number from the visible window must render in the gutter.
	if !strings.Contains(out, "5") {
		t.Fatalf("gutter must render line numbers (D-07); got:\n%s", out)
	}
	// The matched-line marker glyph must appear (the gutter marker column, D-07).
	if !strings.Contains(out, "▸") {
		t.Fatalf("matched line must show the gutter marker glyph (D-07); got:\n%s", out)
	}
}

// TestPreviewMatchBlock (D-03 / D-04 / SC-3): the matched span on the matched
// line carries the accent match-block background; the opened match is rendered
// with the active (brighter) block, distinct from other visible occurrences.
func TestPreviewMatchBlock(t *testing.T) {
	p := newTestPreview()
	// "needle here and needle there" — two occurrences; only the matched span
	// (the first, per Submatches) is the OPENED match → MatchActive; any other
	// visible occurrence would use MatchVisible.
	lines := []string{"needle here and needle there"}
	p.Load(preview.PreviewLoadedMsg{
		Epoch:      1,
		Lines:      lines,
		LineNumber: 1,
		Submatches: []search.ByteRange{{Start: 0, End: 6}}, // "needle"
		Lexed:      true,
	})
	out := p.View(true)

	s := theme.NewStyles(theme.Miami1984())
	// The active match block applies its background SGR somewhere in the output.
	activeProbe := s.MatchActive.Render("needle")
	if !strings.Contains(out, ansiBgOf(activeProbe)) {
		t.Fatalf("opened match span must carry the active match-block background (D-04/SC-3); got:\n%s", out)
	}
}

// TestPreviewMatchBlockBgContinuity (CR-01 / D-03 Option B): a match that spans
// MULTIPLE Chroma tokens must keep the accent background under EVERY token, not
// just the first. Chroma emits a per-token reset ("\x1b[0m") between tokens; the
// painter must re-assert the block-open SGR after each embedded reset so the
// background is continuous across the whole span. This fails against the old
// painter (which let the bg die after the first internal reset) and passes once
// the bg is re-asserted.
func TestPreviewMatchBlockBgContinuity(t *testing.T) {
	p := newTestPreview()
	// A pre-rendered Chroma-style line: two tokens ("func"/" main") each wrapped in
	// a truecolour fg SGR and terminated by the per-token reset Chroma emits. The
	// opened submatch [0,9) ("func main") crosses the token boundary, so the painter
	// must keep the active bg active over BOTH tokens.
	const tok1 = "\x1b[38;2;255;0;0m" // red fg ("func")
	const tok2 = "\x1b[38;2;0;255;0m" // green fg (" main")
	const rst = "\x1b[0m"             // Chroma's per-token reset
	chromaLine := tok1 + "func" + rst + tok2 + " main" + rst
	p.Load(preview.PreviewLoadedMsg{
		Epoch:      1,
		Lines:      []string{chromaLine},
		LineNumber: 1,
		Submatches: []search.ByteRange{{Start: 0, End: 9}}, // "func main" spans both tokens
		Lexed:      true,
	})
	out := p.View(true)

	s := theme.NewStyles(theme.Miami1984())
	activeBg := ansiBgOf(s.MatchActive.Render(" "))

	// The active bg must be re-asserted AFTER the embedded reset that sits between
	// the two tokens inside the span — proving the background survives the token
	// boundary. The old painter emitted "...func<reset><green> main..." with no bg
	// re-open after the reset, so this substring would be absent.
	wantAfterReset := rst + activeBg
	if !strings.Contains(out, wantAfterReset) {
		t.Fatalf("active match bg must be re-asserted after each embedded Chroma reset so it spans token boundaries (CR-01/D-03 Option B);\nwant %q after reset\ngot:\n%q", activeBg, out)
	}

	// The second token's foreground must still be present (foreground half of D-03
	// Option B is preserved by ansi.Cut).
	if !strings.Contains(out, tok2) {
		t.Fatalf("token foreground must survive under the accent bg (D-03 Option B); got:\n%q", out)
	}
}

// TestPreviewMatchBlockTabAlignment (WR-02): on a tab-indented line the match
// block must cover the matched CELLS, accounting for tab expansion. A line "\tfoo"
// with the submatch on "foo" (bytes [1,4)) must yield a cell block starting at
// cell tabWidth (the tab expands to tabWidth spaces) — not cell 0, which is what
// the old (no-expansion) path produced because ansi.StringWidth("\t") == 0.
func TestPreviewMatchBlockTabAlignment(t *testing.T) {
	p := newTestPreview()
	p.Load(preview.PreviewLoadedMsg{
		Epoch:      1,
		Lines:      []string{"\tfoo"},
		LineNumber: 1,
		Submatches: []search.ByteRange{{Start: 1, End: 4}}, // "foo" after the tab
		Lexed:      false,
	})

	ranges := p.cellRangesFor(0, 0, p.openedTerm())
	var active *cellBlock
	for i := range ranges {
		if ranges[i].Active {
			active = &ranges[i]
			break
		}
	}
	if active == nil {
		t.Fatalf("tab-indented matched line must produce an active block; got %+v", ranges)
	}
	if active.Start != tabWidth || active.End != tabWidth+3 {
		t.Fatalf("match block must align to expanded tab cells: got [%d,%d) want [%d,%d) (WR-02)",
			active.Start, active.End, tabWidth, tabWidth+3)
	}

	// The painted line must carry the active bg AT the expanded position, i.e. the
	// first tabWidth cells (the indent) precede the highlight.
	out := p.View(true)
	if !strings.Contains(out, "foo") {
		t.Fatalf("matched text must still render; got:\n%q", out)
	}
}

// TestPreviewCenterUsesHeight (WR-05): centerOnMatch must use p.height as the
// single source of truth, and be a no-op when the height is not yet known, rather
// than depending on p.vp.Height() (which only happens to match because SetHeight
// fans positive heights into the viewport).
func TestPreviewCenterUsesHeight(t *testing.T) {
	// Height not yet set (p.height == 0): centering is a no-op, no panic, YOffset 0.
	noH := NewPreview(theme.NewStyles(theme.Miami1984()))
	noH.SetWidth(60)
	noH.Load(preview.PreviewLoadedMsg{
		Epoch: 1, Lines: mkLines(100), LineNumber: 50, Lexed: true,
	})
	if got := noH.YOffset(); got != 0 {
		t.Fatalf("centering before height is known must be a no-op (YOffset 0, WR-05); got %d", got)
	}

	// With a known height, centering uses p.height/2 (matches the documented basis).
	p := newTestPreview() // H = 20
	p.Load(preview.PreviewLoadedMsg{
		Epoch: 1, Lines: mkLines(100), LineNumber: 50, Lexed: true,
	})
	want := (50 - 1) - 20/2
	if got := p.YOffset(); got != want {
		t.Fatalf("center math must use p.height/2 (WR-05); got %d want %d", got, want)
	}
}

// TestPreviewMatchBlockOverlapActiveWins (WR-04): a dim occurrence that PARTIALLY
// overlaps the active span must never suppress the active highlight. The active
// block must survive intact and dim blocks must be clipped to the non-active
// region. Line "abcabc": active submatch "bca" at [1,4); term "abc" occurs at
// [0,3) (overlaps active) and [3,6) (disjoint).
func TestPreviewMatchBlockOverlapActiveWins(t *testing.T) {
	p := newTestPreview()
	p.Load(preview.PreviewLoadedMsg{
		Epoch:      1,
		Lines:      []string{"abcabc"},
		LineNumber: 1,
		Submatches: []search.ByteRange{{Start: 1, End: 4}}, // "bca"
		Lexed:      false,
	})
	// Force the dim term to "abc" (overlaps the active "bca" at [1,4)).
	ranges := p.cellRangesFor(0, 0, "abc")

	var active *cellBlock
	for i := range ranges {
		if ranges[i].Active {
			if active != nil {
				t.Fatalf("expected exactly one active block; got >1 in %+v", ranges)
			}
			active = &ranges[i]
		}
	}
	if active == nil {
		t.Fatalf("active block must survive a partially-overlapping dim occurrence (WR-04); got %+v", ranges)
	}
	if active.Start != 1 || active.End != 4 {
		t.Fatalf("active block must keep its full span [1,4); got [%d,%d) (WR-04)", active.Start, active.End)
	}
	// No dim block may overlap the active span [1,4).
	for _, r := range ranges {
		if r.Active {
			continue
		}
		if r.Start < active.End && r.End > active.Start {
			t.Fatalf("dim block [%d,%d) overlaps the active span [%d,%d) (WR-04); ranges=%+v",
				r.Start, r.End, active.Start, active.End, ranges)
		}
	}
}

// TestPreviewGutterLargeFile (WR-03): a file with >99,999 lines must render its
// real line numbers in full (the gutter grows to fit), never a wrong-but-plausible
// truncation like "00000" for 100000. And when a number genuinely cannot fit the
// gutter shows the unambiguous overflow indicator, not low digits.
func TestPreviewGutterLargeFile(t *testing.T) {
	s := theme.NewStyles(theme.Miami1984())

	// 100000 lines → gutterW = len("100000")+1 = 7 (≤ gutterMaxWidth). The number
	// 100000 must render in full, with no high-order digits dropped.
	const total = 100000
	gutterW := len(strconv.Itoa(total)) + 1
	if gutterW < gutterMinWidth {
		gutterW = gutterMinWidth
	}
	if gutterW > gutterMaxWidth {
		gutterW = gutterMaxWidth
	}
	ctx := viewport.GutterContext{Index: total - 1} // line 100000 (0-based)
	got := stripANSI(renderGutter(s, ctx, gutterW, -1))
	if !strings.Contains(got, "100000") {
		t.Fatalf("gutter must show the full line number 100000 (WR-03); got %q", got)
	}
	// The truncation bug would have produced "00000" (low 5 digits) without "100000".
	if strings.TrimSpace(got) == "00000" {
		t.Fatalf("gutter must not silently drop high-order digits (WR-03); got %q", got)
	}

	// Overflow path: a number wider than the gutter field shows the indicator, not
	// its low digits. Force a cramped field (gutterW too small for the number).
	cramped := stripANSI(renderGutter(s, viewport.GutterContext{Index: 1234567}, gutterMinWidth, -1))
	if strings.Contains(cramped, "234") { // low digits of 1234568 would be wrong-but-plausible
		t.Fatalf("cramped gutter must not show wrong-but-plausible low digits (WR-03); got %q", cramped)
	}
	if !strings.Contains(cramped, gutterOverflow) {
		t.Fatalf("cramped gutter must show the overflow indicator %q (WR-03); got %q", gutterOverflow, cramped)
	}
}

// stripANSI removes SGR escapes so gutter-number assertions key on the visible
// text only.
func stripANSI(s string) string { return ansi.Strip(s) }

// ansiBgOf extracts the leading SGR prefix of a rendered probe so the assertion
// keys on the background escape, not the wrapped text (which truncation/painting
// may alter). It returns the substring up to and including the first 'm'.
func ansiBgOf(rendered string) string {
	if i := strings.IndexByte(rendered, 'm'); i >= 0 {
		return rendered[:i+1]
	}
	return rendered
}

// TestPreviewError (error copy): a PreviewErrMsg drives the two-line error state
// with the verbatim UI-SPEC copy (problem + next step).
func TestPreviewError(t *testing.T) {
	p := newTestPreview()
	p.SetError(preview.PreviewErrMsg{Epoch: 1})
	out := p.View(true)
	if !strings.Contains(out, "Couldn't open this file.") {
		t.Fatalf("error state must show the verbatim problem copy; got:\n%s", out)
	}
	if !strings.Contains(out, "pick another result.") {
		t.Fatalf("error state must show the verbatim next-step copy; got:\n%s", out)
	}
}
