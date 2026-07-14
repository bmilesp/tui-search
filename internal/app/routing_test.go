package app

import (
	"context"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"tui-search/internal/panes"
	"tui-search/internal/search"
	"tui-search/internal/theme"
	"tui-search/internal/workspace"
)

// Wave 5 tests for the D-15 focus-based input routing and the D-01-amended
// reveal-by-Tab/Ctrl+H (bare-r removed). They drive the root Model directly,
// asserting that a focused text field captures EVERY printable key (so typing
// r/x/X/[/]/u inserts the character and fires NO action hotkey) while bare-letter
// hotkeys fire ONLY from a non-input pane.

// newRoutingModel builds a Model with no-op search/save seams and a window size,
// matching the replaceDriver setup but exposed for the routing assertions.
func newRoutingModel(t *testing.T) Model {
	t.Helper()
	m := New(theme.NewStyles(theme.Miami1984()), workspace.Workspace{Folders: []string{"."}}, t.TempDir(), false)
	m.startSearchFn = func(_ context.Context, _ int, _ []string) tea.Cmd { return nil }
	m.saveFn = func(_ string, _ workspace.Workspace) error { return nil }
	mm, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return mm.(Model)
}

// stepKey applies one key to the model and returns the next model.
func stepKey(m Model, k tea.KeyPressMsg) Model {
	mm, _ := m.Update(k)
	return mm.(Model)
}

// seedOneMatch loads a single file group + match row so MatchRowCount() > 0.
func seedOneMatch(m *Model, path, line string) {
	m.results.Reset()
	m.results.AddBegin(path)
	m.results.AddMatches([]search.Match{{Path: path, LineNumber: 1, Line: line, Submatches: []search.ByteRange{{Start: 0, End: 1}}}})
	m.results.Finish(1)
}

// TestInputCaptures asserts that with the search bar (a text input) focused,
// pressing r/x/X/[/]/u inserts the literal character into the query field and
// fires NO action hotkey: no replace row opens, no diff is cleared, no split
// resize occurs (D-15).
func TestInputCaptures(t *testing.T) {
	m := newRoutingModel(t)
	// Focus the search bar (a text field); sub-focus defaults to the query field.
	m.focus = FocusSearchBar
	startLeftPct := m.leftPct

	for _, ch := range []rune{'r', 'x', 'X', '[', ']', 'u'} {
		m = stepKey(m, tea.KeyPressMsg{Code: ch, Text: string(ch)})
	}

	got := m.searchbar.Query()
	for _, ch := range []rune{'r', 'x', 'X', '[', ']', 'u'} {
		if !containsRune(got, ch) {
			t.Fatalf("query %q should contain literal %q (D-15 input capture)", got, string(ch))
		}
	}
	if m.leftPct != startLeftPct {
		t.Fatalf("[/] in a focused field must NOT resize the split (D-15): leftPct %d→%d", startLeftPct, m.leftPct)
	}
}

// TestHotkeysOnlyOffInput asserts that with the RESULTS pane focused, x toggles
// ExcludeMatch and [/] drive the pane-split resize (their restored Phase 2 role,
// D-17 AMENDED) — NOT a results context window; while with the search bar focused
// those same keys are literal text (asserted by TestInputCaptures).
func TestHotkeysOnlyOffInput(t *testing.T) {
	m := newRoutingModel(t)
	seedOneMatch(&m, "/x/a.go", "alpha")
	m.focus = FocusResults
	m.viewMode = viewResults // results-pane hotkeys are only reachable in results view (D-07)
	m.results.MoveDown()     // cursor onto the match row (0 is the file header)

	// x excludes the focused match.
	startInc := includedCount(m.results)
	m = stepKey(m, tea.KeyPressMsg{Code: 'x', Text: "x"})
	if includedCount(m.results) == startInc {
		t.Fatalf("x on the results pane should toggle ExcludeMatch (included %d unchanged)", startInc)
	}

	// [/] resize the pane split (restored Phase 2 binding, D-17 AMENDED).
	startLeftPct := m.leftPct
	m = stepKey(m, tea.KeyPressMsg{Code: '[', Text: "["})
	if m.leftPct >= startLeftPct {
		t.Fatalf("[ on the results pane should NARROW the left split (D-17 reverted to split-resize): %d→%d", startLeftPct, m.leftPct)
	}
	narrowed := m.leftPct
	m = stepKey(m, tea.KeyPressMsg{Code: ']', Text: "]"})
	if m.leftPct <= narrowed {
		t.Fatalf("] on the results pane should WIDEN the left split: %d→%d", narrowed, m.leftPct)
	}
}

