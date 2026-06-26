package panes

import (
	"reflect"
	"testing"

	"tui-search/internal/theme"
)

// Wave 3 RED tests for the search-bar sub-focus FSM, the option toggle bar, and
// the glob/toggle getters (plan 02-03 Task 1). They cover Includes()/Excludes()
// whitespace-splitting (SRCH-08/09), the wrapping subFocus Next/Prev cycle
// (P2-D15), and the three Toggle* flips + getters (SRCH-03/04/05). They mirror
// results_layout_test.go's table-test discipline.

func newTestSearchBar() SearchBar {
	s := theme.NewStyles(theme.Miami1984())
	b := NewSearchBar(s)
	b.SetWidth(80)
	b.SetHeight(8)
	return b
}

// setField sets a textinput field value by sub-focusing it and assigning. We use
// the exported value-setters indirectly via the typed inputs through SetInclude/
// SetExclude/SetQuery test helpers defined on SearchBar for testability.
func TestIncludesExcludesSplit(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"empty", "", nil},
		{"single", "*.go", []string{"*.go"}},
		{"two", "*.go src/", []string{"*.go", "src/"}},
		{"multiple spaces", "*.go    src/   *.md", []string{"*.go", "src/", "*.md"}},
		{"leading/trailing spaces", "   *.go src/  ", []string{"*.go", "src/"}},
		{"only spaces", "    ", nil},
	}
	for _, tc := range cases {
		t.Run("include/"+tc.name, func(t *testing.T) {
			b := newTestSearchBar()
			b.SetInclude(tc.in)
			got := b.Includes()
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Includes(%q) = %#v, want %#v", tc.in, got, tc.want)
			}
		})
		t.Run("exclude/"+tc.name, func(t *testing.T) {
			b := newTestSearchBar()
			b.SetExclude(tc.in)
			got := b.Excludes()
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Excludes(%q) = %#v, want %#v", tc.in, got, tc.want)
			}
		})
	}
}

// TestQueryTrim verifies Query() trims surrounding whitespace.
func TestQueryTrim(t *testing.T) {
	b := newTestSearchBar()
	b.SetQuery("  foo bar  ")
	if got := b.Query(); got != "foo bar" {
		t.Fatalf("Query() = %q, want %q", got, "foo bar")
	}
}

// TestSubFocusWrap verifies NextSubFocus/PrevSubFocus cycle through the four
// positions query→include→exclude→toggleBar and wrap (P2-D15).
func TestSubFocusWrap(t *testing.T) {
	b := newTestSearchBar()

	// Default sub-focus is the query field.
	if got := b.SubFocus(); got != SubQuery {
		t.Fatalf("default SubFocus() = %v, want SubQuery", got)
	}

	wantForward := []SubFocusPos{SubInclude, SubExclude, SubToggleBar, SubQuery}
	for i, want := range wantForward {
		b.NextSubFocus()
		if got := b.SubFocus(); got != want {
			t.Fatalf("after %d NextSubFocus: got %v, want %v", i+1, got, want)
		}
	}

	wantBackward := []SubFocusPos{SubToggleBar, SubExclude, SubInclude, SubQuery}
	for i, want := range wantBackward {
		b.PrevSubFocus()
		if got := b.SubFocus(); got != want {
			t.Fatalf("after %d PrevSubFocus: got %v, want %v", i+1, got, want)
		}
	}
}

// TestSubFocusFocusesActiveInput verifies entering a field focuses its textinput
// and blurs the others.
func TestSubFocusFocusesActiveInput(t *testing.T) {
	b := newTestSearchBar()

	// query is focused by default.
	if !b.query.Focused() {
		t.Fatalf("query should be focused at default sub-focus")
	}
	b.NextSubFocus() // → include
	if b.query.Focused() {
		t.Fatalf("query should be blurred after moving to include")
	}
	if !b.include.Focused() {
		t.Fatalf("include should be focused after NextSubFocus")
	}
	b.NextSubFocus() // → exclude
	if !b.exclude.Focused() {
		t.Fatalf("exclude should be focused after second NextSubFocus")
	}
	b.NextSubFocus() // → toggleBar: no textinput focused
	if b.query.Focused() || b.include.Focused() || b.exclude.Focused() {
		t.Fatalf("no textinput should be focused on the toggle bar")
	}
}

// TestToggleFlips verifies ToggleCase/ToggleWord/ToggleRegex flip their bools and
// the getters report the state (SRCH-03/04/05).
func TestToggleFlips(t *testing.T) {
	b := newTestSearchBar()

	// All toggles start OFF.
	if b.CaseSensitive() || b.WholeWord() || b.Regex() {
		t.Fatalf("toggles should default OFF; got case=%v word=%v regex=%v",
			b.CaseSensitive(), b.WholeWord(), b.Regex())
	}

	b.ToggleCase()
	if !b.CaseSensitive() {
		t.Fatalf("ToggleCase should turn case ON")
	}
	b.ToggleCase()
	if b.CaseSensitive() {
		t.Fatalf("second ToggleCase should turn case OFF")
	}

	b.ToggleWord()
	if !b.WholeWord() {
		t.Fatalf("ToggleWord should turn word ON")
	}

	b.ToggleRegex()
	if !b.Regex() {
		t.Fatalf("ToggleRegex should turn regex ON")
	}
}

