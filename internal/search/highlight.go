package search

import (
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// tabWidth is the fixed column expansion for a tab before cell math, so cell
// columns line up deterministically with rune positions (RESEARCH §Q1 / A6).
const tabWidth = 4

// HighlightLine paints the submatch spans of one result line in the match style,
// the rest in the normal style. It performs the load-bearing byte→rune→cell
// conversion for P2-D05: rg reports submatch offsets as BYTE offsets, but
// lipgloss.StyleRunes wants RUNE indices, so a naive byte index would shift the
// highlight right by N on any line with N multibyte runes before the match
// (RESEARCH Pitfall 1).
//
// Pipeline: (1) defensive early-return on no submatches or maxCells<1 (mirrors
// theme.GradientHelpBar's zero-size guard); (2) expand tabs to spaces for
// deterministic cell math (A6); (3) cell-truncate to maxCells with an ellipsis
// via ansi.TruncateWc; (4) map each surviving byte range to rune indices via
// utf8.RuneCountInString(line[:byteOffset]); (5) paint with lipgloss.StyleRunes.
//
// match and normal are caller-supplied theme.Styles values (e.g.
// Styles.MatchHighlight / Styles.Base) — there is NO raw hex here (SC-5).
// Table-tested by TestHighlightLine (ASCII/héllo/CJK/tab/truncation/empty).
func HighlightLine(line string, submatches []ByteRange, maxCells int, match, normal lipgloss.Style) string {
	if len(submatches) == 0 || maxCells < 1 {
		return line
	}

	// (2) Expand tabs so cell columns match rune columns deterministically.
	// Tabs make submatch byte offsets ambiguous against displayed cells; with no
	// tab present this is a no-op and offsets are preserved exactly.
	if strings.IndexByte(line, '\t') >= 0 {
		expanded := strings.ReplaceAll(line, "\t", strings.Repeat(" ", tabWidth))
		// Shift submatch byte offsets to account for the expansion. Each tab at
		// byte position p that precedes an offset adds (tabWidth-1) bytes.
		submatches = shiftForTabs(line, submatches)
		line = expanded
	}

	// (3) Cell-truncate long/minified lines BEFORE styling (RESEARCH §Q4/Q1 step 4).
	if ansi.StringWidth(line) > maxCells {
		line = ansi.TruncateWc(line, maxCells, "…")
	}

	// (4) Convert surviving byte ranges to rune indices; drop ranges that fall
	// entirely outside the (possibly truncated) line.
	lineBytes := len(line)
	idx := make([]int, 0, 8)
	for _, sm := range submatches {
		start, end := sm.Start, sm.End
		if start < 0 {
			start = 0
		}
		if end > lineBytes {
			end = lineBytes
		}
		// Clamp end back to a valid UTF-8 rune boundary. ansi.TruncateWc appends a
		// multibyte "…" (U+2026, 3 bytes); a submatch end that lands inside those
		// bytes (end < lineBytes, so not caught above) would make
		// utf8.RuneCountInString(line[:end]) count the partial bytes as RuneError
		// replacements, yielding an off-by-one rune index for StyleRunes (WR-03).
		for end > 0 && !utf8.RuneStart(line[end-1]) {
			end--
		}
		if start >= end {
			continue
		}
		rStart := utf8.RuneCountInString(line[:start])
		rEnd := utf8.RuneCountInString(line[:end])
		for i := rStart; i < rEnd; i++ {
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return normal.Render(line)
	}

	// (5) Paint matched runes in match style, the rest in normal.
	return lipgloss.StyleRunes(line, idx, match, normal)
}

// shiftForTabs recomputes submatch byte offsets after tabs in orig are expanded
// to tabWidth spaces. For each offset, every tab byte at a position < offset adds
// (tabWidth-1) to the offset.
func shiftForTabs(orig string, ranges []ByteRange) []ByteRange {
	// Precompute, for each byte offset boundary we care about, the added bytes.
	added := func(off int) int {
		extra := 0
		for i := 0; i < off && i < len(orig); i++ {
			if orig[i] == '\t' {
				extra += tabWidth - 1
			}
		}
		return extra
	}
	out := make([]ByteRange, len(ranges))
	for i, r := range ranges {
		out[i] = ByteRange{Start: r.Start + added(r.Start), End: r.End + added(r.End)}
	}
	return out
}
