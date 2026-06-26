// Package panes holds the three styled pane shells of the foundation TUI: the
// search bar, the results list, and the preview. Every pane consumes the
// injected theme.Styles and never references a raw color: no hex literal and no
// direct lipgloss color constructor appears in this package (SC-5 / THM-01).
package panes

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"tui-search/internal/theme"
)

// promptCells is the rendered cell width of a textinput prompt (FIX B). It is
// ansi-aware so a styled prompt is measured by its visible width, not its byte
// length.
func promptCells(prompt string) int { return ansi.StringWidth(prompt) }

// SubFocusPos is the search bar's internal sub-focus FSM (subFocus): which control
// inside the (single bordered) search-bar pane currently receives input. It wraps
// query → include → exclude → toggleBar (P2-D15). The sub-focus is signalled ONLY
// by the active field's lavender label (FieldLabelActive) — never by a border
// change or content dimming (P2-D15; the pane border stays the sole PANE focus
// signal, D-08). It is exported so the app layer can route ↑/↓ and toggle-bar keys
// by position without re-deriving the FSM.
type SubFocusPos int

// subFocus is an in-package alias used throughout this file for the sub-focus FSM.
type subFocus = SubFocusPos

const (
	SubQuery SubFocusPos = iota
	SubInclude
	SubExclude
	SubToggleBar
	SubReplace    // D-01: only reachable while the replace field is open
	subFocusCount // sentinel — number of sub-focus positions
)

// renderOrder is the sub-focus traversal order in the EXACT top-to-bottom order
// the fields render in View (FIX C): Query, then Replace (skipped when the replace
// row is closed), then Include, Exclude, and the toggle bar. The enum constant
// VALUES are NOT in render order (SubReplace is declared last so it can be a
// no-op-when-closed stop without renumbering the Phase 2 positions), so the cycle
// walks THIS slice rather than incrementing the enum — otherwise down-arrow from
// Replace jumps back UP to Query instead of advancing to Include.
var renderOrder = []subFocus{SubQuery, SubReplace, SubInclude, SubExclude, SubToggleBar}

// orderIndex returns f's position in renderOrder (0 if absent, defensive).
func orderIndex(f subFocus) int {
	for i, s := range renderOrder {
		if s == f {
			return i
		}
	}
	return 0
}

// next advances the sub-focus one slot in rendered order, wrapping.
func (f subFocus) next() subFocus {
	return renderOrder[(orderIndex(f)+1)%len(renderOrder)]
}

// prev reverses the sub-focus one slot in rendered order, wrapping.
func (f subFocus) prev() subFocus {
	return renderOrder[(orderIndex(f)+len(renderOrder)-1)%len(renderOrder)]
}

// toggleCount is the number of option toggles in the toggle bar (case/word/regex).
const toggleCount = 3

// SearchBar is the top of the left column: three stacked textinput fields
// (query / include-glob / exclude-glob) plus a 1-row option toggle bar
// (case Aa / word W / regex .*). A sub-focus FSM moves input among the fields and
// the toggle bar; the sub-focused field's label renders in lavender (P2-D15) and
// active toggles render cyan+bold, inactive muted+faint (P2-D06).
type SearchBar struct {
	styles  theme.Styles
	query   textinput.Model
	include textinput.Model
	exclude textinput.Model
	replace textinput.Model // D-01: VS Code-style replacement field under the query
	width   int
	height  int

	replaceOpen bool // D-01: the replace field is only present/reachable when open

	// Sub-focus FSM + toggle bar state (Plan 02-03).
	sub          subFocus // which control receives input (P2-D15)
	activeToggle int      // focused toggle index (0=case,1=word,2=regex) while sub==toggleBar

	caseSensitive bool // -s when true, -i when false (SRCH-03)
	wholeWord     bool // -w when true (SRCH-04)
	regex         bool // regex when true, -F (fixed-strings) when false (SRCH-05)
}

// NewSearchBar builds the search-bar from the injected Styles. Placeholders match
// UI-SPEC exactly: "Search…", "Include: e.g. *.go src/", "Exclude: e.g. *_test.go
// vendor/". The query field is the default sub-focus so typed keys land there and
// `q` is literal (P2-D19).
func NewSearchBar(s theme.Styles) SearchBar {
	mk := func(placeholder string) textinput.Model {
		ti := textinput.New()
		ti.Placeholder = placeholder
		return ti
	}
	b := SearchBar{
		styles:  s,
		query:   mk("Search…"),
		include: mk("Include: e.g. *.go src/"),
		exclude: mk("Exclude: e.g. *_test.go vendor/"),
		replace: mk("Replace…"),
		sub:     SubQuery,
	}
	// Replace uses the same default prompt as the other fields — the redundant
	// "replace: " left-prompt is removed; the "Replace" label above the field is
	// the identifier (verification feedback 2026-06-26).
	b.query.Focus()
	return b
}

