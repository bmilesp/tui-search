package panes

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/viewport"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tui-search/internal/preview"
	"tui-search/internal/search"
	"tui-search/internal/theme"
)

// gutterMarker is the quiet 1-cell glyph painted in the reserved gutter column on
// the matched line (UI-SPEC §Interaction / D-07). Other lines leave it blank so
// number alignment holds.
const gutterMarker = "▸"

// gutter width bounds (UI-SPEC §Spacing): width is dynamic —
// len(str(lastLineNo))+1 (marker column) — floored at gutterMinWidth and ceilinged
// at gutterMaxWidth. The ceiling fits a 9-digit line number (999,999,999 lines +
// marker), so it grows to fit any real file's numbers rather than silently
// dropping high-order digits (WR-03). The ceiling only guards against absurd
// inputs; when even it is exceeded, renderGutter shows an unambiguous overflow
// indicator instead of a wrong-but-plausible number.
const (
	gutterMinWidth = 4
	gutterMaxWidth = 10
)

// gutterOverflow is the unambiguous "this number does not fit" indicator the
// gutter shows instead of silently truncating a line number to its low digits
// (WR-03). It is intentionally non-numeric so it can never be mistaken for a real
// line number.
const gutterOverflow = "…"

// tabWidth is the fixed column expansion for a tab before the byte→cell match
// math, mirroring search/highlight.go's tabWidth so the preview and results panes
// expand tabs identically (WR-02). Without expansion ansi.StringWidth("\t") == 0,
// so a match on a tab-indented line (the dominant case in source) would land to
// the left of the rendered text.
const tabWidth = 4

// tabSpaces is tabWidth literal spaces, the expansion target for a tab.
var tabSpaces = strings.Repeat(" ", tabWidth)

// expandTabs replaces every literal tab in a (possibly ANSI-colored) rendered line
// with tabWidth spaces. ANSI escape sequences never contain a literal tab byte, so
// a plain ReplaceAll is safe and leaves the SGR codes intact while making the
// rendered cell positions agree with the terminal (WR-02).
func expandTabs(line string) string {
	if strings.IndexByte(line, '\t') < 0 {
		return line
	}
	return strings.ReplaceAll(line, "\t", tabSpaces)
}

// shiftForTabs recomputes submatch byte offsets after tabs in src (the
// ANSI-stripped source line) are expanded to tabWidth spaces, mirroring
// search/highlight.go's shiftForTabs. Each tab byte before an offset adds
// (tabWidth-1) bytes (WR-02).
func shiftForTabs(src string, ranges []search.ByteRange) []search.ByteRange {
	if strings.IndexByte(src, '\t') < 0 {
		return ranges
	}
	added := func(off int) int {
		extra := 0
		for i := 0; i < off && i < len(src); i++ {
			if src[i] == '\t' {
				extra += tabWidth - 1
			}
		}
		return extra
	}
	out := make([]search.ByteRange, len(ranges))
	for i, r := range ranges {
		out[i] = search.ByteRange{Start: r.Start + added(r.Start), End: r.End + added(r.End)}
	}
	return out
}

// Preview is the right-hand pane: a Bubbles viewport shell with a line-number
// gutter and center-on-match scrolling. It holds a small state machine — empty
// (nothing loaded) / errored / loaded(+optional degrade notice) — and renders the
// matching copy inside the focused/blurred border (UI-SPEC §Copywriting).
//
// This phase paints content as plain FgText lines; Chroma syntax color and the
// match-background painter land in 03-02.
type Preview struct {
	styles theme.Styles
	vp     viewport.Model
	width  int
	height int

	// loaded state (set by Load / cleared/overridden by SetError).
	loaded     bool
	errored    bool
	lexed      bool               // true when lines carry Chroma SGR (do not re-wrap in Base)
	lines      []string           // per-line content (Chroma-colored when lexed, plain otherwise)
	baseLines  []string           // tab-expanded rendered lines (no match blocks), built once per install (IN-02)
	matchLine1 int                // 1-based matched line to center on
	submatches []search.ByteRange // byte offsets of the opened match on matchLine1
	notice     string             // "" or a degrade copy string (D-08/D-09)
	gutterW    int                // current gutter number+marker width (set by installContent; hit-testing)

	// mouse text-selection state (drag-to-select + Ctrl+Shift+C copy). Anchor is
	// where the drag began; head follows the pointer. Both are (line, cell)
	// positions against the TAB-EXPANDED content, matching the painter's cell
	// space. selActive is true only while the button is held (drag in progress);
	// a selection with anchor==head is empty (a plain click selects nothing).
	selActive bool
	selAnchor selPos
	selHead   selPos
	selHas    bool
}

