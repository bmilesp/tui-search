package app

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"

	"tui-search/internal/panes"
	"tui-search/internal/replace"
	"tui-search/internal/search"
	"tui-search/internal/theme"
	"tui-search/internal/workspace"
)

// Wave 2 tests for the replace-mode wiring (plan 05-02 Task 3 / D-02/D-05/D-10).
// They drive the root Model directly and inject the readFileFn seam so the derive
// Cmd never touches disk and no rg subprocess is spawned. They assert: the r key
// toggles the replace field, the debounced derive emits an epoch-stamped
// ReplaceBatchMsg, a stale ReplaceBatchMsg is dropped, an uncompilable pattern
// blocks replace with the D-05 status (search untouched), and a successful batch
// loads the inline diff.

// replaceDriver wraps a Model with the file-read seam stubbed by an in-memory map.
type replaceDriver struct {
	m     Model
	files map[string][]byte
}

func newReplaceDriver(t *testing.T, files map[string][]byte) *replaceDriver {
	t.Helper()
	d := &replaceDriver{files: files}
	m := New(theme.NewStyles(theme.Miami1984()), workspace.Workspace{Folders: []string{"."}}, t.TempDir(), false)
	m.startSearchFn = func(_ context.Context, _ int, _ []string) tea.Cmd { return nil }
	m.readFileFn = func(path string) ([]byte, error) {
		if b, ok := d.files[path]; ok {
			return b, nil
		}
		return nil, errNotFound
	}
	d.m = m
	d.step(tea.WindowSizeMsg{Width: 120, Height: 40})
	return d
}

var errNotFound = errFile("not found")

type errFile string

func (e errFile) Error() string { return string(e) }

func (d *replaceDriver) step(msg tea.Msg) tea.Cmd {
	mm, cmd := d.m.Update(msg)
	d.m = mm.(Model)
	return cmd
}

// seedMatch loads one file group + one match row into the results pane so the
// derive Cmd has a match-file path to read.
func (d *replaceDriver) seedMatch(path, line string, sm []search.ByteRange) {
	d.m.results.Reset()
	d.m.results.AddBegin(path)
	d.m.results.AddMatches([]search.Match{{Path: path, LineNumber: 1, Line: line, Submatches: sm}})
	d.m.results.Finish(1)
	d.m.searchbar.SetQuery("bar")
}

// runCmd executes a tea.Cmd to completion and returns the message it produced.
func runCmd(cmd tea.Cmd) tea.Msg {
	if cmd == nil {
		return nil
	}
	return cmd()
}

// TestCtrlHTogglesReplaceField verifies Ctrl+H reveals/toggles the replace field
// (D-01 AMENDED) and that bare `r` is now LITERAL text, never a toggle (D-15). It
// supersedes the removed TestRTogglesReplaceField (bare-`r` open was removed
// because it collided with typing `r` into the focused search query).
func TestCtrlHTogglesReplaceField(t *testing.T) {
	d := newReplaceDriver(t, nil)
	// From the results pane, bare `r` must NOT toggle replace (bare-r removed).
	d.m.focus = FocusResults
	if d.m.searchbar.ReplaceOpen() {
		t.Fatalf("replace should start closed")
	}
	d.step(tea.KeyPressMsg{Code: 'r', Text: "r"})
	if d.m.searchbar.ReplaceOpen() {
		t.Fatalf("bare r must NOT open the replace field (D-01 amended)")
	}
	// Ctrl+H reveals it (and focuses the search bar with the replace field active).
	d.step(tea.KeyPressMsg{Code: 'h', Mod: tea.ModCtrl})
	if !d.m.searchbar.ReplaceOpen() {
		t.Fatalf("Ctrl+H should open the replace field")
	}
	// A second Ctrl+H closes it.
	d.step(tea.KeyPressMsg{Code: 'h', Mod: tea.ModCtrl})
	if d.m.searchbar.ReplaceOpen() {
		t.Fatalf("second Ctrl+H should close the replace field")
	}
}

// TestDeriveEmitsBatchAndLoadsDiff verifies the derive Cmd reads the match file
// off-loop, derives edits, and the resulting ReplaceBatchMsg loads the inline diff.
func TestDeriveEmitsBatchAndLoadsDiff(t *testing.T) {
	path := "/x/a.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
	d.m.searchbar.ToggleReplace()
	d.m.searchbar.SetReplacement("QUX")

	// Fire the debounce → derive Cmd → ReplaceBatchMsg.
	deriveCmd := d.m.scheduleDerive()
	dbMsg := runCmd(deriveCmd)
	dd, ok := dbMsg.(deriveDebounceMsg)
	if !ok {
		t.Fatalf("scheduleDerive should tick a deriveDebounceMsg; got %T", dbMsg)
	}
	// Deliver the debounce msg → the off-loop derive Cmd.
	offLoop := d.step(dbMsg)
	batch := runCmd(offLoop)
	bm, ok := batch.(replace.ReplaceBatchMsg)
	if !ok {
		t.Fatalf("derive should emit a ReplaceBatchMsg; got %T", batch)
	}
	if dd.epoch != bm.Epoch {
		t.Fatalf("batch epoch %d should match derive epoch %d", bm.Epoch, dd.epoch)
	}
	if bm.Blocked {
		t.Fatalf("a compilable literal pattern must not be blocked")
	}
	if len(bm.PerFile) != 1 || bm.PerFile[0].Path != path {
		t.Fatalf("derive should produce one FileEdits for %s; got %+v", path, bm.PerFile)
	}
	if len(bm.PerFile[0].Edits) != 1 || bm.PerFile[0].Edits[0].New != "QUX" {
		t.Fatalf("edit should replace with QUX; got %+v", bm.PerFile[0].Edits)
	}
	// Deliver the batch → SetDiff wires the inline diff onto the match row.
	d.step(bm)
	if d.m.replaceEpoch != bm.Epoch {
		t.Fatalf("model replaceEpoch should equal the applied batch epoch")
	}
}

