package panes

import (
	"strconv"
	"strings"

	"charm.land/bubbles/v2/viewport"
	"charm.land/lipgloss/v2"

	"tui-search/internal/preview"
	"tui-search/internal/search"
	"tui-search/internal/theme"
)

// gutterMarker is the quiet 1-cell glyph painted in the reserved gutter column on
// the matched line (UI-SPEC §Interaction / D-07). Other lines leave it blank so
// number alignment holds.
const gutterMarker = "▸"

// gutter width bounds (UI-SPEC §Spacing): dynamic len(str(lastLineNo))+1, clamped.
const (
	gutterMinWidth = 4
	gutterMaxWidth = 6
)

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
	lines      []string
	matchLine1 int                // 1-based matched line to center on
	submatches []search.ByteRange // byte offsets on the matched line (painter: 03-02)
	notice     string             // "" or a degrade copy string (D-08/D-09)
}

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
	p.lines = msg.Lines
	p.matchLine1 = msg.LineNumber
	p.submatches = msg.Submatches
	p.notice = msg.Notice

	p.installContent()
	p.centerOnMatch()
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
	p.installContent() // gutter marker depends on the matched line
	p.centerOnMatch()
}

// SetError drives the two-line error state (file moved/unreadable between search
// and open — UI-SPEC error copy). It clears any loaded content.
func (p *Preview) SetError(_ preview.PreviewErrMsg) {
	p.errored = true
	p.loaded = false
	p.lines = nil
}

// YOffset exposes the viewport's vertical scroll position so the center-on-match
// math is assertable (used by the pane tests).
func (p Preview) YOffset() int { return p.vp.YOffset() }

// installContent feeds the plain content lines into the viewport and installs the
// constant-width line-number gutter (D-07). The gutter width is recomputed from
// the highest line number per content set so it stays constant within a render.
func (p *Preview) installContent() {
	p.vp.SetContentLines(plainContentLines(p.styles, p.lines))

	numWidth := len(strconv.Itoa(len(p.lines)))
	gutterW := numWidth + 1 // +1 reserves the matched-line marker column
	if gutterW < gutterMinWidth {
		gutterW = gutterMinWidth
	}
	if gutterW > gutterMaxWidth {
		gutterW = gutterMaxWidth
	}

	matchIdx := p.matchLine1 - 1 // 0-based index of the matched line
	styles := p.styles
	p.vp.LeftGutterFunc = func(ctx viewport.GutterContext) string {
		return renderGutter(styles, ctx, gutterW, matchIdx)
	}
}

// centerOnMatch scrolls so the matched line sits at the vertical center of the
// viewport, using the inner height (p.height). viewport.SetYOffset self-clamps to
// [0, maxYOffset], so a match near the top/bottom of a file lands flush at the
// edge instead of scrolling past it (D-10) — no EnsureVisible (Pitfall 4).
func (p *Preview) centerOnMatch() {
	matchLine0 := p.matchLine1 - 1
	p.vp.SetYOffset(matchLine0 - p.vp.Height()/2)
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
		numStr = numStr[len(numStr)-numField:] // keep the low digits if cramped
	}
	num := strings.Repeat(" ", numField-len(numStr)) + numStr

	if ctx.Index == matchIdx {
		marker := s.GutterMatchLine.Render(gutterMarker)
		return marker + s.GutterMatchLine.Render(num) + " "
	}
	return s.Gutter.Render(" ") + s.Gutter.Render(num) + " "
}

// plainContentLines paints each source line as plain FgText for this phase (no
// Chroma, no match-background block yet — 03-02 adds those).
func plainContentLines(s theme.Styles, lines []string) []string {
	out := make([]string, len(lines))
	for i, ln := range lines {
		out[i] = s.Base.Render(ln)
	}
	return out
}

// View renders the bordered preview shell for the current state. Focus changes
// only the border color (D-08/D-09). State precedence mirrors results.go:
// errored > degrade-notice(+content) > content > empty.
func (p Preview) View(focused bool) string {
	style := paneStyle(p.styles, focused).Width(p.width)
	if p.height > 0 {
		style = style.Height(p.height)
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
