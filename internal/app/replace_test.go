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
	d.m.applyFn = func(files []replace.FileEdits) replace.ReplaceDoneMsg {
		// Mirror the real ApplyBatch: a successful write reports the written paths so the
		// D-24 post-apply collapse has its affected-file set. When the caller did not set
		// Written explicitly, default it to every applied file's path (OK>0).
		if done.OK > 0 && len(done.Written) == 0 {
			for _, fe := range files {
				done.Written = append(done.Written, fe.Path)
			}
		}
		return done
	}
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

// TestApplyCollapsesToPathsKeepsUndo verifies D-24 (refined) + T-05-30: a successful
// apply (OK>0) COLLAPSES the results to the affected FILE PATHS ONLY — the per-line
// [old][new] diff/context rows are gone (rowHasRepl false), the affected path is present
// as a selectable summary row, latestEdits is cleared, and the undo batch
// (undoStore/hasUndo) stays armed — losing the undo on apply is a regression.
func TestApplyCollapsesToPathsKeepsUndo(t *testing.T) {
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
		t.Fatalf("a successful apply must remove the per-line inline diff (D-24)")
	}
	// The results must now hold the affected file path as a summary row — and ONLY that.
	applied := d.m.results.AppliedPaths()
	if len(applied) != 1 || applied[0] != path {
		t.Fatalf("a successful apply must collapse to the affected file paths (D-24); got %v", applied)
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

	// Selecting the affected path row drives the existing preview-load seam: Enter on the
	// results pane must emit a preview load Cmd for that path (D-24 inspect-the-replaced-file).
	d.m.focus = FocusResults
	loadCmd := d.step(tea.KeyPressMsg{Code: tea.KeyEnter})
	if loadCmd == nil {
		t.Fatalf("selecting an affected path row must emit a preview-load Cmd (D-24)")
	}
	if !d.m.hasSelected || d.m.selected.Path != path {
		t.Fatalf("selecting a path row must drive selectAndLoad with that path (D-24); selected=%+v", d.m.selected)
	}
}

// TestPostApplyFocusMovesToResults is the FIX-3 root-cause guard: a successful apply is
// triggered by Ctrl+R, which is most often pressed while the SEARCH BAR is focused. After
// the post-apply collapse to the affected-paths list, focus must move to the RESULTS pane
// so the arrow keys navigate the visible path list — leaving focus on the search bar drove
// the searchbar sub-focus cycle instead, which the user read as "arrows flipped" in the
// post-apply state.
func TestPostApplyFocusMovesToResults(t *testing.T) {
	path := "/x/focus-move.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
	d.m.searchbar.SetReplacement("QUX")
	d.driveDerive(t)
	// driveApply opens the confirm via Ctrl+R from FocusSearchBar and commits.
	d.driveApply(t, replace.ReplaceDoneMsg{OK: 1})

	if !d.m.results.PostApply() {
		t.Fatalf("precondition: a successful apply must enter the post-apply summary state")
	}
	if d.m.focus != FocusResults {
		t.Fatalf("a successful apply must move focus to the results pane so arrows navigate the applied paths (FIX 3); focus=%v", d.m.focus)
	}
}