// selPos is a (content line index, cell column) position in the preview's
// tab-expanded cell space — the same space the match-block painter uses.
type selPos struct{ Line, Cell int }

// NewPreview builds the preview shell from the injected Styles, seeding the
// viewport with the empty-state copy.
func NewPreview(s theme.Styles) Preview {
	vp := viewport.New()
	vp.SetContent(s.Base.Render("Select a result to preview."))
	return Preview{styles: s, vp: vp}
}

// SetWidth fans the resize width into the viewport (border already subtracted by
// the caller via computeLayout — RESEARCH Pitfall 5).
func (p *Preview) SetWidth(w int) {
	p.width = w
	if w > 0 {
		p.vp.SetWidth(w)
	}
}

// SetHeight fans the resize height into the viewport.
func (p *Preview) SetHeight(h int) {
	p.height = h
	if h > 0 {
		p.vp.SetHeight(h)
	}
}

// Load installs a successfully-loaded file into the pane: it stores the content +
// match metadata, feeds the plain lines into the viewport, installs the
// line-number gutter, and centers the viewport on the matched line (D-10
// clamping is free via viewport.SetYOffset). Plain FgText content this phase;
// Chroma + match-background painting land in 03-02.
func (p *Preview) Load(msg preview.PreviewLoadedMsg) {
	p.loaded = true
	p.errored = false
	p.lexed = msg.Lexed
	p.lines = msg.Lines
	p.matchLine1 = msg.LineNumber
	p.submatches = msg.Submatches
	p.notice = msg.Notice
	p.resetSelection() // new content — any prior selection is stale

	p.installContent()
	p.centerOnMatch()
	p.repaintVisible()
}

// Recenter re-centers the viewport on a new matched line WITHOUT reloading the
// file — the "same file, new match" case (UI-SPEC §Interaction). It is a no-op
// when nothing is loaded.
func (p *Preview) Recenter(lineNumber int, submatches []search.ByteRange) {
	if !p.loaded {
		return
	}
	p.matchLine1 = lineNumber
	p.submatches = submatches
	p.resetSelection() // opening a different match discards the old selection
	p.installContent() // gutter marker depends on the matched line
	p.centerOnMatch()
	p.repaintVisible()
}

// SetError drives the two-line error state (file moved/unreadable between search
// and open — UI-SPEC error copy). It clears any loaded content.
func (p *Preview) SetError(_ preview.PreviewErrMsg) {
	p.errored = true
	p.loaded = false
	p.lines = nil
	p.baseLines = nil
	p.resetSelection()
}

// YOffset exposes the viewport's vertical scroll position so the center-on-match
// math is assertable (used by the pane tests).
func (p Preview) YOffset() int { return p.vp.YOffset() }

// ScrollBy scrolls the preview viewport by n lines (positive = down/later lines,
// negative = up/earlier lines) and repaints the now-visible window so the match-
// highlight blocks (SC-4 viewport-only) follow the scroll (D-16 — mouse-wheel scroll
// over the preview pane). It is a no-op when nothing is loaded. viewport.ScrollUp/Down
// self-clamp at the top/bottom, so scrolling past either edge simply stops. The app's
// mouse handler calls this when a wheel event lands over the preview region.
func (p *Preview) ScrollBy(n int) {
	if !p.loaded || n == 0 {
		return
	}
	if n > 0 {
		p.vp.ScrollDown(n)
	} else {
		p.vp.ScrollUp(-n)
	}
	// Repaint the newly-visible lines so their match blocks render (the painter only
	// touches the viewport window, so a scroll must re-run it for the new top/bottom).
	p.repaintVisible()
}

// installContent builds the base (tab-expanded, no-match-block) content lines
// ONCE, caches them on p.baseLines for repaintVisible to reuse (IN-02), feeds them
// into the viewport so the viewport knows the line count for center-on-match
// clamping, and installs the constant-width line-number gutter (D-07). The gutter
// width is recomputed from the highest line number per content set so it stays
// constant within a render. repaintVisible later overwrites only the visible lines
// with their painted versions, reusing this same base slice instead of rebuilding.
func (p *Preview) installContent() {
	p.baseLines = p.baseContentLines()
	p.vp.SetContentLines(p.baseLines)

	numWidth := len(strconv.Itoa(len(p.lines)))
	gutterW := numWidth + 1 // +1 reserves the matched-line marker column
	if gutterW < gutterMinWidth {
		gutterW = gutterMinWidth
	}
	if gutterW > gutterMaxWidth {
		gutterW = gutterMaxWidth
	}

	p.gutterW = gutterW // stashed for the mouse hit-test (LineCellAt)

	matchIdx := p.matchLine1 - 1 // 0-based index of the matched line
	styles := p.styles
	p.vp.LeftGutterFunc = func(ctx viewport.GutterContext) string {
		return renderGutter(styles, ctx, gutterW, matchIdx)
	}
}

