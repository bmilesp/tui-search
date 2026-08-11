package theme

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// Styles holds the concrete lipgloss.Style values built from a Theme. Panes
// consume these injected values and never reference raw hex (SC-5). Focused vs
// blurred panes differ ONLY in border color (D-08/D-09 — no content dimming).
type Styles struct {
	theme       Theme
	Base        lipgloss.Style
	FocusedPane lipgloss.Style
	BlurredPane lipgloss.Style
	HelpBar     lipgloss.Style

	// Phase 2 (search-core) visual roles. Each derives from an existing Theme
	// accent — no new colors (SC-5) — so panes/highlight consume injected styles
	// only and TestNoRawHexInPanes stays green.
	MatchHighlight   lipgloss.Style // matched span: lavender + bold + underline (P2-D05)
	SelectedRow      lipgloss.Style // selected result row: lavender fg, no bg (P2-D07)
	ActiveToggle     lipgloss.Style // active search toggle: cyan + bold (P2-D06)
	InactiveToggle   lipgloss.Style // inactive search toggle: muted + faint (P2-D06)
	Banner           lipgloss.Style // truncation/empty banner: muted + faint (P2-D12)
	Spinner          lipgloss.Style // streaming spinner: cyan (P2-D08)
	CountHeader      lipgloss.Style // result count header: FgText; counts bold at render (P2-D02)
	FieldLabelActive lipgloss.Style // sub-focused search field label: bold lavender (P2-D15)

	// Phase 3 (preview-pane) visual roles. All derive from existing Theme accents
	// (no new palette hex — SC-5) so panes consume injected styles only and
	// TestNoRawHexInPanes stays green.
	Gutter          lipgloss.Style // normal line-number column: BorderMuted fg, faint (D-07)
	GutterMatchLine lipgloss.Style // matched line's number + ▸ marker: AccentLavender, bold (D-07)
	MatchVisible    lipgloss.Style // dim match-block background under every visible match (D-04)
	MatchActive     lipgloss.Style // bright match-block background under the opened match (D-04)

	// Phase 4 (workspace-persistence) modal roles. Each derives from an existing
	// Theme accent (no new palette hex — SC-5) so the folders modal consumes
	// injected styles only and TestNoRawHexInPanes stays green.
	Modal      lipgloss.Style // folders modal frame: AccentLavender rounded border + interior padding (D-08/D-09)
	Missing    lipgloss.Style // " (missing)" suffix on a missing folder row: AccentCyan + bold (D-08/D-09)
	ModalError lipgloss.Style // inline add-folder error under the input: AccentCyan + bold (D-08/D-09)

	// Phase 5 (replace-engine) diff roles. DiffOldSpan/DiffNewSpan derive from the
	// new DiffOld/DiffNew anchors (the only new raw hex, in theme.go — SC-5);
	// DiffExcluded reuses the existing BorderMuted anchor (NO new hex) for the D-09
	// excluded-match treatment that Plan 05-03 consumes. Panes consume these injected
	// styles only, never the raw anchors.
	DiffOldSpan  lipgloss.Style // found/removed span in the inline diff: DiffOld fg (D-07)
	DiffNewSpan  lipgloss.Style // replacement/added span in the inline diff: DiffNew fg (D-07)
	DiffExcluded lipgloss.Style // excluded match/file: BorderMuted fg + strikethrough + faint (D-09)

	// FileHeader is the lighter-backgrounded file path/name header row (D-19): it
	// separates file groups from their per-line rows by painting the header on a
	// muted surface tone lighter than the charcoal row background. It reuses the
	// existing BorderMuted anchor as a BACKGROUND (NO new raw hex — SC-5).
	// FileHeaderSelected is the same surface with the lavender accent foreground so a
	// focused/selected header still reads while keeping the D-19 band.
	FileHeader         lipgloss.Style
	FileHeaderSelected lipgloss.Style

	// Phase 5.1 (file-explorer) tree row roles. Each derives from an EXISTING Theme
	// anchor (no new palette hex — SC-5) so the explorer pane consumes injected
	// styles only and TestNoRawHexInPanes stays green. TreeDir = AccentCyan bold
	// (folders read as the tree's structural spine); TreeFile = FgText (plain file
	// names); TreeSelected = AccentLavender (the app-wide selection signal, matching
	// SelectedRow/focused-border convention). The pane reuses Spinner (in-flight dir
	// read), Banner (empty/missing status), and Missing (permission/error) — no new
	// fields for those.
	TreeDir      lipgloss.Style // dir label: AccentCyan bold
	TreeFile     lipgloss.Style // file label: FgText
	TreeSelected lipgloss.Style // cursored tree row: AccentLavender fg

	// SelectionBlock is the mouse text-selection background in the preview pane:
	// BACKGROUND-ONLY (no fg/weight), mirroring MatchVisible/MatchActive, so the
	// SGR painter keeps the Chroma token foreground under the block. It reuses the
	// existing BorderMuted anchor as a background (NO new raw hex — SC-5), the same
	// surface treatment FileHeader established, so selected text reads as a muted
	// gray-purple band distinct from the blue-toned match blocks.
	SelectionBlock lipgloss.Style
}

