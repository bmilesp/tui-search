package app

// Layout constants. These encode the UI-SPEC §"Spacing Scale" rules: each
// bordered pane consumes 2 columns and 2 rows (UI-SPEC border-accounting rule /
// RESEARCH Pitfall 5), the help bar reserves exactly 1 row (D-03/D-10), and the
// adjustable split is clamped to 20–60% in ±5% steps (D-02, RESEARCH Open Q2).
const (
	borderThickness = 2  // a bordered lipgloss.Style adds 2 cols + 2 rows
	helpBarHeight   = 1  // bottom help row (D-03)
	minLeftPct      = 20 // resize clamp floor (D-02)
	maxLeftPct      = 60 // resize clamp ceiling (D-02)
	defaultLeftPct  = 30 // 30/70 default split (D-02)
	splitStep       = 5  // ±5% resize increment (RESEARCH Open Q2)
	minWidth        = 60 // min-size guard width (UI-SPEC, RESEARCH Pitfall 5)
	minHeight       = 15 // min-size guard height
)

// layout is the pure result of splitting the terminal into the left column,
// the preview pane, and the bottom help row. Outer widths/heights include each
// pane's border; the *Inner* fields are the content dimensions with the border
// already subtracted (so callers feed them straight to SetWidth/SetHeight).
type layout struct {
	TooSmall bool // true below ~60x15 — the View renders the guard message instead of panes

	LeftWidth  int // outer width of the left column (search bar + results), border included
	RightWidth int // outer width of the preview pane, border included
	BodyHeight int // outer height of the body row (panes), border included
	HelpHeight int // reserved help-bar rows (always helpBarHeight when not too small)

	LeftInnerWidth  int // left column content width  (LeftWidth - border)
	RightInnerWidth int // preview content width      (RightWidth - border)
	BodyInnerHeight int // pane content height         (BodyHeight - border)
}

// clampLeftPct clamps a desired left-column percentage to the adjustable-split
// bounds (D-02). Exposed for the resize affordance in Update.
func clampLeftPct(pct int) int {
	if pct < minLeftPct {
		return minLeftPct
	}
	if pct > maxLeftPct {
		return maxLeftPct
	}
	return pct
}

// computeLayout splits a terminal of size w×h into the 3-pane layout at the
// given left-column percentage. It is PURE: no Bubble Tea, no global state, fully
// table-testable (RESEARCH Validation, TestLayoutSplit).
//
// The 30/70 default (D-02) comes from leftPct=30; leftPct is clamped to 20–60%.
// Border thickness is subtracted from each pane's inner dimensions (Pitfall 5)
// and one row is reserved for the help bar (D-03). Below ~60×15 the min-size
// guard fires (TooSmall=true) and the View shows the "terminal too small" message
// instead of the panes (UI-SPEC, RESEARCH Pitfall 5).
func computeLayout(w, h, leftPct int) layout {
	if w < minWidth || h < minHeight {
		return layout{TooSmall: true}
	}

	leftPct = clampLeftPct(leftPct)

	bodyHeight := h - helpBarHeight
	leftWidth := w * leftPct / 100
	rightWidth := w - leftWidth

	return layout{
		TooSmall:        false,
		LeftWidth:       leftWidth,
		RightWidth:      rightWidth,
		BodyHeight:      bodyHeight,
		HelpHeight:      helpBarHeight,
		LeftInnerWidth:  leftWidth - borderThickness,
		RightInnerWidth: rightWidth - borderThickness,
		BodyInnerHeight: bodyHeight - borderThickness,
	}
}