// SubFocus reports the current sub-focus position (used by the app/tests to know
// where typed keys and toggle-bar nav land).
func (b SearchBar) SubFocus() subFocus { return b.sub }

// Query returns the trimmed query text the app submits to search.BuildArgs.
func (b SearchBar) Query() string { return strings.TrimSpace(b.query.Value()) }

// Includes returns the space-split include-glob tokens with empties dropped
// (strings.Fields collapses any run of whitespace) — VS Code style (SRCH-08).
func (b SearchBar) Includes() []string { return strings.Fields(b.include.Value()) }

// Excludes returns the space-split exclude-glob tokens with empties dropped
// (SRCH-09).
func (b SearchBar) Excludes() []string { return strings.Fields(b.exclude.Value()) }

// CaseSensitive reports the case toggle (SRCH-03).
func (b SearchBar) CaseSensitive() bool { return b.caseSensitive }

// WholeWord reports the whole-word toggle (SRCH-04).
func (b SearchBar) WholeWord() bool { return b.wholeWord }

// Regex reports the regex toggle (SRCH-05).
func (b SearchBar) Regex() bool { return b.regex }

// Replacement returns the replace field's text verbatim. It is deliberately NOT
// trimmed: leading/trailing whitespace in a replacement is significant (D-01).
func (b SearchBar) Replacement() string { return b.replace.Value() }

// ReplaceOpen reports whether the replace field is currently shown/reachable (D-01).
func (b SearchBar) ReplaceOpen() bool { return b.replaceOpen }

// ToggleReplace flips the replace field open/closed (D-01). When opening, the
// field joins the sub-focus cycle. When closing while it is the sub-focus, the
// sub-focus falls back to SubQuery so the FSM never points at a hidden field.
func (b *SearchBar) ToggleReplace() {
	b.replaceOpen = !b.replaceOpen
	if !b.replaceOpen && b.sub == SubReplace {
		b.setSubFocus(SubQuery)
	}
}

// FocusReplace moves the sub-focus directly onto the replace field (D-01 amended).
// It is the reveal+focus seam shared by Tab, Ctrl+H, and a mouse click on the
// replace row: callers ToggleReplace() to open first, then FocusReplace() so the
// field is immediately ready for typing. It is a no-op-safe setter — it only
// re-targets the textinput and never opens/closes the row itself.
func (b *SearchBar) FocusReplace() { b.setSubFocus(SubReplace) }

// ToggleCase flips the case-sensitive toggle (SRCH-03).
func (b *SearchBar) ToggleCase() { b.caseSensitive = !b.caseSensitive }

// ToggleWord flips the whole-word toggle (SRCH-04).
func (b *SearchBar) ToggleWord() { b.wholeWord = !b.wholeWord }

// ToggleRegex flips the regex toggle (SRCH-05).
func (b *SearchBar) ToggleRegex() { b.regex = !b.regex }

// NextSubFocus advances the sub-focus (query→include→exclude→toggleBar→replace,
// wrapping) and re-targets the focused textinput (P2-D15). SubReplace is skipped
// while the replace field is closed (D-01).
func (b *SearchBar) NextSubFocus() { b.setSubFocus(b.skipClosed(b.sub.next(), subFocus.next)) }

// PrevSubFocus reverses the sub-focus (wrapping) and re-targets the textinput.
// SubReplace is skipped while the replace field is closed (D-01).
func (b *SearchBar) PrevSubFocus() { b.setSubFocus(b.skipClosed(b.sub.prev(), subFocus.prev)) }

// skipClosed steps over SubReplace (in the given direction) while the replace
// field is closed so the FSM never lands on a hidden field (D-01). When replace is
// open SubReplace is a normal stop. The step fn keeps the wrap math in one place.
func (b *SearchBar) skipClosed(f subFocus, step func(subFocus) subFocus) subFocus {
	if !b.replaceOpen && f == SubReplace {
		return step(f)
	}
	return f
}

