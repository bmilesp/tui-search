package app

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/panes"
	"tui-search/internal/theme"
	"tui-search/internal/workspace"
)

// caselockDriver builds a routing model whose startSearchFn captures the argv so the
// forced -s/-i can be asserted with NO real rg, and seeds a query so launchSearch runs.
type caselockDriver struct {
	m        Model
	lastArgs []string
	runs     int
}

func newCaselockDriver(t *testing.T) *caselockDriver {
	t.Helper()
	d := &caselockDriver{}
	m := New(theme.NewStyles(theme.Miami1984()), workspace.Workspace{Folders: []string{t.TempDir()}}, t.TempDir(), false)
	m.startSearchFn = func(_ context.Context, _ int, args []string) tea.Cmd {
		d.lastArgs = args
		d.runs++
		return nil
	}
	m.saveFn = func(_ string, _ workspace.Workspace) error { return nil }
	mm, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = mm.(Model)
	m.searchbar.SetQuery("foo")
	d.m = m
	return d
}

func (d *caselockDriver) launch() {
	_, cmd := d.m.rerunSearch()
	if cmd != nil {
		cmd() // drains the batch's startSearchFn (capture) synchronously
	}
}

// TestNonEmptyReplacementForcesDashS (D-32): with a non-empty replacement and the
// case toggle OFF, the launchSearch argv contains -s (forced) and not -i.
func TestNonEmptyReplacementForcesDashS(t *testing.T) {
	d := newCaselockDriver(t)
	d.m.searchbar.SetReplacement("bar") // non-empty replacement, case toggle still OFF
	d.launch()

	if !argvContains(d.lastArgs, "-s") {
		t.Fatalf("non-empty replacement must force -s in argv: %v (D-32)", d.lastArgs)
	}
	if argvContains(d.lastArgs, "-i") {
		t.Fatalf("non-empty replacement must NOT leave -i in argv: %v (D-32)", d.lastArgs)
	}
}

// TestClearedReplacementRestoresDashI (D-32): clearing the replacement back to ""
// drops the forced -s — with the case toggle off the argv carries -i again.
func TestClearedReplacementRestoresDashI(t *testing.T) {
	d := newCaselockDriver(t)
	d.m.searchbar.SetReplacement("") // empty replacement, case toggle OFF
	d.launch()

	if !argvContains(d.lastArgs, "-i") {
		t.Fatalf("empty replacement + case OFF must use -i: %v (D-32)", d.lastArgs)
	}
	if argvContains(d.lastArgs, "-s") {
		t.Fatalf("empty replacement + case OFF must NOT force -s: %v (D-32)", d.lastArgs)
	}
}

// TestReplaceTransitionArmsRerun (D-32): typing the first character of a replacement
// (empty → non-empty) while the replace field is sub-focused arms a search re-run so
// the match set reflects the new (forced case-sensitive) mode. We assert the live
// search debounce token advanced (a re-run was armed).
func TestReplaceTransitionArmsRerun(t *testing.T) {
	d := newCaselockDriver(t)
	d.m.focus = FocusSearchBar
	d.m.searchbar.SetSubFocusForTest(panes.SubReplace)

	tokenBefore := d.m.searchToken
	d.m = stepKey(d.m, tea.KeyPressMsg{Code: 'b', Text: "b"}) // empty → "b"

	if d.m.searchToken <= tokenBefore {
		t.Fatalf("the empty→non-empty replacement transition must arm a search re-run: searchToken %d→%d (D-32)", tokenBefore, d.m.searchToken)
	}
	// And the case lock is now engaged on the searchbar (render reflects forced -s).
	if !d.m.searchbar.CaseLocked() {
		t.Fatalf("a non-empty replacement must engage the searchbar case lock (D-32)")
	}
}

// TestCaseLockClearsWhenReplacementCleared (D-32): deleting the replacement back to
// empty clears the searchbar case lock so user control returns.
func TestCaseLockClearsWhenReplacementCleared(t *testing.T) {
	d := newCaselockDriver(t)
	d.m.focus = FocusSearchBar
	d.m.searchbar.SetSubFocusForTest(panes.SubReplace)

	// Type one char (engages the lock), then backspace it away (clears the lock).
	d.m = stepKey(d.m, tea.KeyPressMsg{Code: 'b', Text: "b"})
	if !d.m.searchbar.CaseLocked() {
		t.Fatalf("precondition: a non-empty replacement engages the lock (D-32)")
	}
	d.m = stepKey(d.m, tea.KeyPressMsg{Code: tea.KeyBackspace})
	if d.m.searchbar.Replacement() != "" {
		t.Fatalf("precondition: backspace should clear the one-char replacement; got %q", d.m.searchbar.Replacement())
	}
	if d.m.searchbar.CaseLocked() {
		t.Fatalf("clearing the replacement must clear the case lock (D-32)")
	}
}