// centerOnMatch scrolls so the matched line sits at the vertical center of the
// viewport, using the inner height p.height as the SINGLE source of truth (WR-05).
// Previously this read p.vp.Height(), which only matches p.height because SetHeight
// fans the value in for h>0; reading p.height directly keeps the documented basis
// and the code in agreement even if the viewport height has not been set yet.
// When the height is not yet known (p.height <= 0, e.g. centering before the first
// resize), centering is a no-op — there is no meaningful center to scroll to and a
// later SetHeight/Recenter re-runs the math. viewport.SetYOffset self-clamps to
// [0, maxYOffset], so a match near the top/bottom of a file lands flush at the edge
// instead of scrolling past it (D-10) — no EnsureVisible (Pitfall 4).
func (p *Preview) centerOnMatch() {
	if p.height <= 0 {
		return
	}
	matchLine0 := p.matchLine1 - 1
	p.vp.SetYOffset(matchLine0 - p.height/2)
}

// renderGutter renders one line's gutter cell: a right-aligned line number in the
// Gutter style, prefixed by the marker column (▸ in GutterMatchLine on the
// matched line, blank elsewhere), then a 1-cell gap before the content (UI-SPEC
// §Spacing). Width is constant across lines so source text stays aligned.
func renderGutter(s theme.Styles, ctx viewport.GutterContext, gutterW, matchIdx int) string {
	// SoftWrap is OFF; a soft continuation row would carry no number. Defensive.
	if ctx.Soft {
		return s.Gutter.Render(strings.Repeat(" ", gutterW)) + " "
	}

	numField := gutterW - 1 // one column reserved for the marker
	if numField < 1 {
		numField = 1
	}
	numStr := strconv.Itoa(ctx.Index + 1) // Index is 0-based; numbers are 1-based
	if len(numStr) > numField {
		// The number does not fit even after the gutter grew to gutterMaxWidth.
		// Show an unambiguous overflow indicator rather than silently dropping
		// high-order digits, which would display a wrong-but-plausible line number
		// (WR-03). The indicator is right-aligned in the available field.
		numStr = gutterOverflow
	}
	num := strings.Repeat(" ", numField-len(numStr)) + numStr

	if ctx.Index == matchIdx {
		marker := s.GutterMatchLine.Render(gutterMarker)
		return marker + s.GutterMatchLine.Render(num) + " "
	}
	return s.Gutter.Render(" ") + s.Gutter.Render(num) + " "
}

// baseContentLines returns the per-line content WITHOUT match blocks. Lexed lines
// already carry their Chroma SGR (and an embedded BgCharcoal surface) and are used
// verbatim; plain lines are wrapped in Base so they get FgText on charcoal. The
// match painter (repaintVisible) splices the highlight blocks over the visible
// slice of these lines afterward.
func (p *Preview) baseContentLines() []string {
	out := make([]string, len(p.lines))
	for i, ln := range p.lines {
		// Expand tabs to spaces so the painted match blocks align with the rendered
		// text on tab-indented lines (WR-02). The byte→cell math in cellRangesFor
		// shifts submatch offsets the same way, so paint ranges and content agree.
		if p.lexed {
			out[i] = expandTabs(ln)
		} else {
			out[i] = p.styles.Base.Render(expandTabs(ln))
		}
	}
	return out
}