// setSubFocus applies a sub-focus change: Focus() the active textinput and Blur()
// the others; the toggle bar focuses no textinput.
func (b *SearchBar) setSubFocus(f subFocus) {
	b.sub = f
	b.query.Blur()
	b.include.Blur()
	b.exclude.Blur()
	b.replace.Blur()
	switch f {
	case SubQuery:
		b.query.Focus()
	case SubInclude:
		b.include.Focus()
	case SubExclude:
		b.exclude.Focus()
	case SubToggleBar:
		// no textinput focused; activeToggle drives ←/→ + space.
	case SubReplace:
		b.replace.Focus()
	}
}

// MoveToggleLeft moves the focused toggle left (clamped at the first toggle).
func (b *SearchBar) MoveToggleLeft() {
	if b.activeToggle > 0 {
		b.activeToggle--
	}
}

// MoveToggleRight moves the focused toggle right (clamped at the last toggle).
func (b *SearchBar) MoveToggleRight() {
	if b.activeToggle < toggleCount-1 {
		b.activeToggle++
	}
}

// FlipFocusedToggle flips whichever toggle the toggle bar currently focuses.
func (b *SearchBar) FlipFocusedToggle() {
	switch b.activeToggle {
	case 0:
		b.ToggleCase()
	case 1:
		b.ToggleWord()
	case 2:
		b.ToggleRegex()
	}
}

// Update forwards a message (typically a typed key while the search-bar pane is
// focused) to the currently sub-focused textinput so editing lands in the right
// field and `q` stays literal (P2-D19). When the toggle bar is sub-focused there
// is no textinput to receive keys (the app routes ←/→/space directly).
func (b *SearchBar) Update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	switch b.sub {
	case SubQuery:
		b.query, cmd = b.query.Update(msg)
	case SubInclude:
		b.include, cmd = b.include.Update(msg)
	case SubExclude:
		b.exclude, cmd = b.exclude.Update(msg)
	case SubToggleBar:
		// no-op: the toggle bar consumes ←/→/space via the app, not text input.
	case SubReplace:
		b.replace, cmd = b.replace.Update(msg)
	}
	return cmd
}

// SetQuery sets the query field value (test/seam helper).
func (b *SearchBar) SetQuery(v string) { b.query.SetValue(v) }

// SetInclude sets the include-glob field value (test/seam helper).
func (b *SearchBar) SetInclude(v string) { b.include.SetValue(v) }

// SetExclude sets the exclude-glob field value (test/seam helper).
func (b *SearchBar) SetExclude(v string) { b.exclude.SetValue(v) }

// SetReplacement sets the replace field value (test/seam helper + in-session
// restore). Value is stored verbatim — see Replacement() (D-01).
func (b *SearchBar) SetReplacement(v string) { b.replace.SetValue(v) }

// fieldTextWidth converts the pane inner content width to a textinput text-area
// width that, once its prompt and the trailing cursor cell are added, renders
// within the inner area (FIX B): a Bubbles textinput renders prompt + textWidth + 1
// (cursor) cells, so a field with a longer prompt (e.g. the replace field's
// "replace: ") must get a correspondingly NARROWER text area or it overflows the
// pane box past the right border. Floors at 1 so a tiny pane still renders.
func fieldTextWidth(inner, promptCells int) int {
	tw := inner - promptCells - 1 // -1 for the trailing cursor cell
	if tw < 1 {
		tw = 1
	}
	return tw
}

// SetWidth fans the resize width into each textinput (border already subtracted
// by the caller via computeLayout). Each field's text-area width is sized from the
// SAME inner budget minus that field's own prompt width, so the longer replace
// prompt never pushes its field past the pane border (FIX B).
func (b *SearchBar) SetWidth(w int) {
	b.width = w
	inner := w - 2 // leave room for the field label/prompt padding
	if inner < 1 {
		inner = 1
	}
	b.query.SetWidth(fieldTextWidth(inner, promptCells(b.query.Prompt)))
	b.include.SetWidth(fieldTextWidth(inner, promptCells(b.include.Prompt)))
	b.exclude.SetWidth(fieldTextWidth(inner, promptCells(b.exclude.Prompt)))
	b.replace.SetWidth(fieldTextWidth(inner, promptCells(b.replace.Prompt)))
}

// SetHeight records the allotted height for the search-bar region.
func (b *SearchBar) SetHeight(h int) { b.height = h }