// Theme returns the palette these Styles were derived from, so consumers that
// need a raw Theme (e.g. building a Chroma style from theme colors) can obtain it
// from the already-injected Styles without re-plumbing the Theme separately.
func (s Styles) Theme() Theme { return s.theme }

// NewStyles builds the per-pane Styles from a Theme. This is the single place
// (alongside theme.go) where palette colors are turned into concrete
// lipgloss.Style values; panes consume the result and never reference raw hex
// (SC-5).
//
// Base sets the body Foreground (FgText) on the BgCharcoal Background. The
// focused and blurred pane styles are both derived from one rounded-bordered
// base and differ ONLY in BorderForeground — focused gets AccentLavender, blurred
// gets BorderMuted (D-08) — with no foreground/background/dim difference
// (D-09, no content dimming). HelpBar is the Base style; its signature sunset
// gradient is applied per-rune at render time via GradientHelpBar (D-07/D-10).
func NewStyles(t Theme) Styles {
	// Base is foreground-only (no filled background) so EVERY pane renders on the
	// bare terminal background — the app adopts the terminal theme's bg instead of
	// painting its own charcoal surface, and the layout reads uniform.
	base := lipgloss.NewStyle().Foreground(t.FgText)
	// One bordered base so focused/blurred can only diverge on border color (D-09).
	pane := base.Border(lipgloss.RoundedBorder())
	return Styles{
		theme:       t,
		Base:        base,
		FocusedPane: pane.BorderForeground(t.AccentLavender), // bright accent (D-08)
		BlurredPane: pane.BorderForeground(t.BorderMuted),    // muted gray-purple (D-08)
		HelpBar:     base,                                    // gradient applied at render (D-10)

		// Phase 2 roles — one accent → one style, no new colors (SC-5).
		MatchHighlight:   base.Foreground(t.AccentLavender).Bold(true).Underline(true), // P2-D05
		SelectedRow:      base.Foreground(t.AccentLavender),                            // P2-D07 (no bg)
		ActiveToggle:     base.Foreground(t.AccentCyan).Bold(true),                     // P2-D06
		InactiveToggle:   base.Foreground(t.BorderMuted).Faint(true),                   // P2-D06
		Banner:           base.Foreground(t.BorderMuted).Faint(true),                   // P2-D12
		Spinner:          base.Foreground(t.AccentCyan),                                // P2-D08
		CountHeader:      base.Foreground(t.FgText),                                    // P2-D02
		FieldLabelActive: base.Foreground(t.AccentLavender).Bold(true),                 // P2-D15

		// Phase 3 roles — one Theme field → one style, no new colors in styles.go
		// (SC-5; the match-bg anchors live in theme.go). MatchVisible/MatchActive are
		// BACKGROUND-ONLY (no fg/weight/underline) so the SGR painter (03-02) can keep
		// the Chroma token foreground under the block (D-03). MatchActive's background
		// is the brighter anchor so the opened match reads stronger (D-04). Gutter
		// roles per D-07.
		Gutter:          base.Foreground(t.BorderMuted).Faint(true),   // D-07 normal gutter
		GutterMatchLine: base.Foreground(t.AccentLavender).Bold(true), // D-07 matched-line marker
		MatchVisible:    base.Background(t.MatchBgDim),                // D-04 dim match block (bg only)
		MatchActive:     base.Background(t.MatchBgActive),             // D-04 bright match block (bg only)
		SelectionBlock:  base.Background(t.BorderMuted),               // mouse selection block (bg only, no new hex)

		// Phase 4 modal roles — one Theme accent → one style, no new colors (SC-5).
		// The 2/1-cell interior padding from the UI-SPEC lives here (a theme.Styles
		// style), never as a literal in the pane.
		Modal: pane.BorderForeground(t.AccentLavender).
			PaddingLeft(2).PaddingRight(2).PaddingTop(1).PaddingBottom(1), // D-08/D-09 active-surface modal frame
		Missing:    base.Foreground(t.AccentCyan).Bold(true), // D-08/D-09 " (missing)" warning suffix
		ModalError: base.Foreground(t.AccentCyan).Bold(true), // D-08/D-09 inline add error

		// Phase 5 diff roles — one Theme field → one style, mirroring
		// MatchVisible/MatchActive. DiffOldSpan/DiffNewSpan are FOREGROUND tints (not
		// bold — old/new are distinguished by color, never weight, per UI-SPEC
		// §Typography) so they stay legible on BgCharcoal and over a BorderMuted-faint
		// context line (D-07). DiffExcluded reuses the existing BorderMuted anchor with
		// strikethrough + faint for the D-09 excluded treatment Plan 05-03 consumes —
		// NO new raw hex; excluded reuses the muted context color (SC-5).
		DiffOldSpan:  base.Foreground(t.DiffOld),                                     // D-07 removed span (rose fg)
		DiffNewSpan:  base.Foreground(t.DiffNew),                                     // D-07 added span (mint fg)
		DiffExcluded: base.Foreground(t.BorderMuted).Strikethrough(true).Faint(true), // D-09 excluded match/file

		// D-19 file-group header surface: the FgText foreground on a BorderMuted
		// BACKGROUND (lighter than the BgCharcoal row bg) so file headers read as a
		// distinct band above their per-line rows. Bold reinforces the grouping. No
		// new raw hex — reuses the existing BorderMuted anchor (SC-5). The selected
		// variant swaps in the lavender accent foreground over the same surface.
		FileHeader:         lipgloss.NewStyle().Foreground(t.FgText).Background(t.BorderMuted).Bold(true),
		FileHeaderSelected: lipgloss.NewStyle().Foreground(t.AccentLavender).Background(t.BorderMuted).Bold(true),

		// Phase 5.1 tree roles — one anchor → one style, no new colors (SC-5).
		TreeDir:      base.Foreground(t.AccentCyan).Bold(true), // dir label (structural spine)
		TreeFile:     base.Foreground(t.FgText),                // file label
		TreeSelected: base.Foreground(t.AccentLavender),        // cursored row (selection signal)
	}
}

