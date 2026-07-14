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

// Wave 3 tests for the Confirm Replace gate (plan 05-03 Task 3 / RPL-05/D-03/RPL-03).
// They drive the root Model directly with the applyFn seam stubbed by a spy so NO
// real disk write occurs. The safety-critical property under test is the confirm
// gate: replace-all opens the modal WITHOUT writing, esc cancels WITHOUT writing,
// and ONLY Enter inside the open confirm modal calls applyFn exactly once
// (T-05-09 — no silent write without consent).

// confirmDriver wraps a Model with the apply seam stubbed by a counting spy.
type confirmDriver struct {
	m          Model
	applyCalls int
	applyArg   []replace.FileEdits
}

func newConfirmDriver(t *testing.T) *confirmDriver {
	t.Helper()
	d := &confirmDriver{}
	m := New(theme.NewStyles(theme.Miami1984()), workspace.Workspace{Folders: []string{"."}}, t.TempDir(), false)
	m.startSearchFn = func(_ context.Context, _ int, _ []string) tea.Cmd { return nil }
	// In-memory read seam so the pre-write snapshot (D-12) captures fixture bytes
	// rather than hitting disk for the synthetic /x/* paths.
	m.readFileFn = func(path string) ([]byte, error) { return []byte("foo bar baz\n"), nil }
	// Spy on apply: count calls + capture the batch; NEVER touch disk.
	m.applyFn = func(files []replace.FileEdits) replace.ReplaceDoneMsg {
		d.applyCalls++
		d.applyArg = files
		return replace.ReplaceDoneMsg{OK: len(files)}
	}
	d.m = m
	d.step(tea.WindowSizeMsg{Width: 120, Height: 40})
	return d
}

func (d *confirmDriver) step(msg tea.Msg) tea.Cmd {
	mm, cmd := d.m.Update(msg)
	d.m = mm.(Model)
	return cmd
}

// seedReplaceStateSimple loads one match row + a single-edit derive result so
// replace-all has an included edit set to gather, then opens the replace field and
// focuses the results pane. The spy applyFn never executes the edit, so a trivial
// well-formed udiff.Edit over the submatch span is sufficient.
func (d *confirmDriver) seedReplaceStateSimple(path, line string, sm search.ByteRange) {
	d.m.results.Reset()
	d.m.results.AddBegin(path)
	d.m.results.AddMatches([]search.Match{{Path: path, LineNumber: 1, Line: line, Submatches: []search.ByteRange{sm}}})
	d.m.results.Finish(1)
	d.m.searchbar.SetQuery("bar")
	d.m.searchbar.SetReplacement("QUX")
	// A derive result the included projection draws from (one edit for the one row).
	d.m.latestEdits = []replace.FileEdits{{
		Path:  path,
		Edits: []udiff.Edit{{Start: sm.Start, End: sm.End, New: "QUX"}},
		Hash:  replace.Hash([]byte(line)),
	}}
	d.m.results.SetDiff(d.m.latestEdits)
	d.m.focus = FocusResults
}

// TestReplaceAllOpensConfirmWithoutWriting asserts the replace-all trigger (Ctrl+R,
// the SOLE trigger per D-23 amended) opens the Confirm Replace modal and that NO write
// (applyFn call) happens before Enter (RPL-05/D-03 — the confirm gate). This is the
// phase's primary data-safety test.
func TestReplaceAllOpensConfirmWithoutWriting(t *testing.T) {
	d := newConfirmDriver(t)
	d.seedReplaceStateSimple("/x/a.go", "foo bar baz", search.ByteRange{Start: 4, End: 7})

	// Ctrl+R is the SOLE replace-all trigger (D-23 amended); results-pane Enter now
	// only previews. Ctrl+R is focus-independent, so it opens the confirm from here.
	d.step(ctrlR)

	if !d.m.confirmOpen() {
		t.Fatalf("Ctrl+R should open the confirm modal")
	}
	if d.applyCalls != 0 {
		t.Fatalf("NO write must occur before Enter; applyFn called %d times", d.applyCalls)
	}
}