// repaintVisible re-renders ONLY the lines currently in the viewport window with
// the match-background blocks spliced in (SC-4 viewport-only). The opened match
// span on matchLine1 gets the bright MatchActive block; every other occurrence of
// the same term on a visible line gets the dim MatchVisible block (D-04). The
// painter keeps the underlying (Chroma) token foreground by injecting the block's
// background SGR around the unchanged colored run rather than re-rendering stripped
// text (D-03 / Option B). Non-visible lines keep their base rendering.
func (p *Preview) repaintVisible() {
	if !p.loaded || len(p.lines) == 0 {
		return
	}

	// Reuse the base lines installContent already built rather than rebuilding them
	// (IN-02). Copy into a fresh slice so painting the visible window does not mutate
	// the cached base (which a later repaint or recenter reuses).
	if p.baseLines == nil {
		p.baseLines = p.baseContentLines()
	}
	content := make([]string, len(p.baseLines))
	copy(content, p.baseLines)

	// The literal term to scan for on other visible lines (D-04 / Open Q3): the
	// opened submatch's text on the matched line. No rg re-run — a client-side
	// literal scan of the visible lines supplies the dim occurrences.
	term := p.openedTerm()

	top := p.vp.YOffset()
	bottom := top + p.vp.Height()
	if bottom > len(content) {
		bottom = len(content)
	}
	if top < 0 {
		top = 0
	}

	matchIdx := p.matchLine1 - 1
	for i := top; i < bottom; i++ {
		ranges := p.cellRangesFor(i, matchIdx, term)
		// Splice the mouse selection in with PRIORITY over the match blocks: clip
		// every active/dim block against the selection span so the selection band
		// reads continuously across matches (the painter skips overlapping ranges,
		// so precedence must be resolved here, mirroring the active-over-dim rule).
		if cs, ce, ok := p.selectionCellsFor(i); ok {
			clipped := make([]cellBlock, 0, len(ranges)+1)
			for _, r := range ranges {
				for _, part := range clipAgainst(r.Start, r.End, cs, ce) {
					clipped = append(clipped, cellBlock{Start: part.Start, End: part.End, Active: r.Active})
				}
			}
			ranges = append(clipped, cellBlock{Start: cs, End: ce, Selection: true})
		}
		if len(ranges) == 0 {
			continue
		}
		content[i] = paintLineBlocks(p.styles, content[i], ranges)
	}
	p.vp.SetContentLines(content)
}

// openedTerm returns the literal text of the opened match on the matched line,
// derived from the first submatch's byte offsets into that source line. Tabs in
// the term are expanded to spaces (WR-02) so the literal scan in cellRangesFor
// matches the tab-expanded source lines. Empty when there is no submatch or the
// matched line is out of range.
func (p *Preview) openedTerm() string {
	if len(p.submatches) == 0 {
		return ""
	}
	idx := p.matchLine1 - 1
	if idx < 0 || idx >= len(p.lines) {
		return ""
	}
	src := ansi.Strip(p.lines[idx]) // ORIGINAL source text (no-op for plain lines)
	sm := p.submatches[0]
	start, end := sm.Start, sm.End
	if start < 0 {
		start = 0
	}
	if end > len(src) {
		end = len(src)
	}
	if start >= end {
		return ""
	}
	// Expand tabs so the term matches the tab-expanded source scanned downstream.
	return expandTabs(src[start:end])
}

// cellBlock is a half-open [Start,End) cell range to highlight, plus whether it is
// the opened (active/bright) span, a dim visible occurrence, or the mouse
// text-selection band (Selection wins over both where it overlaps — repaintVisible
// clips the match blocks against it before painting).
type cellBlock struct {
	Start, End int
	Active     bool
	Selection  bool
}

// cellRangesFor computes the highlight cell ranges for content line index i. The
// matched line contributes its opened submatch as the BRIGHT (active) block; every
// line (including the matched one) contributes DIM blocks for other occurrences of
// term, excluding the cell span already claimed by the active block.
func (p *Preview) cellRangesFor(i, matchIdx int, term string) []cellBlock {
	origSrc := ansi.Strip(p.lines[i]) // ORIGINAL source (tabs intact)
	// expSrc is the tab-expanded source, matching the tab-expanded content lines
	// the painter slices by cell (WR-02). All cell math and the literal scan below
	// run against expSrc; submatch byte offsets are shifted to index into it too.
	src := expandTabs(origSrc)
	var ranges []cellBlock

	var activeStart, activeEnd int
	hasActive := false
	if i == matchIdx && len(p.submatches) > 0 {
		// Shift the opened submatch offsets to account for tab expansion in src.
		sm := shiftForTabs(origSrc, p.submatches[:1])[0]
		s, e := byteRangeToCells(src, sm.Start, sm.End)
		if e > s {
			activeStart, activeEnd = s, e
			hasActive = true
			ranges = append(ranges, cellBlock{Start: s, End: e, Active: true})
		}
	}

	if term != "" {
		for _, occ := range scanOccurrences(src, term) {
			s, e := byteRangeToCells(src, occ.Start, occ.End)
			if e <= s {
				continue
			}
			// The active (bright) block always wins where it overlaps a dim one
			// (D-04). Clip this dim occurrence against the active span so it never
			// suppresses or double-paints the opened match (WR-04). A dim block fully
			// inside the active span is dropped; one that straddles a boundary is
			// trimmed to the non-active remainder(s).
			if hasActive {
				for _, clip := range clipAgainst(s, e, activeStart, activeEnd) {
					ranges = append(ranges, cellBlock{Start: clip.Start, End: clip.End, Active: false})
				}
				continue
			}
			ranges = append(ranges, cellBlock{Start: s, End: e, Active: false})
		}
	}
	return ranges
}

