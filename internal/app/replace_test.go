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

// TestReplacePermanentAndReachable verifies the replace field is PERMANENT (D-01
// amended — no toggle): there is no open/close state, bare `r` is literal text and
// never a toggle (D-15), and the field is reached purely by sub-focus navigation.
func TestReplacePermanentAndReachable(t *testing.T) {
	d := newReplaceDriver(t, nil)
	// From the results pane, bare `r` does nothing special (no reveal anymore).
	d.m.focus = FocusResults
	startFocus := d.m.focus
	d.step(tea.KeyPressMsg{Code: 'r', Text: "r"})
	if d.m.focus != startFocus {
		t.Fatalf("bare r must NOT change focus / reveal the replace field (D-01 amended)")
	}

	// The replace field is reached by sub-focus navigation: focus the search bar and
	// step the sub-focus down once → replace.
	d.m.focus = FocusSearchBar
	d.step(tea.KeyPressMsg{Code: tea.KeyDown})
	if d.m.searchbar.SubFocus() != panes.SubReplace {
		t.Fatalf("the first sub-focus step should reach the replace field; got %v", d.m.searchbar.SubFocus())
	}
}

// TestDeriveEmitsBatchAndLoadsDiff verifies the derive Cmd reads the match file
// off-loop, derives edits, and the resulting ReplaceBatchMsg loads the inline diff.
func TestDeriveEmitsBatchAndLoadsDiff(t *testing.T) {
	path := "/x/a.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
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

	// The replace field is permanent; leave the replacement EMPTY (D-18).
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

// TestSearchRerunReDerivesDiff verifies D-22: after a search re-run completes
// (SummaryMsg), if the replace field holds a NON-EMPTY replacement, the model
// re-arms the existing debounced derive so the inline [old][new] diff re-renders
// over the FRESH results — the user does not retype in the replace field. The
// search epoch must match so SummaryMsg is not dropped by the stale guard.
func TestSearchRerunReDerivesDiff(t *testing.T) {
	path := "/x/rerun.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
	d.m.searchbar.SetReplacement("QUX")

	// Align the search epoch so the SummaryMsg below is the live run, not stale.
	epoch := d.m.searchEpoch

	// Deliver a search-complete SummaryMsg: with a non-empty replacement the
	// handler must return a re-derive Cmd (a deriveDebounceMsg tick), NOT nil.
	reDerive := d.step(search.SummaryMsg{Epoch: epoch, Matches: 1})
	dbMsg := runCmd(reDerive)
	dd, ok := dbMsg.(deriveDebounceMsg)
	if !ok {
		t.Fatalf("a non-empty replacement must re-arm the derive after a re-run; got %T", dbMsg)
	}

	// Drive the debounce → off-loop derive → ReplaceBatchMsg → SetDiff.
	offLoop := d.step(dd)
	batch := runCmd(offLoop)
	bm, ok := batch.(replace.ReplaceBatchMsg)
	if !ok {
		t.Fatalf("the re-armed derive should emit a ReplaceBatchMsg; got %T", batch)
	}
	d.step(bm)
	if !rowHasRepl(d.m.results) {
		t.Fatalf("the inline diff must re-render after a search re-run with a non-empty replacement (D-22)")
	}
	if len(d.m.latestEdits) == 0 {
		t.Fatalf("the re-derive must repopulate latestEdits (D-22)")
	}
}

// TestSearchRerunEmptyReplacementStaysPlain verifies D-22/D-18: a search re-run
// that completes while the replacement is EMPTY must NOT arm a derive that paints
// a diff — the results stay plain highlighted match rows. The SummaryMsg handler
// returns no derive (or a derive yielding an empty PerFile), so rowHasRepl is false.
func TestSearchRerunEmptyReplacementStaysPlain(t *testing.T) {
	path := "/x/rerun-empty.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
	d.m.searchbar.SetReplacement("") // empty — D-18 plain results

	epoch := d.m.searchEpoch
	reDerive := d.step(search.SummaryMsg{Epoch: epoch, Matches: 1})

	// An empty replacement must not arm a diff-producing derive. If a Cmd is
	// returned at all it must not paint a diff; the simplest contract is no Cmd.
	if reDerive != nil {
		// Defensive: if some Cmd is returned, running its chain must not paint a diff.
		dbMsg := runCmd(reDerive)
		if dd, ok := dbMsg.(deriveDebounceMsg); ok {
			offLoop := d.step(dd)
			if batch := runCmd(offLoop); batch != nil {
				if bm, ok := batch.(replace.ReplaceBatchMsg); ok {
					d.step(bm)
				}
			}
		}
	}
	if rowHasRepl(d.m.results) {
		t.Fatalf("an empty replacement must keep plain rows after a re-run (D-18 preserved)")
	}
}

// driveDerive runs the full debounce → off-loop derive → ReplaceBatchMsg chain so
// latestEdits is populated and the inline diff is painted onto the seeded match row.
func (d *replaceDriver) driveDerive(t *testing.T) {
	t.Helper()
	deriveCmd := d.m.scheduleDerive()
	dbMsg := runCmd(deriveCmd)
	offLoop := d.step(dbMsg)
	batch := runCmd(offLoop)
	if bm, ok := batch.(replace.ReplaceBatchMsg); ok {
		d.step(bm)
	}
}

// ctrlR is the focus-independent Ctrl+R keypress (D-23). A real terminal Ctrl+R
// carries NO Text (the modifier suppresses the printable rune), so omitting Text
// here makes String() resolve to "ctrl+r" — the form key.Matches expects.
var ctrlR = tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}

