package panes

import (
	"testing"
)

// Wave 10 RED tests for the D-21 AMENDED per-folder scope selector: there is NO
// "All folders" entry — the scope is ALWAYS exactly one workspace folder. They
// construct via NewSearchBar and drive SetScopeFolders/CycleScope/SetRememberedScope,
// asserting ScopePath()/ScopeLabel()/RememberedScope(). ScopePath() is "" ONLY for an
// empty workspace (no folder to scope); CycleScope walks only among the real folders.

// TestScopeFirstFolderDefault: with two folders and no remembered value, the scope
// defaults to the FIRST folder (NOT "All folders") — ScopePath()=="/a", label=="a".
func TestScopeFirstFolderDefault(t *testing.T) {
	b := newTestSearchBar()
	b.SetScopeFolders([]string{"/a", "/b"})

	if got := b.ScopePath(); got != "/a" {
		t.Fatalf("default ScopePath() = %q, want /a (first folder, D-21 amended — no All)", got)
	}
	if got := b.ScopeLabel(); got != "a" {
		t.Fatalf("default ScopeLabel() = %q, want %q (base name, no \"All folders\")", got, "a")
	}
}

// TestScopeCyclesWithinFolders: with three folders, CycleScope walks /a → /b → /c → /a
// (wraps over len(folders)); no cycle position ever yields ScopePath()=="".
func TestScopeCyclesWithinFolders(t *testing.T) {
	b := newTestSearchBar()
	b.SetScopeFolders([]string{"/a", "/b", "/c"})

	want := []string{"/b", "/c", "/a"} // starting at /a, three cycles wrap back
	for i, w := range want {
		b.CycleScope()
		got := b.ScopePath()
		if got == "" {
			t.Fatalf("cycle %d: ScopePath() is \"\" — there must be NO All-folders state (D-21)", i+1)
		}
		if got != w {
			t.Fatalf("cycle %d: ScopePath() = %q, want %q (wraps among real folders only)", i+1, got, w)
		}
	}
}

// TestScopeReclampsOnRemove: select /c (index 2), then reseed to a shorter list — the
// stale index must re-point to a valid in-range folder, never "" and never a dangling
// /c. An empty workspace leaves ScopePath()=="" (the ONLY "" case) without panicking.
func TestScopeReclampsOnRemove(t *testing.T) {
	b := newTestSearchBar()
	b.SetScopeFolders([]string{"/a", "/b", "/c"})
	b.CycleScope() // /b
	b.CycleScope() // /c
	if got := b.ScopePath(); got != "/c" {
		t.Fatalf("precondition: ScopePath() = %q, want /c", got)
	}

	// Remove /c (the selected folder): the index must re-clamp into [0, len-1].
	b.SetScopeFolders([]string{"/a", "/b"})
	got := b.ScopePath()
	if got == "" {
		t.Fatalf("after removing the selected folder, ScopePath() must NOT be \"\" while folders remain")
	}
	if got != "/a" && got != "/b" {
		t.Fatalf("after reclamp, ScopePath() = %q, want a valid in-range folder (/a or /b), never dangling /c", got)
	}

	// Empty workspace: the ONLY "" case — and it must not panic.
	b.SetScopeFolders([]string{})
	if got := b.ScopePath(); got != "" {
		t.Fatalf("empty workspace must yield ScopePath()==\"\" (no folder to scope): got %q", got)
	}
	b.CycleScope() // must not panic on an empty list
	if got := b.ScopePath(); got != "" {
		t.Fatalf("empty workspace: CycleScope must keep ScopePath()==\"\": got %q", got)
	}
}

// TestRememberedScopeRoundTrips: CycleScope to /b → RememberedScope()=="/b"; then
// SetRememberedScope("/b") on a fresh bar holding those folders re-selects /b (the
// persistence restore seam).
func TestRememberedScopeRoundTrips(t *testing.T) {
	b := newTestSearchBar()
	b.SetScopeFolders([]string{"/a", "/b"})
	b.CycleScope() // → /b
	if got := b.RememberedScope(); got != "/b" {
		t.Fatalf("RememberedScope() = %q, want /b (the currently-selected folder)", got)
	}

	// A fresh bar already holding the same folders restores /b from the remembered path.
	fresh := newTestSearchBar()
	fresh.SetScopeFolders([]string{"/a", "/b"})
	fresh.SetRememberedScope("/b")
	if got := fresh.ScopePath(); got != "/b" {
		t.Fatalf("SetRememberedScope(\"/b\") must re-select /b: ScopePath() = %q", got)
	}

	// An unknown / empty remembered value leaves the default (first folder) standing.
	def := newTestSearchBar()
	def.SetScopeFolders([]string{"/a", "/b"})
	def.SetRememberedScope("")
	if got := def.ScopePath(); got != "/a" {
		t.Fatalf("empty remembered value must leave the first-folder default: ScopePath() = %q, want /a", got)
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