// TestAppliedArrowKeysNotInverted is the FIX-3 regression guard: in the post-apply
// summary state (stateApplied, the file-paths-only view from D-24) the arrow keys must
// move the cursor in the NATURAL direction — DOWN advances toward LATER path rows and UP
// retreats toward EARLIER ones, consistent with the normal results state. A regression
// made arrows behave wrong only in stateApplied (focus stayed on the search bar so ↑/↓
// drove the sub-focus cycle). The test drives the FULL app key path (handleKey →
// FocusResults → MoveDown/MoveUp) over a multi-row applied summary and asserts the
// selected path advances/retreats correctly (not flipped).
func TestAppliedArrowKeysNotInverted(t *testing.T) {
	d := newReplaceDriver(t, nil)
	paths := []string{"/x/a.go", "/x/b.go", "/x/c.go"}
	d.m.results.SetAppliedFiles(paths)
	if !d.m.results.PostApply() {
		t.Fatalf("precondition: SetAppliedFiles must enter the post-apply summary state")
	}
	d.m.focus = FocusResults

	sel := func() string {
		p, ok := d.m.results.SelectedPath()
		if !ok {
			t.Fatalf("the cursor must sit on an applied path row in stateApplied")
		}
		return p
	}

	// Cursor starts on the first row.
	if got := sel(); got != paths[0] {
		t.Fatalf("post-apply cursor must start on the first path; got %q", got)
	}

	// DOWN advances toward LATER rows (a → b → c) — never inverted.
	d.step(tea.KeyPressMsg{Code: tea.KeyDown})
	if got := sel(); got != paths[1] {
		t.Fatalf("DOWN must advance to the next (later) path; got %q want %q (arrows inverted?)", got, paths[1])
	}
	d.step(tea.KeyPressMsg{Code: tea.KeyDown})
	if got := sel(); got != paths[2] {
		t.Fatalf("a second DOWN must advance to the last path; got %q want %q (arrows inverted?)", got, paths[2])
	}

	// UP retreats toward EARLIER rows (c → b → a) — never inverted.
	d.step(tea.KeyPressMsg{Code: tea.KeyUp})
	if got := sel(); got != paths[1] {
		t.Fatalf("UP must retreat to the previous (earlier) path; got %q want %q (arrows inverted?)", got, paths[1])
	}
	d.step(tea.KeyPressMsg{Code: tea.KeyUp})
	if got := sel(); got != paths[0] {
		t.Fatalf("a second UP must retreat to the first path; got %q want %q (arrows inverted?)", got, paths[0])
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

// --- D-27 live debounced search (plan 05-09 Task 2) -----------------------------
//
// These mirror the scheduleSave/scheduleDerive debounce template EXACTLY: a query/
// glob keystroke (and a toggle/scope change) ARMS a searchDebounceMsg tick (a search-
// token bump) without launching immediately; the tick then runs through the EXISTING
// afterControlChange → launchSearch path (one engine), bumping searchEpoch + cancelling
// the in-flight ctx. Enter still forces an immediate search. An empty query launches no
// rg run. A non-empty replacement re-derives the diff via the existing reDeriveAfterRun.

// TestQueryKeystrokeArmsSearchDebounce (D-27): a printable query keystroke arms the
// search debounce (searchToken bumps, a searchDebounceMsg tick is produced) and does
// NOT launch immediately (searchEpoch unchanged on the keystroke).
func TestQueryKeystrokeArmsSearchDebounce(t *testing.T) {
	path := "/x/q.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}}) // sets query "bar", scope "." non-empty

	tokBefore := d.m.searchToken
	epochBefore := d.m.searchEpoch

	cmd := d.step(keyRune('z')) // a printable query keystroke (SubQuery is the default sub-focus)

	if d.m.searchToken != tokBefore+1 {
		t.Fatalf("a query keystroke must arm the search debounce; searchToken before=%d after=%d (want +1)", tokBefore, d.m.searchToken)
	}
	if d.m.searchEpoch != epochBefore {
		t.Fatalf("a query keystroke must NOT launch immediately; searchEpoch before=%d after=%d (want unchanged — debounced)", epochBefore, d.m.searchEpoch)
	}
	if !batchProduces(cmd, func(msg tea.Msg) bool {
		sd, ok := msg.(searchDebounceMsg)
		return ok && sd.token == d.m.searchToken
	}) {
		t.Fatalf("the returned cmd batch must include a searchDebounceMsg tick with the just-bumped token %d", d.m.searchToken)
	}
}

// TestSearchDebounceLaunches (D-27 / T-05-27): delivering the live searchDebounceMsg
// launches the search (searchEpoch bumps, inFlight true) through the existing path; a
// STALE searchDebounceMsg (a token behind) is dropped — no second launch.
func TestSearchDebounceLaunches(t *testing.T) {
	path := "/x/launch.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})

	d.step(keyRune('z')) // arm the debounce (searchToken -> live value)
	live := d.m.searchToken
	epochBefore := d.m.searchEpoch

	// Deliver the LIVE tick: the debounced launch runs.
	d.step(searchDebounceMsg{token: live})
	if d.m.searchEpoch != epochBefore+1 {
		t.Fatalf("the live searchDebounceMsg must launch the search; searchEpoch before=%d after=%d (want +1)", epochBefore, d.m.searchEpoch)
	}
	if !d.m.inFlight {
		t.Fatalf("a debounced launch must set inFlight true")
	}

	// Deliver a STALE tick (a token behind): it must be dropped — no second launch.
	epochAfterLive := d.m.searchEpoch
	d.step(searchDebounceMsg{token: live - 1})
	if d.m.searchEpoch != epochAfterLive {
		t.Fatalf("a stale searchDebounceMsg must be dropped (T-05-27); searchEpoch moved %d -> %d", epochAfterLive, d.m.searchEpoch)
	}
}

// TestToggleAndGlobChangeArmDebounce (D-27 / T-05-27): flipping a toggle (alt+r) and
// editing the include glob each ARM the search debounce (a searchDebounceMsg tick is
// produced) rather than launching synchronously on the keystroke.
func TestToggleAndGlobChangeArmDebounce(t *testing.T) {
	t.Run("toggle arms debounce", func(t *testing.T) {
		path := "/x/tog.go"
		d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
		d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})

		tokBefore := d.m.searchToken
		epochBefore := d.m.searchEpoch
		mdl, cmd := d.m.handleSearchBarKey(tea.KeyPressMsg{Code: 'r', Mod: tea.ModAlt}) // alt+r toggle regex
		d.m = mdl.(Model)

		if d.m.searchToken != tokBefore+1 {
			t.Fatalf("a toggle flip must arm the search debounce; searchToken before=%d after=%d", tokBefore, d.m.searchToken)
		}
		if d.m.searchEpoch != epochBefore {
			t.Fatalf("a toggle flip must NOT launch immediately; searchEpoch before=%d after=%d", epochBefore, d.m.searchEpoch)
		}
		if !batchProduces(cmd, func(msg tea.Msg) bool {
			sd, ok := msg.(searchDebounceMsg)
			return ok && sd.token == d.m.searchToken
		}) {
			t.Fatalf("a toggle flip must produce a searchDebounceMsg tick")
		}
	})

	t.Run("glob edit arms debounce", func(t *testing.T) {
		path := "/x/glob.go"
		d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
		d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
		d.m.searchbar.SetSubFocusForTest(panes.SubInclude) // focus the include glob field

		tokBefore := d.m.searchToken
		epochBefore := d.m.searchEpoch
		mdl, cmd := d.m.handleSearchBarKey(keyRune('g')) // type into the include glob
		d.m = mdl.(Model)

		if d.m.searchToken != tokBefore+1 {
			t.Fatalf("a glob keystroke must arm the search debounce; searchToken before=%d after=%d", tokBefore, d.m.searchToken)
		}
		if d.m.searchEpoch != epochBefore {
			t.Fatalf("a glob keystroke must NOT launch immediately (debounced now, not per-keystroke); searchEpoch before=%d after=%d", epochBefore, d.m.searchEpoch)
		}
		if !batchProduces(cmd, func(msg tea.Msg) bool {
			sd, ok := msg.(searchDebounceMsg)
			return ok && sd.token == d.m.searchToken
		}) {
			t.Fatalf("a glob keystroke must produce a searchDebounceMsg tick")
		}
	})
}

