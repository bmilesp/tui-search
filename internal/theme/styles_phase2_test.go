package theme

import "testing"

// Wave 1 RED tests for the Phase 2 visual roles (P2-D02/D05/D06/D07/D08/D12/D15).
// They assert the new Styles fields exist and derive from existing Theme accents
// (SC-5: no new colors). FAIL until NewStyles populates them.

func TestPhase2StyleRoles(t *testing.T) {
	tm := Miami1984()
	s := NewStyles(tm)

	t.Run("MatchHighlight uses AccentLavender, bold + underline (P2-D05)", func(t *testing.T) {
		if !sameColor(s.MatchHighlight.GetForeground(), tm.AccentLavender) {
			t.Fatalf("MatchHighlight fg must be AccentLavender")
		}
		if !s.MatchHighlight.GetBold() {
			t.Fatalf("MatchHighlight must be bold (P2-D05)")
		}
		if !s.MatchHighlight.GetUnderline() {
			t.Fatalf("MatchHighlight must be underlined (P2-D05)")
		}
	})

	t.Run("SelectedRow uses AccentLavender fg, no background (P2-D07)", func(t *testing.T) {
		if !sameColor(s.SelectedRow.GetForeground(), tm.AccentLavender) {
			t.Fatalf("SelectedRow fg must be AccentLavender (P2-D07)")
		}
	})

	t.Run("ActiveToggle uses AccentCyan + bold (P2-D06)", func(t *testing.T) {
		if !sameColor(s.ActiveToggle.GetForeground(), tm.AccentCyan) {
			t.Fatalf("ActiveToggle fg must be AccentCyan (P2-D06)")
		}
		if !s.ActiveToggle.GetBold() {
			t.Fatalf("ActiveToggle must be bold (P2-D06)")
		}
	})

	t.Run("InactiveToggle uses BorderMuted + faint (P2-D06)", func(t *testing.T) {
		if !sameColor(s.InactiveToggle.GetForeground(), tm.BorderMuted) {
			t.Fatalf("InactiveToggle fg must be BorderMuted (P2-D06)")
		}
		if !s.InactiveToggle.GetFaint() {
			t.Fatalf("InactiveToggle must be faint (P2-D06)")
		}
	})

	t.Run("Banner uses BorderMuted + faint (P2-D12)", func(t *testing.T) {
		if !sameColor(s.Banner.GetForeground(), tm.BorderMuted) {
			t.Fatalf("Banner fg must be BorderMuted (P2-D12)")
		}
		if !s.Banner.GetFaint() {
			t.Fatalf("Banner must be faint (P2-D12)")
		}
	})

	t.Run("Spinner uses AccentCyan (P2-D08)", func(t *testing.T) {
		if !sameColor(s.Spinner.GetForeground(), tm.AccentCyan) {
			t.Fatalf("Spinner fg must be AccentCyan (P2-D08)")
		}
	})

	t.Run("CountHeader uses FgText (P2-D02)", func(t *testing.T) {
		if !sameColor(s.CountHeader.GetForeground(), tm.FgText) {
			t.Fatalf("CountHeader fg must be FgText (P2-D02)")
		}
	})

	t.Run("FieldLabelActive uses AccentLavender + bold (P2-D15)", func(t *testing.T) {
		if !sameColor(s.FieldLabelActive.GetForeground(), tm.AccentLavender) {
			t.Fatalf("FieldLabelActive fg must be AccentLavender (P2-D15)")
		}
		if !s.FieldLabelActive.GetBold() {
			t.Fatalf("FieldLabelActive must be bold (P2-D15)")
		}
	})
}