// TestCtrlROpensConfirmFromSearchFocus verifies D-23: Ctrl+R opens the Confirm
// Replace modal even while the SEARCH field is focused (a Ctrl-combo is safe per
// D-15), provided a derived batch with a non-empty replacement exists.
func TestCtrlROpensConfirmFromSearchFocus(t *testing.T) {
	path := "/x/ctrlr.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
	d.m.searchbar.SetReplacement("QUX")
	d.driveDerive(t)

	d.m.focus = FocusSearchBar // a text field owns input
	d.step(ctrlR)
	if d.m.modal != modalConfirm {
		t.Fatalf("Ctrl+R must open the confirm modal from search focus (D-23); modal=%v", d.m.modal)
	}
}

// TestCtrlRNoOpOnEmptyReplacement verifies D-23 / T-05-22: Ctrl+R with an empty
// replacement (no included edits) must NOT open an empty confirm — it surfaces the
// type-a-replacement affordance instead.
func TestCtrlRNoOpOnEmptyReplacement(t *testing.T) {
	path := "/x/ctrlr-empty.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
	d.m.searchbar.SetReplacement("") // empty — nothing to confirm

	d.m.focus = FocusSearchBar
	d.step(ctrlR)
	if d.m.modal != modalNone {
		t.Fatalf("Ctrl+R must NOT open an empty confirm on an empty replacement (T-05-22); modal=%v", d.m.modal)
	}
	if d.m.statusMsg == "" {
		t.Fatalf("Ctrl+R on an empty replacement should surface a type-a-replacement affordance")
	}
}

