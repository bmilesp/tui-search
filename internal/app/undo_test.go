package app

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	udiff "github.com/aymanbagabas/go-udiff"

	"tui-search/internal/replace"
	"tui-search/internal/search"
	"tui-search/internal/theme"
	"tui-search/internal/workspace"
)

// Wave 4 tests for the app-level undo wiring (plan 05-04 Task 2 / RPL-06/D-12/D-13/
// D-15). They drive the root Model directly with the apply + restore seams stubbed by
// counting spies so NO real disk write occurs. The safety/routing properties under
// test are: a successful apply ARMS the in-memory undo batch and captures the
// pre-write snapshot (D-12); `u` over a NON-INPUT pane fires the restore exactly once
// and consumes the batch (D-13); `u` typed in a focused TEXT FIELD is literal input
// and NEVER undoes (D-15); and a second apply REPLACES the undo batch (single-level).

// undoDriver wraps a Model with the apply + restore seams stubbed by spies. The read
// seam is in-memory so the pre-write snapshot reflects fixture bytes with no disk I/O.
type undoDriver struct {
	m            Model
	applyCalls   int
	restoreCalls int
	restoreArg   map[string][]byte
	files        map[string][]byte
}

func newUndoDriver(t *testing.T) *undoDriver {
	t.Helper()
	d := &undoDriver{files: map[string][]byte{}}
	m := New(theme.NewStyles(theme.Miami1984()), workspace.Workspace{Folders: []string{"."}}, t.TempDir(), false)
	m.startSearchFn = func(_ context.Context, _ int, _ []string) tea.Cmd { return nil }
	m.readFileFn = func(path string) ([]byte, error) {
		if b, ok := d.files[path]; ok {
			return b, nil
		}
		return nil, errNotFound
	}
	// Spy on apply: count + report OK so the undo batch arms; NEVER touch disk.
	m.applyFn = func(files []replace.FileEdits) replace.ReplaceDoneMsg {
		d.applyCalls++
		return replace.ReplaceDoneMsg{OK: len(files)}
	}
	// Spy on restore: count + capture the snapshot it was handed; NEVER touch disk.
	m.restoreFn = func(undo map[string][]byte) replace.ReplaceDoneMsg {
		d.restoreCalls++
		d.restoreArg = undo
		return replace.ReplaceDoneMsg{OK: len(undo)}
	}
	d.m = m
	d.step(tea.WindowSizeMsg{Width: 120, Height: 40})
	return d
}

func (d *undoDriver) step(msg tea.Msg) tea.Cmd {
	mm, cmd := d.m.Update(msg)
	d.m = mm.(Model)
	return cmd
}

// applyBatch seeds one match row + a derive result for path/line, opens the confirm
// modal via Ctrl+R (the SOLE replace-all trigger, D-23 amended), and commits with Enter
// — running the apply Cmd to completion and delivering its applyResultMsg so the undo
// batch arms. content is the fixture the read seam returns (the snapshot source).
func (d *undoDriver) applyBatch(path, line, content string, sm search.ByteRange) {
	d.files[path] = []byte(content)
	d.m.results.Reset()
	d.m.results.AddBegin(path)
	d.m.results.AddMatches([]search.Match{{Path: path, LineNumber: 1, Line: line, Submatches: []search.ByteRange{sm}}})
	d.m.results.Finish(1)
	d.m.searchbar.SetQuery("bar")
	d.m.searchbar.SetReplacement("QUX")
	d.m.latestEdits = []replace.FileEdits{{
		Path:  path,
		Edits: []udiff.Edit{{Start: sm.Start, End: sm.End, New: "QUX"}},
		Hash:  replace.Hash([]byte(content)),
	}}
	d.m.results.SetDiff(d.m.latestEdits)
	d.m.focus = FocusResults

	d.step(ctrlR)                                      // open confirm (D-23 amended: Ctrl+R sole trigger)
	cmd := d.step(tea.KeyPressMsg{Code: tea.KeyEnter}) // commit → apply Cmd
	d.step(runCmd(cmd))                                // deliver applyResultMsg → arm undo
}

// TestApplyArmsUndoWithSnapshot asserts a successful apply ARMS the undo batch
// (hasUndo) and captures the pre-write snapshot bytes for each included path (D-12).
func TestApplyArmsUndoWithSnapshot(t *testing.T) {
	d := newUndoDriver(t)
	d.applyBatch("/x/a.go", "foo bar baz", "foo bar baz\n", search.ByteRange{Start: 4, End: 7})

	if !d.m.hasUndo {
		t.Fatalf("a successful apply must arm the undo batch (D-12/D-13)")
	}
	got, ok := d.m.undoStore["/x/a.go"]
	if !ok {
		t.Fatalf("the undo store must hold the snapshot for the applied path")
	}
	if string(got) != "foo bar baz\n" {
		t.Fatalf("snapshot must be the pre-write ORIGINAL bytes; got %q", got)
	}
}