// clipAgainst returns the parts of the half-open cell range [s,e) that do NOT
// overlap the active span [as,ae). A range fully inside the active span yields no
// parts (dropped); one that overlaps on one side yields the non-overlapping
// remainder; one straddling the active span yields the left and right remainders.
// This enforces "active wins where it overlaps a dim block" so a partially
// overlapping dim occurrence can never suppress the active highlight (WR-04).
func clipAgainst(s, e, as, ae int) []cellBlock {
	// No overlap: keep the dim range as-is.
	if e <= as || s >= ae {
		return []cellBlock{{Start: s, End: e}}
	}
	var out []cellBlock
	if s < as { // left remainder, before the active span
		out = append(out, cellBlock{Start: s, End: as})
	}
	if e > ae { // right remainder, after the active span
		out = append(out, cellBlock{Start: ae, End: e})
	}
	return out
}

// scanOccurrences returns the byte ranges of every non-overlapping occurrence of
// term in s (a literal scan — no rg, Open Q3).
func scanOccurrences(s, term string) []search.ByteRange {
	if term == "" {
		return nil
	}
	var out []search.ByteRange
	from := 0
	for {
		idx := strings.Index(s[from:], term)
		if idx < 0 {
			break
		}
		start := from + idx
		end := start + len(term)
		out = append(out, search.ByteRange{Start: start, End: end})
		from = end
	}
	return out
}

// byteRangeToCells converts a byte range into src (the ANSI-stripped source line)
// to a half-open cell-column range, mirroring the byte→rune→cell discipline in
// search/highlight.go (rg reports BYTE offsets; cells differ on multibyte/CJK/tab
// lines — Pitfall 3). It clamps to valid rune boundaries and the line length.
func byteRangeToCells(src string, start, end int) (int, int) {
	if start < 0 {
		start = 0
	}
	if end > len(src) {
		end = len(src)
	}
	for end > 0 && end <= len(src) && !utf8.RuneStart(safeByte(src, end-1)) {
		end--
	}
	for start > 0 && start < len(src) && !utf8.RuneStart(src[start]) {
		start--
	}
	if start >= end {
		return 0, 0
	}
	cs := ansi.StringWidth(src[:start])
	ce := ansi.StringWidth(src[:end])
	return cs, ce
}

// safeByte returns src[i] or 0 when i is out of range, so the rune-boundary clamp
// never panics on an end offset exactly at len(src).
func safeByte(src string, i int) byte {
	if i < 0 || i >= len(src) {
		return 0
	}
	return src[i]
}

// chromaResets are the SGR reset forms that may appear INSIDE a sliced span.
// Chroma's terminal16m formatter emits the explicit "\x1b[0m" between every
// token; ansi.ResetStyle is the shorthand "\x1b[m". Either one clears the accent
// background that blockOpenSGR opened, so the painter must re-assert the block
// background after each of these forms (CR-01 / D-03 Option B).
var chromaResets = []string{"\x1b[0m", ansi.ResetStyle}

// reassertBlockBg re-injects the block-open SGR immediately after every embedded
// Chroma reset inside span, so the accent background persists continuously across
// token boundaries (CR-01 / D-03 Option B). The token foreground still rides along
// verbatim (ansi.Cut preserves it); only the background is re-established after
// each reset that would otherwise wipe it mid-span.
func reassertBlockBg(span, open string) string {
	for _, reset := range chromaResets {
		span = strings.ReplaceAll(span, reset, reset+open)
	}
	return span
}

// rangeLess orders cell blocks by Start ascending; on an equal Start the active
// block sorts first so the bright opened match is emitted before any dim block at
// the same column and can never be skipped by the cursor advancing past it (WR-04).
func rangeLess(a, b cellBlock) bool {
	if a.Start != b.Start {
		return a.Start < b.Start
	}
	return a.Active && !b.Active
}

