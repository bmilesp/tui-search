package panes

import (
	"charm.land/bubbles/v2/viewport"

	"tui-search/internal/theme"
)

// Preview is the right-hand pane: a Bubbles viewport shell. Preview rendering
// (syntax highlight / markdown) lands in Phase 3 — this phase renders only the
// empty-state copy (UI-SPEC §Copywriting Contract) inside the focused/blurred
// border.
type Preview struct {
	styles theme.Styles
	vp     viewport.Model
	width  int
	height int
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

// View renders the bordered preview shell. Focus changes only the border color
// (D-08/D-09).
func (p Preview) View(focused bool) string {
	style := paneStyle(p.styles, focused).Width(p.width)
	if p.height > 0 {
		style = style.Height(p.height)
	}
	return style.Render(p.vp.View())
}
