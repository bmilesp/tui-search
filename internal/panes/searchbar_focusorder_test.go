package panes

import (
	"testing"
)

// TestSubFocusOrderReplaceOpen asserts the sub-focus cycle follows the ACTUAL
// rendered top-to-bottom order when the replace row is open (FIX C): the View
// stacks Query → Replace → Include → Exclude → toggleBar, so down-arrow
// (NextSubFocus) must advance forward through exactly that order and wrap, and
// up-arrow (PrevSubFocus) must reverse it. Previously the FSM jumped from Replace
// back UP to Query (replace was traversed last, not in its rendered position).
func TestSubFocusOrderReplaceOpen(t *testing.T) {
	b := newTestSearchBar()
	b.ToggleReplace() // open the replace row → it joins the cycle in its rendered slot
	if !b.ReplaceOpen() {
		t.Fatalf("replace must be open for this test")
	}
	b.setSubFocus(SubQuery)

	// Down-arrow forward sequence, rendered top-to-bottom, wrapping back to Query.
	wantForward := []SubFocusPos{SubReplace, SubInclude, SubExclude, SubToggleBar, SubQuery}
	for i, want := range wantForward {
		b.NextSubFocus()
		if got := b.SubFocus(); got != want {
			t.Fatalf("replace-open NextSubFocus step %d: got %v, want %v (must match rendered order)", i+1, got, want)
		}
	}

	// Up-arrow reverses the same order from Query.
	wantBackward := []SubFocusPos{SubToggleBar, SubExclude, SubInclude, SubReplace, SubQuery}
	for i, want := range wantBackward {
		b.PrevSubFocus()
		if got := b.SubFocus(); got != want {
			t.Fatalf("replace-open PrevSubFocus step %d: got %v, want %v", i+1, got, want)
		}
	}
}

// TestSubFocusOrderReplaceClosed asserts that with the replace row closed it is
// skipped entirely from the cycle and the order is the rendered Query → Include →
// Exclude → toggleBar (FIX C — closed-state parity).
func TestSubFocusOrderReplaceClosed(t *testing.T) {
	b := newTestSearchBar()
	if b.ReplaceOpen() {
		t.Fatalf("replace must start closed")
	}
	b.setSubFocus(SubQuery)

	wantForward := []SubFocusPos{SubInclude, SubExclude, SubToggleBar, SubQuery}
	for i, want := range wantForward {
		b.NextSubFocus()
		if got := b.SubFocus(); got == SubReplace {
			t.Fatalf("replace-closed cycle must skip SubReplace; landed on it at step %d", i+1)
		}
		if got := b.SubFocus(); got != want {
			t.Fatalf("replace-closed NextSubFocus step %d: got %v, want %v", i+1, got, want)
		}
	}

	wantBackward := []SubFocusPos{SubToggleBar, SubExclude, SubInclude, SubQuery}
	for i, want := range wantBackward {
		b.PrevSubFocus()
		if got := b.SubFocus(); got == SubReplace {
			t.Fatalf("replace-closed reverse cycle must skip SubReplace; landed on it at step %d", i+1)
		}
		if got := b.SubFocus(); got != want {
			t.Fatalf("replace-closed PrevSubFocus step %d: got %v, want %v", i+1, got, want)
		}
	}
}