// TestResultsEnterPreviewsNotConfirm asserts the D-23-amended behavior: pressing
// Enter on a results MATCH row loads that file into the preview (select-to-preview)
// and does NOT open the confirm modal, even with a non-empty replacement derived. The
// destructive confirm is reachable ONLY via Ctrl+R now.
func TestResultsEnterPreviewsNotConfirm(t *testing.T) {
	path := "/x/a.go"
	d := newConfirmDriver(t)
	d.seedReplaceStateSimple(path, "foo bar baz", search.ByteRange{Start: 4, End: 7})
	// Results-pane Enter/nav is only reachable in results view (the app launches in
	// explorer view, D-01/D-07) — in the live flow a run forces it (D-02).
	d.m.viewMode = viewResults
	// Cursor starts on the file header; one MoveDown lands on the match row.
	d.step(tea.KeyPressMsg{Code: tea.KeyDown})

	cmd := d.step(tea.KeyPressMsg{Code: tea.KeyEnter})

	if d.m.confirmOpen() {
		t.Fatalf("results-pane Enter must NOT open the confirm modal (D-23 amended)")
	}
	if d.applyCalls != 0 {
		t.Fatalf("results-pane Enter must never write; applyFn called %d times", d.applyCalls)
	}
	if cmd == nil {
		t.Fatalf("results-pane Enter on a match row must emit a preview-load Cmd (select-to-preview)")
	}
	if !d.m.hasSelected || d.m.selected.Path != path {
		t.Fatalf("results-pane Enter must select the cursored match for preview; selected=%+v ok=%v", d.m.selected, d.m.hasSelected)
	}
}

// TestEscCancelsConfirmWithoutWriting asserts esc closes the confirm modal and no
// write occurs (RPL-05 — esc cancels, never destroys data silently).
func TestEscCancelsConfirmWithoutWriting(t *testing.T) {
	d := newConfirmDriver(t)
	d.seedReplaceStateSimple("/x/a.go", "foo bar baz", search.ByteRange{Start: 4, End: 7})
	d.step(ctrlR) // open confirm (D-23 amended: Ctrl+R is the sole trigger)

	d.step(tea.KeyPressMsg{Code: tea.KeyEsc})

	if d.m.confirmOpen() {
		t.Fatalf("esc should close the confirm modal")
	}
	if d.applyCalls != 0 {
		t.Fatalf("esc must cancel with NO write; applyFn called %d times", d.applyCalls)
	}
}

// TestEnterInConfirmAppliesOnce asserts that Enter inside the open confirm modal
// fires apply exactly once (the single commit point) with the included edit set.
func TestEnterInConfirmAppliesOnce(t *testing.T) {
	path := "/x/a.go"
	d := newConfirmDriver(t)
	d.seedReplaceStateSimple(path, "foo bar baz", search.ByteRange{Start: 4, End: 7})
	d.step(ctrlR) // open confirm (D-23 amended: Ctrl+R is the sole trigger)

	// Enter inside the confirm modal commits → applyFn Cmd.
	cmd := d.step(tea.KeyPressMsg{Code: tea.KeyEnter})
	msg := runCmd(cmd)

	if d.applyCalls != 1 {
		t.Fatalf("Enter in confirm should call applyFn exactly once; got %d", d.applyCalls)
	}
	if len(d.applyArg) != 1 || d.applyArg[0].Path != path {
		t.Fatalf("apply should receive the included edit set for %s; got %+v", path, d.applyArg)
	}
	// The apply Cmd now emits an applyResultMsg wrapping the engine ReplaceDoneMsg
	// plus the pre-write snapshot (D-12); the raw ReplaceDoneMsg is reserved for the
	// undo-restore completion.
	res, ok := msg.(applyResultMsg)
	if !ok {
		t.Fatalf("apply Cmd should emit an applyResultMsg; got %T", msg)
	}
	// Deliver the result msg → status line copy names undo, and the undo batch arms.
	d.step(res)
	if d.m.statusMsg == "" {
		t.Fatalf("apply success should set a status notice")
	}
	if !d.m.hasUndo {
		t.Fatalf("a successful apply should arm the undo batch (D-12/D-13)")
	}
}

// TestConfirmModalCapturesKeys asserts the confirm modal swallows ordinary keys
// (e.g. a bare letter) without leaking to the panes and without writing.
func TestConfirmModalCapturesKeys(t *testing.T) {
	d := newConfirmDriver(t)
	d.seedReplaceStateSimple("/x/a.go", "foo bar baz", search.ByteRange{Start: 4, End: 7})
	d.step(ctrlR) // open confirm (D-23 amended: Ctrl+R is the sole trigger)

	d.step(tea.KeyPressMsg{Code: 'j', Text: "j"})

	if !d.m.confirmOpen() {
		t.Fatalf("a non-action key must not close the confirm modal")
	}
	if d.applyCalls != 0 {
		t.Fatalf("a captured key must not trigger a write")
	}
}
