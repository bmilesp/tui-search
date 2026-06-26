package app

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/panes"
	"tui-search/internal/theme"
	"tui-search/internal/workspace"
)

// Wave 3 RED tests for wiring toggles + globs + sub-focus into the app and
// re-running on change (plan 02-03 Task 2). They drive the root Model directly
// and inject a startSearchFn seam that CAPTURES the argv instead of spawning rg —
// no real rg is ever launched. They assert that flipping a toggle threads the
// right rg flag into BuildArgs and re-runs the search, and that an include glob
// becomes a -g arg.

// toggleDriver wraps a Model whose startSearchFn captures the most recent argv.
type toggleDriver struct {
	m        Model
	lastArgs []string
	runs     int
}

func newToggleDriver(t *testing.T) *toggleDriver {
	t.Helper()
	d := &toggleDriver{}
	m := New(theme.NewStyles(theme.Miami1984()), workspace.Workspace{Folders: []string{"."}}, t.TempDir(), false)
	// Inject an args-capturing seam: record the argv, return a nil cmd so no rg
	// subprocess and no async stream are launched.
	m.startSearchFn = func(_ context.Context, _ int, args []string) tea.Cmd {
		d.lastArgs = args
		d.runs++
		return nil
	}
	d.m = m
	d.step(tea.WindowSizeMsg{Width: 120, Height: 40})
	return d
}

func (d *toggleDriver) step(msg tea.Msg) {
	mm, _ := d.m.Update(msg)
	d.m = mm.(Model)
}

// fireSearchDebounce delivers the live searchDebounceMsg for the current searchToken,
// simulating the ~250ms idle tick that D-27 arms on a query/glob/toggle/scope change.
// The debounced run flows through afterControlChange → launchSearch, so the captured
// argv reflects the post-change search exactly as an Enter would (T-05-27).
func (d *toggleDriver) fireSearchDebounce() {
	d.step(searchDebounceMsg{token: d.m.searchToken})
}

func argvContains(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

// argvContainsSeq reports whether args contains the two-element sequence a,b
// adjacently (e.g. "-g","*.go").
func argvContainsSeq(args []string, a, b string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == a && args[i+1] == b {
			return true
		}
	}
	return false
}

// typeQuery sets the query field directly (input plumbing is exercised by Wave 2)
// and starts a baseline search so subsequent toggles re-run.
func (d *toggleDriver) typeQuery(q string) {
	d.m.searchbar.SetQuery(q)
}

// TestToggleWordThreadsFlag: with a query present, flipping whole-word via Alt+W
// re-runs the search and the argv contains -w.
func TestToggleWordThreadsFlag(t *testing.T) {
	d := newToggleDriver(t)
	d.typeQuery("foo")

	// Submit once to establish a baseline run.
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter})
	if d.runs == 0 {
		t.Fatalf("Submit should have started a search")
	}
	if argvContains(d.lastArgs, "-w") {
		t.Fatalf("baseline argv should NOT contain -w; got %v", d.lastArgs)
	}

	// Flip whole-word via Alt+W; D-27 ARMS the debounced re-run — fire the tick, then
	// the argv includes -w.
	d.step(tea.KeyPressMsg{Code: 'w', Mod: tea.ModAlt})
	d.fireSearchDebounce()
	if !argvContains(d.lastArgs, "-w") {
		t.Fatalf("after Alt+W argv should contain -w; got %v", d.lastArgs)
	}
}

// TestToggleRegexRemovesF: regex OFF yields -F; Alt+R turns regex ON and removes -F.
func TestToggleRegexRemovesF(t *testing.T) {
	d := newToggleDriver(t)
	d.typeQuery("foo")
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !argvContains(d.lastArgs, "-F") {
		t.Fatalf("baseline argv (regex OFF) should contain -F; got %v", d.lastArgs)
	}

	d.step(tea.KeyPressMsg{Code: 'r', Mod: tea.ModAlt})
	d.fireSearchDebounce()
	if argvContains(d.lastArgs, "-F") {
		t.Fatalf("after Alt+R (regex ON) argv should NOT contain -F; got %v", d.lastArgs)
	}
}