// TestToggleBarNavAndFlip verifies that when the toggle bar is sub-focused, the
// activeToggle index moves with MoveToggleLeft/Right (clamped) and FlipFocusedToggle
// flips the focused toggle.
func TestToggleBarNavAndFlip(t *testing.T) {
	b := newTestSearchBar()
	// Move to the toggle bar.
	b.NextSubFocus()
	b.NextSubFocus()
	b.NextSubFocus()
	if b.SubFocus() != SubToggleBar {
		t.Fatalf("expected toggle bar sub-focus")
	}

	// Default focused toggle is index 0 (case). Flip it.
	b.FlipFocusedToggle()
	if !b.CaseSensitive() {
		t.Fatalf("FlipFocusedToggle at index 0 should flip case ON")
	}

	// Move right to word (index 1) and flip.
	b.MoveToggleRight()
	b.FlipFocusedToggle()
	if !b.WholeWord() {
		t.Fatalf("FlipFocusedToggle at index 1 should flip word ON")
	}

	// Move right to regex (index 2) and flip.
	b.MoveToggleRight()
	b.FlipFocusedToggle()
	if !b.Regex() {
		t.Fatalf("FlipFocusedToggle at index 2 should flip regex ON")
	}

	// Clamp at the right edge: another right keeps index at 2 → flipping regex OFF.
	b.MoveToggleRight()
	b.FlipFocusedToggle()
	if b.Regex() {
		t.Fatalf("MoveToggleRight should clamp at the last toggle (regex)")
	}

	// Move all the way left: clamp at index 0 (case).
	b.MoveToggleLeft()
	b.MoveToggleLeft()
	b.MoveToggleLeft()
	b.FlipFocusedToggle()
	if b.CaseSensitive() {
		t.Fatalf("MoveToggleLeft should clamp at the first toggle (case)")
	}
}

// TestToggleBarRendersLabels verifies the rendered view contains the toggle
// labels Aa / W / .* (UI-SPEC §Copywriting).
func TestToggleBarRendersLabels(t *testing.T) {
	b := newTestSearchBar()
	out := b.View(true)
	for _, lbl := range []string{"Aa", "W", ".*"} {
		if !containsStr(out, lbl) {
			t.Fatalf("View should render toggle label %q; got:\n%s", lbl, out)
		}
	}
}

// TestReplaceClosedByDefault verifies a fresh SearchBar has the replace field
// closed: ReplaceOpen() is false and the View renders no replace row (D-01).
func TestReplaceClosedByDefault(t *testing.T) {
	b := newTestSearchBar()
	if b.ReplaceOpen() {
		t.Fatalf("fresh SearchBar should have replace closed")
	}
	out := b.View(true)
	if containsStr(out, "replace:") {
		t.Fatalf("closed replace should not render the replace prompt; got:\n%s", out)
	}
}

// TestToggleReplaceOpensAndJoinsFSM verifies ToggleReplace flips ReplaceOpen and,
// when open, SubReplace becomes reachable via the sub-focus cycle; when closed it
// is skipped (D-01).
func TestToggleReplaceOpensAndJoinsFSM(t *testing.T) {
	b := newTestSearchBar()

	// Closed: cycling never reaches SubReplace.
	for i := 0; i < int(subFocusCount)+1; i++ {
		b.NextSubFocus()
		if b.SubFocus() == SubReplace {
			t.Fatalf("SubReplace must be unreachable while replace is closed")
		}
	}

	// Open: ToggleReplace turns it on and the field renders.
	b.ToggleReplace()
	if !b.ReplaceOpen() {
		t.Fatalf("ToggleReplace should open the replace field")
	}
	out := b.View(true)
	// The redundant "replace:" left-prompt was removed; the "Replace" label above
	// the field is now the identifier that the replace row renders when open.
	if !containsStr(out, "Replace") {
		t.Fatalf("open replace should render the Replace label; got:\n%s", out)
	}

	// Cycling from query forward must now visit SubReplace within one full lap.
	b.setSubFocus(SubQuery)
	reached := false
	for i := 0; i < int(subFocusCount)+1; i++ {
		b.NextSubFocus()
		if b.SubFocus() == SubReplace {
			reached = true
			break
		}
	}
	if !reached {
		t.Fatalf("SubReplace must be reachable via NextSubFocus while replace is open")
	}
}

// TestReplacementNotTrimmed verifies Replacement() returns the field value WITHOUT
// trimming — leading/trailing whitespace in a replacement is significant.
func TestReplacementNotTrimmed(t *testing.T) {
	b := newTestSearchBar()
	b.ToggleReplace()
	b.SetReplacement("  spaced  ")
	if got := b.Replacement(); got != "  spaced  " {
		t.Fatalf("Replacement() = %q, want %q (no trim)", got, "  spaced  ")
	}
}

// TestToggleReplaceCloseResetsSubFocus verifies closing the replace field while it
// is sub-focused moves the sub-focus back to SubQuery so the FSM never points at a
// hidden field.
func TestToggleReplaceCloseResetsSubFocus(t *testing.T) {
	b := newTestSearchBar()
	b.ToggleReplace()
	b.setSubFocus(SubReplace)
	b.ToggleReplace() // close
	if b.ReplaceOpen() {
		t.Fatalf("second ToggleReplace should close the replace field")
	}
	if b.SubFocus() != SubQuery {
		t.Fatalf("closing replace while sub-focused should reset sub-focus to SubQuery; got %v", b.SubFocus())
	}
}

func containsStr(haystack, needle string) bool {
	return len(needle) == 0 || (len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