// TestEnterForcesImmediateSearch (D-27): Enter in the search field still forces an
// IMMEDIATE search (searchEpoch bumps synchronously, inFlight true) — the debounce
// never suppresses an explicit submit.
func TestEnterForcesImmediateSearch(t *testing.T) {
	path := "/x/enter.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})

	epochBefore := d.m.searchEpoch
	d.step(tea.KeyPressMsg{Code: tea.KeyEnter})

	if d.m.searchEpoch != epochBefore+1 {
		t.Fatalf("Enter must force an IMMEDIATE search; searchEpoch before=%d after=%d (want +1, no debounce wait)", epochBefore, d.m.searchEpoch)
	}
	if !d.m.inFlight {
		t.Fatalf("Enter must launch immediately (inFlight true)")
	}
}

// TestEmptyQueryClearsNoRun (D-27 / T-05-28): an EMPTY query never launches an rg run
// — neither on the keystroke nor when the armed debounce fires — and the results show
// the empty/plain state (no full-tree scan).
func TestEmptyQueryClearsNoRun(t *testing.T) {
	d := newReplaceDriver(t, nil)
	d.m.searchbar.SetQuery("") // empty query
	d.m.searchbar.SetSubFocusForTest(panes.SubQuery)

	epochBefore := d.m.searchEpoch
	cmd := d.step(keyRune(' ')) // a keystroke that leaves the (trimmed) query empty

	if d.m.searchEpoch != epochBefore {
		t.Fatalf("an empty-query keystroke must not launch; searchEpoch before=%d after=%d", epochBefore, d.m.searchEpoch)
	}

	// Even firing the armed debounce must NOT launch (afterControlChange short-circuits
	// on an empty query — no rg, no full-tree scan).
	if batchProduces(cmd, func(msg tea.Msg) bool { _, ok := msg.(searchDebounceMsg); return ok }) {
		d.step(searchDebounceMsg{token: d.m.searchToken})
	}
	if d.m.searchEpoch != epochBefore {
		t.Fatalf("firing the debounce with an empty query must NOT launch a run (T-05-28); searchEpoch=%d want %d", d.m.searchEpoch, epochBefore)
	}
	if d.m.inFlight {
		t.Fatalf("an empty query must never put a search in flight")
	}
}

