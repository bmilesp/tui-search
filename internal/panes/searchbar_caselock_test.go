package panes

import (
	"testing"

	"tui-search/internal/theme"
)

// TestCaseLockedGatesRender (D-32): while CaseLocked() is true the case ("Aa") cell
// renders as locked/auto case-sensitive regardless of the user toggle. Toggling case
// off while locked must not change the locked render — the locked view differs from
// the unlocked OFF render.
func TestCaseLockedGatesRender(t *testing.T) {
	mk := func() SearchBar { return NewSearchBar(theme.NewStyles(theme.Miami1984())) }

	// Unlocked, case OFF — the baseline render.
	unlocked := mk()
	unlockedView := unlocked.toggleBarView()

	// Locked, case OFF — must read differently (locked/auto-sensitive treatment).
	locked := mk()
	locked.SetCaseLocked(true)
	if !locked.CaseLocked() {
		t.Fatalf("SetCaseLocked(true) must make CaseLocked() report true (D-32)")
	}
	lockedView := locked.toggleBarView()

	if lockedView == unlockedView {
		t.Fatalf("locked case cell must render differently from the unlocked OFF cell (D-32):\nlocked:   %q\nunlocked: %q", lockedView, unlockedView)
	}

	// Clearing the lock restores the unlocked render.
	locked.SetCaseLocked(false)
	if locked.CaseLocked() {
		t.Fatalf("SetCaseLocked(false) must clear CaseLocked() (D-32)")
	}
	if got := locked.toggleBarView(); got != unlockedView {
		t.Fatalf("clearing the lock must restore the unlocked render (D-32):\ngot:  %q\nwant: %q", got, unlockedView)
	}
}

// TestCaseToggleInertWhileLocked (D-32): while locked, flipping the user case toggle
// does not change the rendered (forced-sensitive) case cell — the lock wins.
func TestCaseToggleInertWhileLocked(t *testing.T) {
	b := NewSearchBar(theme.NewStyles(theme.Miami1984()))
	b.SetCaseLocked(true)
	before := b.toggleBarView()
	b.ToggleCase() // user flips case ON
	if got := b.toggleBarView(); got != before {
		t.Fatalf("toggling case while locked must not change the case cell render (D-32):\nbefore: %q\nafter:  %q", before, got)
	}
}
