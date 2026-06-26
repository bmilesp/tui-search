package panes

import (
	"testing"
)

// TestSubFocusOrderReplacePermanent asserts the sub-focus cycle follows the ACTUAL
// rendered top-to-bottom order (FIX C) with the PERMANENT replace row (D-01 amended)
// and the D-21 scope selector: the View always stacks Query → Replace → Include →
// Exclude → toggleBar → folderScope, so down-arrow (NextSubFocus) advances forward
// through exactly that order and wraps, and up-arrow (PrevSubFocus) reverses it. The
// FSM must never jump from Replace back UP to Query.
func TestSubFocusOrderReplacePermanent(t *testing.T) {
	b := newTestSearchBar()
	b.setSubFocus(SubQuery)

	// Down-arrow forward sequence, rendered top-to-bottom, wrapping back to Query.
	wantForward := []SubFocusPos{SubReplace, SubInclude, SubExclude, SubToggleBar, SubFolderScope, SubQuery}
	for i, want := range wantForward {
		b.NextSubFocus()
		if got := b.SubFocus(); got != want {
			t.Fatalf("NextSubFocus step %d: got %v, want %v (must match rendered order)", i+1, got, want)
		}
	}

	// Up-arrow reverses the same order from Query.
	wantBackward := []SubFocusPos{SubFolderScope, SubToggleBar, SubExclude, SubInclude, SubReplace, SubQuery}
	for i, want := range wantBackward {
		b.PrevSubFocus()
		if got := b.SubFocus(); got != want {
			t.Fatalf("PrevSubFocus step %d: got %v, want %v", i+1, got, want)
		}
	}
}