// TestCtrlRNoWriteBeforeEnter verifies T-05-23 / RPL-05: Ctrl+R only OPENS the
// confirm modal — it never writes. applyFn fires ONLY on Enter inside the modal.
func TestCtrlRNoWriteBeforeEnter(t *testing.T) {
	path := "/x/ctrlr-gate.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
	d.m.searchbar.SetReplacement("QUX")
	d.driveDerive(t)

	var applyCalls int
	d.m.applyFn = func(files []replace.FileEdits) replace.ReplaceDoneMsg {
		applyCalls++
		return replace.ReplaceDoneMsg{OK: len(files)}
	}

	d.m.focus = FocusSearchBar
	d.step(ctrlR)
	if d.m.modal != modalConfirm {
		t.Fatalf("Ctrl+R should open the confirm modal; modal=%v", d.m.modal)
	}
	if applyCalls != 0 {
		t.Fatalf("Ctrl+R must NOT call applyFn before Enter (T-05-23); calls=%d", applyCalls)
	}

	// Enter inside the modal fires the single commit point (handleConfirmKey → applyNow).
	applyCmd := d.step(tea.KeyPressMsg{Code: tea.KeyEnter})
	runCmd(applyCmd)
	if applyCalls != 1 {
		t.Fatalf("Enter inside the confirm modal must call applyFn exactly once; calls=%d", applyCalls)
	}
}

// driveApply drives a confirmed apply through to the applyResultMsg: it injects an
// applyFn returning the given ReplaceDoneMsg, opens the confirm modal, steps Enter so
// applyNow fires, runs the apply Cmd to its applyResultMsg, and delivers it. The model
// must already hold a derived batch (driveDerive) with a non-empty replacement. It
// returns the delivered applyResultMsg for assertion.
func (d *replaceDriver) driveApply(t *testing.T, done replace.ReplaceDoneMsg) {
	t.Helper()
	d.m.applyFn = func(files []replace.FileEdits) replace.ReplaceDoneMsg { return done }
	// Open the confirm modal from search focus via Ctrl+R (a derived batch exists).
	d.m.focus = FocusSearchBar
	d.step(ctrlR)
	if d.m.modal != modalConfirm {
		t.Fatalf("driveApply: Ctrl+R should open the confirm modal; modal=%v", d.m.modal)
	}
	// Enter inside the modal fires the single commit point → applyNow → applyResultMsg.
	applyCmd := d.step(tea.KeyPressMsg{Code: tea.KeyEnter})
	res := runCmd(applyCmd)
	if _, ok := res.(applyResultMsg); !ok {
		t.Fatalf("driveApply: expected applyResultMsg from the apply Cmd; got %T", res)
	}
	d.step(res)
}

// TestApplyClearsDiffKeepsUndo verifies D-24 + T-05-30: a successful apply (OK>0)
// CLEARS the inline [old][new] diff and latestEdits so the user sees plain rows, while
// the undo batch (undoStore/hasUndo) stays armed — losing the undo on apply is a
// regression.
func TestApplyClearsDiffKeepsUndo(t *testing.T) {
	path := "/x/apply-clear.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
	d.m.searchbar.SetReplacement("QUX")
	d.driveDerive(t)
	if !rowHasRepl(d.m.results) {
		t.Fatalf("precondition: the inline diff should be painted before apply")
	}

	d.driveApply(t, replace.ReplaceDoneMsg{OK: 1})

	if rowHasRepl(d.m.results) {
		t.Fatalf("a successful apply must CLEAR the inline diff (D-24)")
	}
	if d.m.latestEdits != nil {
		t.Fatalf("a successful apply must clear latestEdits (D-24); got %+v", d.m.latestEdits)
	}
	if !d.m.hasUndo {
		t.Fatalf("a successful apply must keep the undo armed (regression guard T-05-30)")
	}
	if d.m.undoStore == nil {
		t.Fatalf("a successful apply must keep undoStore non-nil (regression guard T-05-30)")
	}
}

// TestApplyNoWriteKeepsDiff verifies the OK==0 path: an apply that wrote nothing (all
// skipped/errored) must NOT clear the diff and must NOT arm a new undo — the prior view
// is unchanged.
func TestApplyNoWriteKeepsDiff(t *testing.T) {
	path := "/x/apply-noop.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
	d.m.searchbar.SetReplacement("QUX")
	d.driveDerive(t)

	d.driveApply(t, replace.ReplaceDoneMsg{OK: 0})

	if !rowHasRepl(d.m.results) {
		t.Fatalf("an apply that wrote nothing must keep the diff (OK==0)")
	}
	if d.m.hasUndo {
		t.Fatalf("an apply that wrote nothing must NOT arm an undo (OK==0)")
	}
}