// View renders the bordered search-bar. The PANE border color is the only thing
// that changes with PANE focus (FocusedPane vs BlurredPane — D-08). Within the
// pane, the sub-focused field's LABEL renders in lavender (FieldLabelActive,
// P2-D15) — the sole sub-focus signal — and the toggle bar paints ON toggles
// cyan+bold (ActiveToggle) and OFF toggles muted+faint (InactiveToggle, P2-D06).
func (b SearchBar) View(focused bool) string {
	parts := []string{
		b.label("Query", SubQuery),
		b.query.View(),
	}
	// D-01: the replace field sits directly under the query (no blank row between
	// — VS Code style), and only when replace mode is open. When closed the pane
	// reflows to its Phase 2 height with no reserved gap.
	if b.replaceOpen {
		parts = append(parts,
			b.label("Replace", SubReplace),
			b.replace.View(),
		)
	}
	parts = append(parts,
		b.label("Include", SubInclude),
		b.include.View(),
		b.label("Exclude", SubExclude),
		b.exclude.View(),
		b.toggleBarView(),
	)
	rows := lipgloss.JoinVertical(lipgloss.Left, parts...)
	// Constrain the rendered pane to EXACTLY its allotted inner height (FIX A): the
	// stacked labels/inputs can free-flow one row taller than the reserved
	// searchBarHeight budget, which inflated the left column past BodyHeight and
	// pushed the menu/status bar off the bottom of the screen. Pinning Height(b.height)
	// (border already subtracted by the caller via SetHeight) makes the search-bar
	// region occupy precisely the rows relayout reserved for it — mirroring the
	// results and preview panes, which already pin their height.
	style := paneStyle(b.styles, focused).Width(paneOuter(b.width))
	if b.height > 0 {
		style = style.Height(paneOuter(b.height))
	}
	return style.Render(rows)
}

// label renders a field label, lavender (FieldLabelActive) when its field is the
// sub-focus, otherwise normal bold (P2-D15). The color is taken ONLY from the
// injected style — no raw hex/lipgloss.Color in this file (SC-5).
func (b SearchBar) label(text string, owner subFocus) string {
	if b.sub == owner {
		return b.styles.FieldLabelActive.Render(text)
	}
	return b.styles.Base.Bold(true).Render(text)
}

// toggleBarView renders the 1-row option toggle bar: Aa (case) · W (word) · .*
// (regex). Each toggle uses ActiveToggle (cyan+bold) when ON else InactiveToggle
// (muted+faint) (P2-D06). The labels are exactly "Aa"/"W"/".*" (UI-SPEC).
func (b SearchBar) toggleBarView() string {
	cells := []string{
		b.toggleCell("Aa", b.caseSensitive),
		b.toggleCell("W", b.wholeWord),
		b.toggleCell(".*", b.regex),
	}
	// JoinHorizontal with a 1-col gap between toggles.
	return lipgloss.JoinHorizontal(
		lipgloss.Top,
		cells[0], " ", cells[1], " ", cells[2],
	)
}

// toggleCell styles a single toggle label by its on/off state (P2-D06). Color is
// taken ONLY from the injected styles (SC-5).
func (b SearchBar) toggleCell(label string, on bool) string {
	if on {
		return b.styles.ActiveToggle.Render(label)
	}
	return b.styles.InactiveToggle.Render(label)
}

// paneBorderThickness is the cells a rounded pane border adds on each axis (2:
// left+right / top+bottom). In Lip Gloss v2 a bordered style's .Width(W)/.Height(H)
// is the TOTAL box size (border-inclusive), so a pane handed an INNER content
// width/height must render at content + paneBorderThickness to occupy the full
// reserved column/row (FIX B). The app layer subtracts the border once when it
// computes the inner dims (computeLayout) — the panes must NOT subtract it again,
// or every pane renders 2 cells/rows short of its reserved space, leaving a ~2-cell
// gap between the results right border and the preview left border.
const paneBorderThickness = 2

// paneOuter converts an inner content extent (the value SetWidth/SetHeight stores)
// to the Lip Gloss v2 border-inclusive box extent: inner + the border. It floors at
// the border so a zero/negative inner never produces a malformed box.
func paneOuter(inner int) int {
	if inner < 0 {
		inner = 0
	}
	return inner + paneBorderThickness
}

// paneStyle picks the focused or blurred bordered style from the injected Styles
// (the border color is the sole PANE focus indicator — D-08).
func paneStyle(s theme.Styles, focused bool) lipgloss.Style {
	if focused {
		return s.FocusedPane
	}
	return s.BlurredPane
}