// TestUndoOverNonInputPaneRestoresOnce asserts Ctrl+Z over a NON-INPUT pane (results)
// fires the restore exactly once with the armed snapshot, reports the undone status,
// and CONSUMES the batch (single-use — D-13). D-26: Ctrl+Z is now the SOLE undo key (the
// bare `u` undo is removed), so this exercises the surviving undo path over a non-input pane.
func TestUndoOverNonInputPaneRestoresOnce(t *testing.T) {
	d := newUndoDriver(t)
	d.applyBatch("/x/a.go", "foo bar baz", "foo bar baz\n", search.ByteRange{Start: 4, End: 7})

	d.m.focus = FocusResults // a non-input pane holds focus
	cmd := d.step(ctrlZ)     // D-26: ctrl+z is the sole undo
	d.step(runCmd(cmd))      // deliver the restore ReplaceDoneMsg

	if d.restoreCalls != 1 {
		t.Fatalf("ctrl+z over a non-input pane must restore exactly once; got %d", d.restoreCalls)
	}
	if _, ok := d.restoreArg["/x/a.go"]; !ok {
		t.Fatalf("restore must receive the armed snapshot for the applied path")
	}
	if d.m.statusMsg != "undone — restored 1 file" {
		t.Fatalf("undo status copy mismatch; got %q", d.m.statusMsg)
	}
	if d.m.hasUndo || d.m.undoStore != nil {
		t.Fatalf("undo must be CONSUMED after a restore (single-use, D-13)")
	}

	// A second ctrl+z with no batch armed is inert — no further restore.
	d.step(ctrlZ)
	if d.restoreCalls != 1 {
		t.Fatalf("ctrl+z with no armed batch must not restore again; got %d", d.restoreCalls)
	}
}

// TestBareUNoLongerUndoes asserts D-26: the bare `u` undo binding is REMOVED. A bare `u`
// over the results pane does NOTHING (restoreCalls stays 0) and leaves the batch ARMED —
// ctrl+z is the sole undo.
func TestBareUNoLongerUndoes(t *testing.T) {
	d := newUndoDriver(t)
	d.applyBatch("/x/a.go", "foo bar baz", "foo bar baz\n", search.ByteRange{Start: 4, End: 7})

	d.m.focus = FocusResults // a non-input pane holds focus
	cmd := d.step(tea.KeyPressMsg{Code: 'u', Text: "u"})
	d.step(runCmd(cmd)) // deliver any emitted message (none should restore)

	if d.restoreCalls != 0 {
		t.Fatalf("a bare `u` over the results pane must NOT undo (D-26); restore called %d", d.restoreCalls)
	}
	if !d.m.hasUndo {
		t.Fatalf("a bare `u` must leave the undo batch armed (D-26 — ctrl+z is the sole undo)")
	}
}

// TestUndoLiteralInTextFieldDoesNotUndo asserts `u` typed while a TEXT FIELD owns
// input is literal text and NEVER fires the undo (D-15 focus routing). The replace
// field receives the `u` character and the batch stays armed.
func TestUndoLiteralInTextFieldDoesNotUndo(t *testing.T) {
	d := newUndoDriver(t)
	d.applyBatch("/x/a.go", "foo bar baz", "foo bar baz\n", search.ByteRange{Start: 4, End: 7})

	// Focus the search bar and sub-focus the replace field so `u` is literal input.
	d.m.focus = FocusSearchBar
	d.m.searchbar.FocusReplace()
	before := d.m.searchbar.Replacement()

	d.step(tea.KeyPressMsg{Code: 'u', Text: "u"})

	if d.restoreCalls != 0 {
		t.Fatalf("`u` in a focused text field must NOT undo (D-15); restore called %d", d.restoreCalls)
	}
	if !d.m.hasUndo {
		t.Fatalf("a literal `u` must leave the undo batch armed")
	}
	if d.m.searchbar.Replacement() != before+"u" {
		t.Fatalf("`u` in the replace field must be typed literally; got %q", d.m.searchbar.Replacement())
	}
}

// TestSecondApplyReplacesUndoBatch asserts undo is SINGLE-LEVEL (D-13): a second
// apply REPLACES the first batch's snapshot, so `u` undoes only the second batch.
func TestSecondApplyReplacesUndoBatch(t *testing.T) {
	d := newUndoDriver(t)
	d.applyBatch("/x/first.go", "foo bar baz", "first original\n", search.ByteRange{Start: 4, End: 7})
	if _, ok := d.m.undoStore["/x/first.go"]; !ok {
		t.Fatalf("first apply should arm the first batch")
	}

	// A second, different batch replaces the undo store wholesale (single-level).
	d.applyBatch("/x/second.go", "foo bar baz", "second original\n", search.ByteRange{Start: 4, End: 7})

	if _, ok := d.m.undoStore["/x/first.go"]; ok {
		t.Fatalf("a second apply must REPLACE the prior undo batch, not accumulate it (D-13)")
	}
	got, ok := d.m.undoStore["/x/second.go"]
	if !ok {
		t.Fatalf("the undo store must hold ONLY the second batch after a second apply")
	}
	if string(got) != "second original\n" {
		t.Fatalf("second batch snapshot mismatch; got %q", got)
	}

	// ctrl+z now restores the second batch only (D-26: sole undo).
	d.m.focus = FocusResults
	cmd := d.step(ctrlZ)
	d.step(runCmd(cmd))
	if _, ok := d.restoreArg["/x/second.go"]; !ok || len(d.restoreArg) != 1 {
		t.Fatalf("undo must restore ONLY the second batch (single-level, D-13); got %+v", d.restoreArg)
	}
}