// TestUndoRerunsSearch verifies D-25 + T-05-31: a successful undo (restore
// ReplaceDoneMsg) re-runs the search via the SAME launchSearch path Enter uses (the
// searchEpoch bumps) and consumes the single-use undo batch; once a fresh SummaryMsg +
// derive run through, the [old][new] diff re-renders (the replace field still holds
// text) — back to the pre-apply pending-replace view.
func TestUndoRerunsSearch(t *testing.T) {
	path := "/x/undo-rerun.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
	d.m.searchbar.SetReplacement("QUX")
	d.driveDerive(t)
	d.driveApply(t, replace.ReplaceDoneMsg{OK: 1})
	if rowHasRepl(d.m.results) {
		t.Fatalf("precondition: apply should have cleared the diff (D-24)")
	}
	if !d.m.hasUndo {
		t.Fatalf("precondition: undo should be armed after apply")
	}

	epochBefore := d.m.searchEpoch

	// Trigger undo: run undoNow to its restore ReplaceDoneMsg and deliver it.
	undoMsg := runCmd(d.m.undoNow())
	if _, ok := undoMsg.(replace.ReplaceDoneMsg); !ok {
		t.Fatalf("undoNow should emit a ReplaceDoneMsg; got %T", undoMsg)
	}
	d.step(undoMsg)

	if d.m.searchEpoch <= epochBefore {
		t.Fatalf("a successful undo must re-run the search (epoch bump); before=%d after=%d", epochBefore, d.m.searchEpoch)
	}
	if d.m.undoStore != nil || d.m.hasUndo {
		t.Fatalf("a successful undo must consume the single-use batch (D-13)")
	}

	// The restored file re-matches; re-seed it under the fresh epoch and drive the
	// search-complete + derive chain so the diff re-paints via reDeriveAfterRun (D-22).
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
	d.m.searchbar.SetReplacement("QUX")
	reDerive := d.step(search.SummaryMsg{Epoch: d.m.searchEpoch, Matches: 1})
	if dd, ok := runCmd(reDerive).(deriveDebounceMsg); ok {
		offLoop := d.step(dd)
		if bm, ok := runCmd(offLoop).(replace.ReplaceBatchMsg); ok {
			d.step(bm)
		}
	}
	if !rowHasRepl(d.m.results) {
		t.Fatalf("the diff must re-render after undo re-runs the search (D-25)")
	}
}

// TestUndoEmptyReplacementStaysPlain verifies D-25/D-18: an undo whose replace field is
// EMPTY at completion still re-runs the search (epoch bumps) but shows plain rows — no
// delete-diff. The re-derive yields nil for an empty replacement.
func TestUndoEmptyReplacementStaysPlain(t *testing.T) {
	path := "/x/undo-empty.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
	d.m.searchbar.SetReplacement("QUX")
	d.driveDerive(t)
	d.driveApply(t, replace.ReplaceDoneMsg{OK: 1})

	epochBefore := d.m.searchEpoch
	// Clear the replacement before the undo completes (D-18 path on re-run).
	d.m.searchbar.SetReplacement("")

	undoMsg := runCmd(d.m.undoNow())
	d.step(undoMsg)

	if d.m.searchEpoch <= epochBefore {
		t.Fatalf("undo must still re-run the search even with an empty replacement; before=%d after=%d", epochBefore, d.m.searchEpoch)
	}

	// Re-seed under the fresh epoch and complete the search: an empty replacement must
	// leave plain rows (reDeriveAfterRun returns nil).
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
	d.m.searchbar.SetReplacement("")
	reDerive := d.step(search.SummaryMsg{Epoch: d.m.searchEpoch, Matches: 1})
	if reDerive != nil {
		t.Fatalf("an empty replacement must not arm a diff-producing derive after undo re-run (D-18)")
	}
	if rowHasRepl(d.m.results) {
		t.Fatalf("an empty replacement after undo must show plain rows (D-18)")
	}
}