// TestToggleCaseFlagSwitch: case OFF→-i, ON→-s via Alt+C.
func TestToggleCaseFlagSwitch(t *testing.T) {
	d := newToggleDriver(t)
	d.typeQuery("foo")
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !argvContains(d.lastArgs, "-i") {
		t.Fatalf("baseline argv (case OFF) should contain -i; got %v", d.lastArgs)
	}

	d.step(tea.KeyPressMsg{Code: 'c', Mod: tea.ModAlt})
	d.fireSearchDebounce()
	if !argvContains(d.lastArgs, "-s") || argvContains(d.lastArgs, "-i") {
		t.Fatalf("after Alt+C (case ON) argv should contain -s not -i; got %v", d.lastArgs)
	}
}

// TestIncludeGlobThreadsArg: an include glob becomes -g <pat> in argv.
func TestIncludeGlobThreadsArg(t *testing.T) {
	d := newToggleDriver(t)
	d.typeQuery("foo")
	d.m.searchbar.SetInclude("*.go src/")
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter})

	if !argvContainsSeq(d.lastArgs, "-g", "*.go") {
		t.Fatalf("argv should contain -g *.go; got %v", d.lastArgs)
	}
	if !argvContainsSeq(d.lastArgs, "-g", "src/") {
		t.Fatalf("argv should contain -g src/; got %v", d.lastArgs)
	}
}

// TestNoRerunOnEmptyQuery: toggling with an empty query updates state but does
// NOT start a search.
func TestNoRerunOnEmptyQuery(t *testing.T) {
	d := newToggleDriver(t)
	// No query typed.
	d.step(tea.KeyPressMsg{Code: 'w', Mod: tea.ModAlt})
	if d.runs != 0 {
		t.Fatalf("toggling with an empty query must not start a search; runs=%d", d.runs)
	}
	if !d.m.searchbar.WholeWord() {
		t.Fatalf("toggle state should still update even without a search")
	}
}

// TestSubmitEmptyQueryDoesNotSearch: pressing Enter with an empty query must NOT
// launch rg (WR-04) — BuildArgs("") would make rg match every line and flood the
// 2000-cap. A non-empty query Enter must still launch.
func TestSubmitEmptyQueryDoesNotSearch(t *testing.T) {
	d := newToggleDriver(t)
	// No query typed: Enter must be a no-op for searching.
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter})
	if d.runs != 0 {
		t.Fatalf("Enter with an empty query must not start a search; runs=%d", d.runs)
	}

	// A real query makes Enter launch as before.
	d.typeQuery("foo")
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter})
	if d.runs != 1 {
		t.Fatalf("Enter with a non-empty query must start exactly one search; runs=%d", d.runs)
	}
}

// TestSubFocusDownInsideSearchBar: ↓ moves sub-focus inside the search bar
// without leaving the pane; Tab still leaves to the next pane.
func TestSubFocusDownInsideSearchBar(t *testing.T) {
	d := newToggleDriver(t)
	if d.m.focus != FocusSearchBar {
		t.Fatalf("default focus should be the search bar")
	}
	if d.m.searchbar.SubFocus() != panes.SubQuery {
		t.Fatalf("default sub-focus should be query")
	}
	d.step(tea.KeyPressMsg{Code: tea.KeyDown})
	if d.m.focus != FocusSearchBar {
		t.Fatalf("↓ inside the search bar must NOT change the pane focus")
	}
	// The replace row is permanent (D-01 amended), so the first ↓ stop after the
	// query is the replace field (query→replace→include→exclude→toggles).
	if d.m.searchbar.SubFocus() != panes.SubReplace {
		t.Fatalf("↓ should move sub-focus query→replace; got %v", d.m.searchbar.SubFocus())
	}

	// Shift+Tab leaves to the next pane (D-31: Tab cycles sub-focus inputs; Shift+Tab
	// cycles panes).
	d.step(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if d.m.focus != FocusResults {
		t.Fatalf("Shift+Tab should leave to the results pane; got %v", d.m.focus)
	}
}