// TestDebouncedRunReDerivesDiff (D-27 + D-22): a debounced run that completes (a fresh
// SummaryMsg on the live searchEpoch) re-derives the [old][new] diff via the existing
// reDeriveAfterRun when the replace field holds text.
func TestDebouncedRunReDerivesDiff(t *testing.T) {
	path := "/x/rederive.go"
	d := newReplaceDriver(t, map[string][]byte{path: []byte("foo bar baz\n")})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})
	d.m.searchbar.SetReplacement("QUX")

	// Arm + fire the debounce so the search launches on a fresh epoch. launchSearch
	// Reset()s the results (as a real re-run does), so re-stream the match the way rg
	// would before the run completes.
	d.step(keyRune('z'))
	d.step(searchDebounceMsg{token: d.m.searchToken})
	d.seedMatch(path, "foo bar baz", []search.ByteRange{{Start: 4, End: 7}})

	// The debounced run completes via the SAME SummaryMsg path → reDeriveAfterRun re-arms
	// the derive (D-22). Drive that derive chain and assert the diff re-renders.
	reDerive := d.step(search.SummaryMsg{Epoch: d.m.searchEpoch, Matches: 1})
	dbMsg := runCmd(reDerive)
	dd, ok := dbMsg.(deriveDebounceMsg)
	if !ok {
		t.Fatalf("a debounced run with a non-empty replacement must re-arm the derive (D-22); got %T", dbMsg)
	}
	offLoop := d.step(dd)
	batch := runCmd(offLoop)
	bm, ok := batch.(replace.ReplaceBatchMsg)
	if !ok {
		t.Fatalf("the re-armed derive should emit a ReplaceBatchMsg; got %T", batch)
	}
	d.step(bm)
	if !rowHasRepl(d.m.results) {
		t.Fatalf("a debounced run must re-derive the inline diff with a non-empty replacement (D-27/D-22)")
	}
}

// batchProduces runs a (possibly batched) tea.Cmd and reports whether any produced
// message satisfies pred. It recurses one level into tea.BatchMsg so a tea.Batch of
// (typeCmd, searchDebounceTick, save) is searched for the debounce tick.
func batchProduces(cmd tea.Cmd, pred func(tea.Msg) bool) bool {
	if cmd == nil {
		return false
	}
	msg := cmd()
	if bm, ok := msg.(tea.BatchMsg); ok {
		for _, c := range bm {
			if c == nil {
				continue
			}
			if pred(c()) {
				return true
			}
		}
		return false
	}
	return pred(msg)
}

// rowHasRepl reports whether any match row in the results pane carries diff data.
func rowHasRepl(r panes.Results) bool {
	return r.HasDiff()
}