// TestStaleBatchDropped verifies a ReplaceBatchMsg whose Epoch != replaceEpoch is
// dropped (Pitfall 6 / T-05-04).
func TestStaleBatchDropped(t *testing.T) {
	path := "/x/b.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar\n")})
	d.seedMatch(path, "foo bar", []search.ByteRange{{Start: 4, End: 7}})
	d.m.searchbar.ToggleReplace()
	d.m.searchbar.SetReplacement("Z")
	// Bump the epoch to a known value, then deliver a batch with a stale epoch.
	d.m.scheduleDerive() // replaceEpoch is now N
	stale := replace.ReplaceBatchMsg{Epoch: d.m.replaceEpoch - 1, PerFile: []replace.FileEdits{{Path: path}}}
	d.step(stale)
	// A dropped stale batch must NOT have set diff data on the row.
	if rowHasRepl(d.m.results) {
		t.Fatalf("stale batch must be dropped, not applied to the diff surface")
	}
}

// TestBlockedPatternKeepsSearch verifies an uncompilable pattern blocks replace
// with the D-05 status, sets no diff, and leaves the search state intact.
func TestBlockedPatternKeepsSearch(t *testing.T) {
	path := "/x/c.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo\n")})
	d.seedMatch(path, "foo", []search.ByteRange{{Start: 0, End: 3}})
	d.m.searchbar.ToggleReplace()
	d.m.searchbar.SetReplacement("X")
	// A lookahead is valid Rust-regex but uncompilable in Go RE2 → D-05 block.
	d.m.searchbar.SetQuery("(?=foo)")
	d.m.searchbar.ToggleRegex() // regex on so the pattern is compiled as a regex

	deriveCmd := d.m.scheduleDerive()
	dbMsg := runCmd(deriveCmd)
	offLoop := d.step(dbMsg)
	batch := runCmd(offLoop)
	bm, ok := batch.(replace.ReplaceBatchMsg)
	if !ok {
		t.Fatalf("derive should still emit a ReplaceBatchMsg; got %T", batch)
	}
	if !bm.Blocked {
		t.Fatalf("an uncompilable pattern should set Blocked=true")
	}
	d.step(bm)
	if d.m.statusMsg == "" {
		t.Fatalf("blocked replace should set a D-05 status message")
	}
	if rowHasRepl(d.m.results) {
		t.Fatalf("blocked replace must not paint the inline diff")
	}
}

// TestEmptyReplacementShowsPlainResults verifies D-18: with an existing query and
// the replace row open but the replacement field EMPTY, the derive produces NO
// edits (no "delete the match" edits), the results show plain match rows (no diff),
// and applyFn/latestEdits never carries delete-edits. The inline diff only appears
// once a non-empty replacement is typed.
func TestEmptyReplacementShowsPlainResults(t *testing.T) {
	path := "/x/empty.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})

	// Open replace over the existing query, replacement left EMPTY.
	d.m.searchbar.ToggleReplace()
	d.m.searchbar.SetReplacement("")

	// Run the derive: an empty replacement must short-circuit to an empty PerFile,
	// never deriving delete-edits over the matches.
	deriveCmd := d.m.scheduleDerive()
	dbMsg := runCmd(deriveCmd)
	offLoop := d.step(dbMsg)
	batch := runCmd(offLoop)
	bm, ok := batch.(replace.ReplaceBatchMsg)
	if !ok {
		t.Fatalf("derive should still emit a ReplaceBatchMsg; got %T", batch)
	}
	if bm.Blocked {
		t.Fatalf("an empty replacement must not block (search still works)")
	}
	if len(bm.PerFile) != 0 {
		t.Fatalf("an empty replacement must derive NO edits (no delete-edits); got %+v", bm.PerFile)
	}

	// Deliver the batch: the results must show PLAIN rows (no inline diff), and the
	// app must hold no edits to apply.
	d.step(bm)
	if rowHasRepl(d.m.results) {
		t.Fatalf("an empty replacement must show plain search rows, not a diff (D-18)")
	}
	if len(d.m.latestEdits) != 0 {
		t.Fatalf("an empty replacement must leave no edits to apply; got %+v", d.m.latestEdits)
	}

	// Now type a NON-EMPTY replacement: the inline diff appears.
	d.m.searchbar.SetReplacement("QUX")
	deriveCmd = d.m.scheduleDerive()
	dbMsg = runCmd(deriveCmd)
	offLoop = d.step(dbMsg)
	batch = runCmd(offLoop)
	bm, _ = batch.(replace.ReplaceBatchMsg)
	if len(bm.PerFile) != 1 || len(bm.PerFile[0].Edits) != 1 || bm.PerFile[0].Edits[0].New != "QUX" {
		t.Fatalf("a non-empty replacement should derive the QUX edit; got %+v", bm.PerFile)
	}
	d.step(bm)
	if !rowHasRepl(d.m.results) {
		t.Fatalf("a non-empty replacement should paint the inline diff (D-18)")
	}
}

// rowHasRepl reports whether any match row in the results pane carries diff data.
func rowHasRepl(r panes.Results) bool {
	return r.HasDiff()
}