// TestTabCyclesSubFocus asserts D-31: Tab cycles the searchbar SUB-FOCUS forward
// (query→replace→include→exclude→toggles→scope→query) and does NOT change pane focus —
// m.focus stays FocusSearchBar every step.
func TestTabCyclesSubFocus(t *testing.T) {
	m := newRoutingModel(t)
	m.focus = FocusSearchBar
	if m.searchbar.SubFocus() != panes.SubQuery {
		t.Fatalf("default sub-focus should be the query; got %v", m.searchbar.SubFocus())
	}

	want := []panes.SubFocusPos{
		panes.SubReplace, panes.SubInclude, panes.SubExclude,
		panes.SubToggleBar, panes.SubFolderScope, panes.SubQuery,
	}
	for i, w := range want {
		m = stepKey(m, tea.KeyPressMsg{Code: tea.KeyTab})
		if m.focus != FocusSearchBar {
			t.Fatalf("step %d: Tab must NOT change pane focus (D-31); got %v", i, m.focus)
		}
		if m.searchbar.SubFocus() != w {
			t.Fatalf("step %d: Tab should advance sub-focus to %v; got %v", i, w, m.searchbar.SubFocus())
		}
	}
}

// TestShiftTabCyclesPanes asserts D-31: Shift+Tab cycles pane focus
// searchbar→results→preview→searchbar (wraps).
func TestShiftTabCyclesPanes(t *testing.T) {
	m := newRoutingModel(t)
	m.focus = FocusSearchBar

	shiftTab := tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	m = stepKey(m, shiftTab)
	if m.focus != FocusResults {
		t.Fatalf("Shift+Tab from searchbar should focus results; got %v", m.focus)
	}
	m = stepKey(m, shiftTab)
	if m.focus != FocusPreview {
		t.Fatalf("Shift+Tab from results should focus preview; got %v", m.focus)
	}
	m = stepKey(m, shiftTab)
	if m.focus != FocusSearchBar {
		t.Fatalf("Shift+Tab from preview should wrap to searchbar; got %v", m.focus)
	}
}

// TestSubFocusReachesReplace asserts the replace field is reachable purely by
// sub-focus navigation within the search bar (↓ cycle: query→replace), with no
// reveal key — the replace row is permanent (D-01 amended).
func TestSubFocusReachesReplace(t *testing.T) {
	m := newRoutingModel(t)
	m.focus = FocusSearchBar
	if m.searchbar.SubFocus() != panes.SubQuery {
		t.Fatalf("default sub-focus should be the query; got %v", m.searchbar.SubFocus())
	}
	// ↓ moves the sub-focus down within the search bar; the first stop is replace.
	m = stepKey(m, tea.KeyPressMsg{Code: tea.KeyDown})
	if m.searchbar.SubFocus() != panes.SubReplace {
		t.Fatalf("the first sub-focus step from the query should land on replace; got %v", m.searchbar.SubFocus())
	}
}

// TestNoCtrlHReveal asserts that with the replace row permanent (D-01 amended)
// there is no reveal key: bare `r` from the results pane is a no-op (literal text
// only fires in a field), and Ctrl+H carries no special replace semantics.
func TestNoCtrlHReveal(t *testing.T) {
	m := newRoutingModel(t)
	m.focus = FocusResults
	startFocus := m.focus
	// Ctrl+H no longer reveals/toggles anything — focus and sub-focus are unchanged.
	m = stepKey(m, tea.KeyPressMsg{Code: 'h', Mod: tea.ModCtrl})
	if m.focus != startFocus {
		t.Fatalf("Ctrl+H must not change focus now that the replace row is permanent; got %v", m.focus)
	}
}

// TestCtrlFOpensFolders (D-29): ctrl+f opens the folders modal regardless of focus
// and regardless of the terminal encoding — the clean chord, the Text-bearing chord
// (the base letter in Text), and from a FOCUSED search bar (a text field) all open it
// via the Text-resilient isCtrlChord matcher (same robustness as ctrl+r / ctrl+z).
func TestCtrlFOpensFolders(t *testing.T) {
	cases := []struct {
		name  string
		focus Focus
		key   tea.KeyPressMsg
	}{
		{"clean from results", FocusResults, tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl}},
		{"text-bearing from results", FocusResults, tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl, Text: "f"}},
		{"clean from preview", FocusPreview, tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl}},
		{"from focused search bar (focus-independent)", FocusSearchBar, tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl, Text: "f"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newRoutingModel(t)
			m.focus = tc.focus
			m = stepKey(m, tc.key)
			if m.modal != modalFolders {
				t.Fatalf("ctrl+f (%s) must open the folders modal, got modal=%v (D-29)", tc.name, m.modal)
			}
		})
	}
}

// TestBareFNoLongerOpensFolders (D-29): a bare `f` in a non-input pane no longer opens
// the folders modal (the binding moved to ctrl+f). From results/preview it falls
// through to the no-op pane switch, leaving the modal closed.
func TestBareFNoLongerOpensFolders(t *testing.T) {
	for _, focus := range []Focus{FocusResults, FocusPreview} {
		m := newRoutingModel(t)
		m.focus = focus
		m = stepKey(m, tea.KeyPressMsg{Code: 'f', Text: "f"})
		if m.modal != modalNone {
			t.Fatalf("bare f from focus=%v must NOT open the folders modal, got modal=%v (D-29)", focus, m.modal)
		}
	}
}

