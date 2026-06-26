package panes

import (
	"testing"
)

// Wave 6 RED tests for the D-21 per-folder scope selector. They construct via
// NewSearchBar and drive SetScopeFolders/CycleScope/NextSubFocus, asserting
// ScopePath()/ScopeLabel()/SubFocus(). scope=All (the default) passes no folder
// filter; scope=<folder> isolates the search to that one path.

// TestScopeDefaultAll: a fresh SearchBar reports ScopePath()=="" (the "All folders"
// sentinel) and ScopeLabel() renders "All folders".
func TestScopeDefaultAll(t *testing.T) {
	b := newTestSearchBar()
	if got := b.ScopePath(); got != "" {
		t.Fatalf("fresh ScopePath() = %q, want \"\" (All folders default, D-21)", got)
	}
	if got := b.ScopeLabel(); got != "All folders" {
		t.Fatalf("fresh ScopeLabel() = %q, want %q", got, "All folders")
	}
}

// TestScopeCycles: after SetScopeFolders, CycleScope() advances All → /a → /b → All
// (wrapping); ScopePath() returns "" for All, then the folder paths.
func TestScopeCycles(t *testing.T) {
	b := newTestSearchBar()
	b.SetScopeFolders([]string{"/a", "/b"})

	if got := b.ScopePath(); got != "" {
		t.Fatalf("after SetScopeFolders, default ScopePath() = %q, want \"\" (All)", got)
	}

	b.CycleScope()
	if got := b.ScopePath(); got != "/a" {
		t.Fatalf("CycleScope step 1: ScopePath() = %q, want /a", got)
	}
	b.CycleScope()
	if got := b.ScopePath(); got != "/b" {
		t.Fatalf("CycleScope step 2: ScopePath() = %q, want /b", got)
	}
	b.CycleScope()
	if got := b.ScopePath(); got != "" {
		t.Fatalf("CycleScope step 3 should wrap to All: ScopePath() = %q, want \"\"", got)
	}
}

// TestScopeReseedClamps: SetScopeFolders with a shorter/empty list re-clamps the
// selection so a stale index never points past the new list. An empty folder list
// collapses the selector to All-only.
func TestScopeReseedClamps(t *testing.T) {
	b := newTestSearchBar()
	b.SetScopeFolders([]string{"/a", "/b", "/c"})
	b.CycleScope() // /a
	b.CycleScope() // /b
	b.CycleScope() // /c
	if got := b.ScopePath(); got != "/c" {
		t.Fatalf("precondition: ScopePath() = %q, want /c", got)
	}

	// Reseed to a shorter list — the stale index (3, pointing at /c) must clamp.
	b.SetScopeFolders([]string{"/x"})
	if got := b.ScopePath(); got != "" {
		t.Fatalf("after shrinking the list, ScopePath() = %q, want \"\" (clamped to All)", got)
	}
	// The selector still has exactly All + /x.
	b.CycleScope()
	if got := b.ScopePath(); got != "/x" {
		t.Fatalf("after reseed, CycleScope should reach /x: ScopePath() = %q", got)
	}
	b.CycleScope()
	if got := b.ScopePath(); got != "" {
		t.Fatalf("after reseed, CycleScope should wrap to All: ScopePath() = %q", got)
	}

	// An empty list collapses the selector to All-only.
	b.SetScopeFolders(nil)
	if got := b.ScopePath(); got != "" {
		t.Fatalf("empty folder list must force ScopePath()==\"\": got %q", got)
	}
	b.CycleScope()
	if got := b.ScopePath(); got != "" {
		t.Fatalf("empty folder list: CycleScope must stay on All: ScopePath() = %q", got)
	}
}

// TestScopeIsSubFocusStop: SubFolderScope is present in renderOrder and the
// Next/Prev sub-focus cycle visits it; while it is the sub-focus, setSubFocus
// focuses NO textinput (mirrors SubToggleBar) so typed letters are not captured.
func TestScopeIsSubFocusStop(t *testing.T) {
	// SubFolderScope must be in the render traversal order.
	found := false
	for _, s := range renderOrder {
		if s == SubFolderScope {
			found = true
		}
	}
	if !found {
		t.Fatalf("SubFolderScope is not in renderOrder — it must be a real sub-focus stop (D-21)")
	}

	// The Next sub-focus cycle reaches SubFolderScope from some start.
	b := newTestSearchBar()
	b.setSubFocus(SubQuery)
	reached := false
	for i := 0; i < len(renderOrder); i++ {
		b.NextSubFocus()
		if b.SubFocus() == SubFolderScope {
			reached = true
			break
		}
	}
	if !reached {
		t.Fatalf("NextSubFocus never reached SubFolderScope (D-21)")
	}

	// While SubFolderScope is focused, NO textinput is focused (mirrors SubToggleBar).
	b.setSubFocus(SubFolderScope)
	if b.AnyTextInputFocusedForTest() {
		t.Fatalf("SubFolderScope must focus NO textinput (D-15: keys are literal nowhere here)")
	}
}