// GradientHelpBar renders text with the signature Miami-1984 sunset gradient —
// a per-rune pink→purple→cyan ramp (D-07). It is the ONLY place the gradient
// appears: ambient branding on the bottom help bar, deliberately decoupled from
// focus (which is shown by border color per D-08). It is NOT a pane or focus
// style (D-10).
//
// width is the cell budget for the ramp (typically the help-bar width). The ramp
// is computed once with lipgloss.Blend1D over the three sunset stops and each
// rune of text is painted with its corresponding stop's Foreground color. When
// text is longer than the ramp, trailing runes hold the final (cyan) stop. A
// non-positive width (or empty text) returns text unchanged so callers never
// crash on a zero-size layout (e.g. the minimum-size guard).
func (s Styles) GradientHelpBar(text string, width int) string {
	runes := []rune(text)
	if width < 1 || len(runes) == 0 {
		return text
	}

	stops := lipgloss.Blend1D(width, s.theme.SunsetPink, s.theme.SunsetPurple, s.theme.SunsetCyan)
	if len(stops) == 0 {
		return text
	}

	var b strings.Builder
	for i, r := range runes {
		idx := i
		if idx > len(stops)-1 {
			idx = len(stops) - 1
		}
		b.WriteString(lipgloss.NewStyle().Foreground(stops[idx]).Render(string(r)))
	}
	return b.String()
}