// TestHelpBarFinalKeymap (D-29): the help-bar bindings (asserted via the keymap's
// own Help() strings, decoupled from the gradient styling) reflect the FINAL keymap —
// ctrl+f folders, ctrl+r replace all, ctrl+z undo are present — and the stale hints
// are gone: OpenFolders no longer advertises a bare `f`, and Submit's help text is no
// longer the ambiguous literal "search".
func TestHelpBarFinalKeymap(t *testing.T) {
	k := newKeyMap()

	if got := k.OpenFolders.Help().Key; got != "ctrl+f" {
		t.Fatalf("OpenFolders help key = %q, want %q (D-29: bare-f hint removed)", got, "ctrl+f")
	}
	if got := k.ReplaceTrigger.Help().Key; got != "ctrl+r" {
		t.Fatalf("ReplaceTrigger help key = %q, want %q", got, "ctrl+r")
	}
	if got := k.UndoTrigger.Help().Key; got != "ctrl+z" {
		t.Fatalf("UndoTrigger help key = %q, want %q", got, "ctrl+z")
	}
	if got := k.Submit.Help().Desc; got == "search" {
		t.Fatalf("Submit help desc = %q, want the ambiguous literal \"search\" replaced (D-29)", got)
	}

	// Collect every binding key surfaced in ShortHelp + FullHelp and assert the final
	// chords appear and no binding still advertises a bare `f` for folders.
	keysIn := map[string]bool{}
	descsFor := map[string]string{}
	collect := func(bs []key.Binding) {
		for _, b := range bs {
			h := b.Help()
			keysIn[h.Key] = true
			descsFor[h.Key] = h.Desc
		}
	}
	collect(k.ShortHelp())
	for _, col := range k.FullHelp() {
		collect(col)
	}

	for _, want := range []string{"ctrl+f", "ctrl+r", "ctrl+z"} {
		if !keysIn[want] {
			t.Fatalf("help bar missing the final chord %q (keys=%v)", want, keysIn)
		}
	}
	// No binding may surface a bare-"f" folders hint anymore.
	if descsFor["f"] == "folders" {
		t.Fatalf("a binding still advertises a bare-`f` folders hint (D-29 — must be ctrl+f)")
	}
}

// TestHelpBarTwoAxisFocus (D-31): the help-bar bindings (via the keymap's Help() strings)
// surface BOTH a `tab` → `fields` hint and a `shift+tab` → `panes` hint.
func TestHelpBarTwoAxisFocus(t *testing.T) {
	k := newKeyMap()

	descsFor := map[string]string{}
	collect := func(bs []key.Binding) {
		for _, b := range bs {
			h := b.Help()
			descsFor[h.Key] = h.Desc
		}
	}
	collect(k.ShortHelp())
	for _, col := range k.FullHelp() {
		collect(col)
	}

	if descsFor["tab"] != "fields" {
		t.Fatalf("help bar must show `tab fields` (D-31); tab desc=%q", descsFor["tab"])
	}
	if descsFor["shift+tab"] != "panes" {
		t.Fatalf("help bar must show `shift+tab panes` (D-31); shift+tab desc=%q", descsFor["shift+tab"])
	}
}

// TestHelpBarNoBareUndo (D-26): the help-bar bindings (asserted via the keymap's own
// Help() strings) show `ctrl+z` `undo` and DO NOT surface a bare-`u` undo hint — the
// bare `u` undo binding is removed; ctrl+z is the sole undo.
func TestHelpBarNoBareUndo(t *testing.T) {
	k := newKeyMap()

	keysIn := map[string]bool{}
	descsFor := map[string]string{}
	collect := func(bs []key.Binding) {
		for _, b := range bs {
			h := b.Help()
			keysIn[h.Key] = true
			descsFor[h.Key] = h.Desc
		}
	}
	collect(k.ShortHelp())
	for _, col := range k.FullHelp() {
		collect(col)
	}

	if !keysIn["ctrl+z"] {
		t.Fatalf("help bar must still show the ctrl+z undo hint (D-26); keys=%v", keysIn)
	}
	// No binding may surface a bare-`u` undo hint anymore.
	if descsFor["u"] != "" {
		t.Fatalf("a binding still advertises a bare-`u` hint %q (D-26 — must be ctrl+z only)", descsFor["u"])
	}
}

// containsRune reports whether s contains the rune r.
func containsRune(s string, r rune) bool {
	for _, c := range s {
		if c == r {
			return true
		}
	}
	return false
}

// includedCount returns the number of included match rows (for ExcludeMatch assertions).
func includedCount(r panes.Results) int { return r.IncludedCount() }