// paintLineBlocks splices the match-block backgrounds into one already-rendered
// content line over the given cell ranges, keeping the underlying token foreground
// (D-03 / Option B). For each range it slices the line by CELL with ansi.Cut
// (ANSI-aware, never breaks an escape) and wraps the slice with the block style's
// opening SGR + the unchanged colored run + a full reset, so the background block
// sits UNDER the existing fg rather than replacing it. Because Chroma emits a
// per-token reset INSIDE the span, the block bg is re-asserted after each embedded
// reset (reassertBlockBg) so it does not die mid-span (CR-01). Ranges are applied
// left-to-right; the bright (Active) block wins where it overlaps a dim one.
func paintLineBlocks(s theme.Styles, line string, ranges []cellBlock) string {
	// Sort ranges by Start ascending so we can stitch left→right. Dim ranges are
	// already clipped against the active span by the caller (cellRangesFor), so they
	// never overlap; on an exact-Start tie the active block sorts first so it can
	// never be suppressed by a dim block advancing the cursor (WR-04).
	for a := 1; a < len(ranges); a++ {
		for b := a; b > 0 && rangeLess(ranges[b], ranges[b-1]); b-- {
			ranges[b], ranges[b-1] = ranges[b-1], ranges[b]
		}
	}

	totalCells := ansi.StringWidth(line)
	var out strings.Builder
	cursor := 0
	for _, r := range ranges {
		if r.Start < cursor || r.Start >= r.End {
			continue // overlapping/empty — skip defensively
		}
		// Unhighlighted gap before this block, verbatim (keeps its Chroma SGR).
		if r.Start > cursor {
			out.WriteString(ansi.Cut(line, cursor, r.Start))
		}
		span := ansi.Cut(line, r.Start, r.End)
		open := blockOpenSGR(s, r)
		// Re-assert the block bg after every embedded Chroma reset so the accent
		// background persists across token boundaries (CR-01 / D-03 Option B).
		span = reassertBlockBg(span, open)
		out.WriteString(open)
		out.WriteString(span)
		out.WriteString(ansi.ResetStyle)
		cursor = r.End
	}
	if cursor < totalCells {
		out.WriteString(ansi.Cut(line, cursor, totalCells))
	}
	return out.String()
}

// blockOpenSGR returns the opening SGR escape of the block's style (selection =
// SelectionBlock, active = MatchActive, dim = MatchVisible) by rendering a sentinel
// and taking the prefix up to and including the first 'm' — the same extraction the
// pane test keys on. This reads the background (and the role's inherited fg) from
// the injected Styles, so no raw hex appears in this pane (SC-5).
func blockOpenSGR(s theme.Styles, b cellBlock) string {
	style := s.MatchVisible
	switch {
	case b.Selection:
		style = s.SelectionBlock
	case b.Active:
		style = s.MatchActive
	}
	rendered := style.Render(" ")
	if i := strings.IndexByte(rendered, 'm'); i >= 0 {
		return rendered[:i+1]
	}
	return ""
}

// View renders the bordered preview shell for the current state. Focus changes
// only the border color (D-08/D-09). State precedence mirrors results.go:
// errored > degrade-notice(+content) > content > empty.
func (p Preview) View(focused bool) string {
	// p.width/p.height are INNER content dims (the app subtracted the border in
	// computeLayout); render the bordered box at content + border so the preview fills
	// the full reserved right column and its left border meets the results pane with no
	// ~2-cell gap (FIX B). paneOuter adds the border back exactly once.
	style := paneStyle(p.styles, focused).Width(paneOuter(p.width))
	if p.height > 0 {
		style = style.Height(paneOuter(p.height))
	}

	var body string
	switch {
	case p.errored:
		body = p.renderError()
	case p.loaded && p.notice != "":
		body = lipgloss.JoinVertical(
			lipgloss.Left,
			p.styles.Banner.Render(p.notice), // PreviewNotice == Banner (no new role)
			p.vp.View(),
		)
	case p.loaded:
		body = p.vp.View()
	default:
		body = p.vp.View() // seeded "Select a result to preview."
	}
	return style.Render(body)
}

// renderError composes the verbatim two-line error copy (problem + next step),
// mirroring the results pane error shape (UI-SPEC §Copywriting).
func (p Preview) renderError() string {
	return lipgloss.JoinVertical(
		lipgloss.Left,
		p.styles.Base.Render("Couldn't open this file."),
		p.styles.Banner.Render("It may have moved or be unreadable — pick another result."),
	)
}