// ctrlZ is the focus-independent Ctrl+Z keypress (D-26, revised from Ctrl+U). A real
// terminal Ctrl+Z in Bubble Tea's raw mode (ISIG off) arrives as a key event carrying
// NO Text, so omitting Text makes String() resolve to "ctrl+z" — the form key.Matches
// expects. The app binds it to undo and must NEVER background/suspend on it.
var ctrlZ = tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl}

// TestCtrlZUndoesFromSearchFocus verifies D-26 + T-05-33: Ctrl+Z undoes the last applied
// replace batch even while the SEARCH field is focused (a Ctrl-combo is safe per D-15),
// firing the SAME undoNow → restoreFn seam as the bare `u`, and NEVER returning
// tea.Suspend (the app must not background on Ctrl+Z).
func TestCtrlZUndoesFromSearchFocus(t *testing.T) {
	path := "/x/ctrlz.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
	d.m.searchbar.SetReplacement("QUX")
	d.driveDerive(t)
	d.driveApply(t, replace.ReplaceDoneMsg{OK: 1})
	if !d.m.hasUndo {
		t.Fatalf("precondition: a batch must be armed after apply")
	}

	var restoreCalls int
	d.m.restoreFn = func(undo map[string][]byte) replace.ReplaceDoneMsg {
		restoreCalls++
		return replace.ReplaceDoneMsg{OK: 1}
	}

	d.m.focus = FocusSearchBar // a text field owns input
	cmd := d.step(ctrlZ)
	if cmd == nil {
		t.Fatalf("Ctrl+Z from a focused field must fire the undo Cmd (D-26)")
	}
	msg := runCmd(cmd)
	if _, isSuspend := msg.(tea.SuspendMsg); isSuspend {
		t.Fatalf("Ctrl+Z must NEVER suspend/background the app; it must undo")
	}
	if restoreCalls != 1 {
		t.Fatalf("Ctrl+Z must fire the restore exactly once via undoNow (T-05-33); calls=%d", restoreCalls)
	}

	// The bare `u` typed in the search field must NOT fire the undo — it is literal text.
	// (Re-arm a batch to prove the bare-u path is focus-gated.)
	d.m.undoStore = map[string][]byte{path: []byte("x")}
	d.m.setHasUndo(true)
	restoreCalls = 0
	d.m.focus = FocusSearchBar
	d.step(tea.KeyPressMsg{Code: 'u', Text: "u"})
	if restoreCalls != 0 {
		t.Fatalf("bare u in a focused text field must be literal text, not undo (D-15)")
	}
}

// TestCtrlZInertWithoutBatch verifies D-26 + T-05-32: Ctrl+Z with no batch armed
// (!hasUndo) fires NO restore and NO write — it is inert.
func TestCtrlZInertWithoutBatch(t *testing.T) {
	path := "/x/ctrlz-inert.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
	if d.m.hasUndo {
		t.Fatalf("precondition: no batch should be armed on a fresh driver")
	}

	var restoreCalls int
	d.m.restoreFn = func(undo map[string][]byte) replace.ReplaceDoneMsg {
		restoreCalls++
		return replace.ReplaceDoneMsg{OK: 1}
	}

	d.m.focus = FocusSearchBar
	d.step(ctrlZ)
	if restoreCalls != 0 {
		t.Fatalf("Ctrl+Z with no batch armed must be inert (T-05-32); calls=%d", restoreCalls)
	}
}

// rowHasRepl reports whether any match row in the results pane carries diff data.
func rowHasRepl(r panes.Results) bool {
	return r.HasDiff()
}
