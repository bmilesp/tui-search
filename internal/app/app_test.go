package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	teatest "github.com/charmbracelet/x/exp/teatest/v2"

	"tui-search/internal/search"
	"tui-search/internal/theme"
	"tui-search/internal/workspace"
)

// Wave 0 RED tests for SC-1 (3-pane render), SC-2 (focus cycle), SC-3 (layout
// split). They drive the root Model via teatest/v2 (the /v2 harness — the bare
// teatest imports v1 Bubble Tea and will not compile against View() tea.View).
//
// These FAIL until plan 03 implements layout, render, and the focus FSM: today
// New() returns an empty Model whose View() renders "" and whose Update() is a
// no-op, so none of the assertions below can pass.

func newTestModel(t *testing.T) *teatest.TestModel {
	t.Helper()
	m := New(theme.NewStyles(theme.Miami1984()), workspace.Default(), t.TempDir(), false)
	return teatest.NewTestModel(t, m, teatest.WithInitialTermSize(120, 40))
}

// --- Phase 4 helpers ------------------------------------------------------

// spySave is a thread-safe saveFn spy: it counts calls and records the last
// Workspace snapshot without touching disk (mirrors the startSearchFn seam).
type spySave struct {
	mu    sync.Mutex
	calls int
	last  workspace.Workspace
	err   error
}

func (s *spySave) fn(_ string, ws workspace.Workspace) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	s.last = ws
	return s.err
}

func (s *spySave) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

// newUnitModel builds a Model with a save spy and a no-op startSearch spy
// injected so no disk write and no real rg subprocess occur. It returns the
// model plus the two spies.
func newUnitModel(t *testing.T) (Model, *spySave, *int) {
	t.Helper()
	m := New(theme.NewStyles(theme.Miami1984()), workspace.Default(), t.TempDir(), false)
	save := &spySave{}
	m.saveFn = save.fn
	var searchCalls int
	m.startSearchFn = func(_ context.Context, _ int, _ []string) tea.Cmd {
		searchCalls++
		return nil
	}
	return m, save, &searchCalls
}

// drainCmd executes a tea.Cmd to completion, feeding any resulting message back
// into the model's Update, and recursively running batched/sequenced sub-Cmds
// so a saveNow closure (which writes via the spy) actually runs in the test.
func drainCmd(m tea.Model, cmd tea.Cmd) tea.Model {
	if cmd == nil {
		return m
	}
	msg := cmd()
	return applyMsg(m, msg)
}

func applyMsg(m tea.Model, msg tea.Msg) tea.Model {
	switch v := msg.(type) {
	case nil:
		return m
	case tea.BatchMsg:
		for _, c := range v {
			m = drainCmd(m, c)
		}
		return m
	case tea.QuitMsg:
		return m // quit is a no-op in unit tests
	default:
		nm, cmd := m.Update(msg)
		return drainCmd(nm, cmd)
	}
}

// keyRune builds a printable single-rune key press (literal text).
func keyRune(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

// newRestoreModel builds a Model seeded from a populated Workspace with the save
// + startSearch spies injected, so restore-on-launch behavior is asserted with no
// disk write and no real rg subprocess.
func newRestoreModel(t *testing.T, ws workspace.Workspace, corrupt bool) (Model, *spySave, *int) {
	t.Helper()
	m := New(theme.NewStyles(theme.Miami1984()), ws, t.TempDir(), corrupt)
	save := &spySave{}
	m.saveFn = save.fn
	var searchCalls int
	m.startSearchFn = func(_ context.Context, _ int, _ []string) tea.Cmd {
		searchCalls++
		return nil
	}
	return m, save, &searchCalls
}

// TestRestoreSearchState: New seeded with a populated LastSearch restores the
// searchbar query, the include/exclude globs, and the case/word/regex toggles
// (D-06). A false toggle in LastSearch leaves the searchbar default (false).
func TestRestoreSearchState(t *testing.T) {
	ws := workspace.Default()
	ws.LastSearch = workspace.LastSearch{
		Query:    "foo",
		Includes: []string{"*.go"},
		Excludes: []string{"vendor/"},
		Case:     true,
		Word:     false,
		Regex:    true,
	}

	m, _, _ := newRestoreModel(t, ws, false)

	if got := m.searchbar.Query(); got != "foo" {
		t.Fatalf("restored query = %q, want %q", got, "foo")
	}
	if !m.searchbar.CaseSensitive() {
		t.Fatalf("restored CaseSensitive = false, want true (D-06)")
	}
	if m.searchbar.WholeWord() {
		t.Fatalf("restored WholeWord = true, want false (D-06)")
	}
	if !m.searchbar.Regex() {
		t.Fatalf("restored Regex = false, want true (D-06)")
	}
	if inc := m.searchbar.Includes(); len(inc) != 1 || inc[0] != "*.go" {
		t.Fatalf("restored Includes = %v, want [*.go]", inc)
	}
	if exc := m.searchbar.Excludes(); len(exc) != 1 || exc[0] != "vendor/" {
		t.Fatalf("restored Excludes = %v, want [vendor/]", exc)
	}
}

// TestRestoreAutoRun: Init() auto-runs the restored search (startSearchFn spy
// fires) ONLY when folders AND a non-empty query both exist; with empty folders
// OR an empty query Init() returns nil and the spy does NOT fire (D-07).
func TestRestoreAutoRun(t *testing.T) {
	dir := t.TempDir()

	t.Run("folders + query → auto-run", func(t *testing.T) {
		ws := workspace.Default()
		ws.Folders = []string{dir}
		ws.LastSearch.Query = "needle"
		m, _, searchCalls := newRestoreModel(t, ws, false)

		cmd := m.Init()
		drainCmd(m, cmd)
		if *searchCalls != 1 {
			t.Fatalf("Init auto-run fired %d searches, want 1 (folders+query, D-07)", *searchCalls)
		}
	})

	t.Run("empty folders → no auto-run", func(t *testing.T) {
		ws := workspace.Default() // empty Folders
		ws.LastSearch.Query = "needle"
		m, _, searchCalls := newRestoreModel(t, ws, false)

		cmd := m.Init()
		drainCmd(m, cmd)
		if *searchCalls != 0 {
			t.Fatalf("Init fired %d searches with empty folders, want 0 (D-07)", *searchCalls)
		}
	})

	t.Run("empty query → no auto-run", func(t *testing.T) {
		ws := workspace.Default()
		ws.Folders = []string{dir} // folders but no query
		m, _, searchCalls := newRestoreModel(t, ws, false)

		cmd := m.Init()
		drainCmd(m, cmd)
		if *searchCalls != 0 {
			t.Fatalf("Init fired %d searches with empty query, want 0 (D-07)", *searchCalls)
		}
	})
}

// TestRestoreReplaceText (D-28): New seeded with a populated LastSearch restores
// BOTH the query and the replace-field text into the searchbar (the replace text is
// stored verbatim, D-01). This is the new restore-context the D-28 launch flow seeds.
func TestRestoreReplaceText(t *testing.T) {
	dir := t.TempDir()
	ws := workspace.Default()
	ws.Folders = []string{dir}
	ws.LastSearch.Query = "foo"
	ws.LastSearch.Replace = "BAR"

	m, _, _ := newRestoreModel(t, ws, false)

	if got := m.searchbar.Query(); got != "foo" {
		t.Fatalf("restored query = %q, want %q (D-28)", got, "foo")
	}
	if got := m.searchbar.Replacement(); got != "BAR" {
		t.Fatalf("restored replace = %q, want %q (D-28)", got, "BAR")
	}
}

// TestRestoreReplaceAutoRunsSearch (D-28): launch with a persisted query+replace
// restores BOTH fields and auto-runs the search exactly once (the startSearch spy
// fires). The auto-run flows through the existing Init guard (len(paths)>0 && query!="").
func TestRestoreReplaceAutoRunsSearch(t *testing.T) {
	dir := t.TempDir()
	ws := workspace.Default()
	ws.Folders = []string{dir}
	ws.LastSearch.Query = "foo"
	ws.LastSearch.Replace = "BAR"
	m, _, searchCalls := newRestoreModel(t, ws, false)

	if m.searchbar.Replacement() != "BAR" {
		t.Fatalf("pre-Init restored replace = %q, want %q", m.searchbar.Replacement(), "BAR")
	}
	cmd := m.Init()
	if cmd == nil {
		t.Fatal("Init returned nil with a restored query+folders, want a non-nil auto-run Cmd (D-28)")
	}
	drainCmd(m, cmd)
	if *searchCalls != 1 {
		t.Fatalf("restored query auto-ran %d searches, want 1 (D-28)", *searchCalls)
	}
}

// TestRestoreReplaceReDerivesAfterRun (D-28 / D-22): after the auto-run completes, a
// NON-EMPTY restored replacement re-derives the [old][new] diff (reDeriveAfterRun
// returns a non-nil derive Cmd); an EMPTY restored replacement leaves plain rows
// (reDeriveAfterRun returns nil). reDeriveAfterRun is the established D-22 seam the
// search-complete handler fires — restoring the replace text BEFORE Init is the only
// new wiring needed for the diff to re-render after the auto-run.
func TestRestoreReplaceReDerivesAfterRun(t *testing.T) {
	dir := t.TempDir()

	t.Run("non-empty replace → re-derive after run", func(t *testing.T) {
		ws := workspace.Default()
		ws.Folders = []string{dir}
		ws.LastSearch.Query = "foo"
		ws.LastSearch.Replace = "BAR"
		m, _, _ := newRestoreModel(t, ws, false)

		if m.reDeriveAfterRun() == nil {
			t.Fatal("non-empty restored replacement must re-derive the diff after the run (D-22), got nil Cmd")
		}
	})

	t.Run("empty replace → no re-derive", func(t *testing.T) {
		ws := workspace.Default()
		ws.Folders = []string{dir}
		ws.LastSearch.Query = "foo" // query set, replace empty
		m, _, _ := newRestoreModel(t, ws, false)

		if m.reDeriveAfterRun() != nil {
			t.Fatal("empty restored replacement must NOT re-derive (D-18), want nil Cmd")
		}
	})
}

// TestRestoreReplaceNoQueryNoAutoRun (D-28): even when a replace text is restored, an
// EMPTY restored query must NOT auto-run a search on launch (no full-tree scan).
func TestRestoreReplaceNoQueryNoAutoRun(t *testing.T) {
	dir := t.TempDir()
	ws := workspace.Default()
	ws.Folders = []string{dir}
	ws.LastSearch.Query = "" // empty query
	ws.LastSearch.Replace = "BAR"
	m, _, searchCalls := newRestoreModel(t, ws, false)

	cmd := m.Init()
	drainCmd(m, cmd)
	if *searchCalls != 0 {
		t.Fatalf("empty query auto-ran %d searches despite a restored replace, want 0 (D-28 no full-tree scan)", *searchCalls)
	}
}

// TestEmptyWorkspaceNoCWD: New seeded with an empty-Folders Workspace yields
// m.paths with len==0 (NOT ["."]) — the implicit CWD default is gone (D-04).
func TestEmptyWorkspaceNoCWD(t *testing.T) {
	m, _, _ := newRestoreModel(t, workspace.Default(), false)
	if len(m.paths) != 0 {
		t.Fatalf("empty workspace seeded m.paths = %v, want len 0 (no CWD default, D-04)", m.paths)
	}
}

// TestPathsSeededFromModalAtLaunch (WR-03): New must seed m.paths from the
// modal's FolderPaths() — the single source of truth — so search scope and
// persisted scope share one origin at launch instead of being two independent
// copies of ws.Folders.
func TestPathsSeededFromModalAtLaunch(t *testing.T) {
	dir := t.TempDir()
	ws := workspace.Default()
	ws.Folders = []string{dir}

	m, _, _ := newRestoreModel(t, ws, false)

	fp := m.foldersModal.FolderPaths()
	if len(m.paths) != len(fp) {
		t.Fatalf("m.paths len = %d, want it seeded from modal FolderPaths len %d (WR-03)", len(m.paths), len(fp))
	}
	for i := range fp {
		if m.paths[i] != fp[i] {
			t.Fatalf("m.paths[%d] = %q, want modal FolderPaths %q (WR-03 single source)", i, m.paths[i], fp[i])
		}
	}
}

// TestImmediateSaveOnFolderChange (D-20 REDESIGNED): adding a valid folder via the
// add row, then removing it via the folder-row del→y confirm, each call the saveFn
// exactly once (immediate, no debounce) and re-seed m.paths to the modal's
// FolderPaths (D-11).
func TestImmediateSaveOnFolderChange(t *testing.T) {
	dir := t.TempDir()

	m, save, _ := newUnitModel(t)
	m.modal = modalFolders
	// An empty workspace opens with the cursor on the add row (index 0 == len(folders)).
	if !m.foldersModal.AddRowSelected() {
		t.Fatalf("an empty modal must open on the add row")
	}

	// Type a valid directory path into the add input, char by char (the add row is
	// selected, so each key forwards to the add input as literal text).
	mdl := tea.Model(m)
	for _, r := range dir {
		var cmd tea.Cmd
		mdl, cmd = mdl.(Model).handleModalKey(keyRune(r))
		mdl = drainCmd(mdl, cmd)
	}

	mdl, cmd := mdl.(Model).handleModalKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	mdl = drainCmd(mdl, cmd)
	mm := mdl.(Model)

	if save.count() != 1 {
		t.Fatalf("add: saveFn called %d times, want 1 (immediate, D-11)", save.count())
	}
	if len(mm.paths) != 1 {
		t.Fatalf("add: m.paths = %v, want it re-seeded to 1 folder", mm.paths)
	}

	// Now remove the only folder — del on the folder row starts the confirm, `y`
	// commits it (another immediate save). Select folder row 0 first.
	mm.foldersModal.SelectRow(0)
	mdl2, cmd2 := mm.handleModalKey(tea.KeyPressMsg{Code: tea.KeyDelete})
	mdl2 = drainCmd(mdl2, cmd2)
	mm2 := mdl2.(Model)
	if !mm2.foldersModal.ConfirmingDelete() {
		t.Fatalf("del on a folder row must start the y/n confirm (D-20)")
	}
	mdl3, cmd3 := mm2.handleModalKey(keyRune('y'))
	mdl3 = drainCmd(mdl3, cmd3)
	mm3 := mdl3.(Model)

	if save.count() != 2 {
		t.Fatalf("remove: saveFn called %d times total, want 2 (immediate, D-11)", save.count())
	}
	if len(mm3.paths) != 0 {
		t.Fatalf("remove: m.paths = %v, want empty after removing the only folder", mm3.paths)
	}
}

// TestModalPathCharsReachInput (D-20 REDESIGNED / CR-01): while the add row is
// selected, the keys j, k, and x are literal path characters — they reach the
// add-folder textinput, NOT consumed as commands. Pressing `x`/`d` in particular must
// NOT remove a folder or start a delete confirm (typing can never delete).
func TestModalPathCharsReachInput(t *testing.T) {
	m, save, _ := newUnitModel(t)
	m.modal = modalFolders
	// Empty workspace → cursor on the add row, where printable keys are literal text.

	mdl := tea.Model(m)
	for _, r := range "/home/jack/x" {
		var cmd tea.Cmd
		mdl, cmd = mdl.(Model).handleModalKey(keyRune(r))
		mdl = drainCmd(mdl, cmd)
	}
	mm := mdl.(Model)

	if got := mm.foldersModal.AddInputValue(); got != "/home/jack/x" {
		t.Fatalf("add input = %q, want the literal typed path %q — j/k/x were swallowed as commands (CR-01)", got, "/home/jack/x")
	}
	if save.count() != 0 {
		t.Fatalf("typing path chars triggered %d immediate saves, want 0 (no command fired, CR-01)", save.count())
	}
	if mm.foldersModal.ConfirmingDelete() {
		t.Fatalf("typing `x` started a delete confirm; the add row must never delete (CR-01)")
	}
	if len(mm.foldersModal.Folders()) != 0 {
		t.Fatalf("typing `x` removed a folder; folders = %v, want none (CR-01)", mm.foldersModal.Folders())
	}
}

// TestDebouncedSave: typing into the query field arms a tea.Tick debounce; a
// saveDebounceMsg with a stale token is dropped (no save), and the latest token
// triggers exactly one saveNow (D-10).
func TestDebouncedSave(t *testing.T) {
	m, save, _ := newUnitModel(t)

	// Type a query character — arms scheduleSave (token becomes 1).
	mdl, cmd := m.handleSearchBarKey(keyRune('a'))
	_ = cmd // the returned batch contains the typed-cmd + the tick; we don't fire the tick here
	mm := mdl.(Model)
	if mm.saveToken != 1 {
		t.Fatalf("saveToken = %d, want 1 after one keystroke", mm.saveToken)
	}

	// A stale token tick is dropped (no write).
	mdl2, cmd2 := mm.Update(saveDebounceMsg{token: 0})
	mdl2 = drainCmd(mdl2, cmd2)
	if save.count() != 0 {
		t.Fatalf("stale-token tick triggered %d saves, want 0 (dropped, D-10)", save.count())
	}

	// The latest token fires exactly one save.
	mdl3, cmd3 := mdl2.(Model).Update(saveDebounceMsg{token: 1})
	mdl3 = drainCmd(mdl3, cmd3)
	if save.count() != 1 {
		t.Fatalf("latest-token tick triggered %d saves, want exactly 1 (D-10)", save.count())
	}
	if mdl3.(Model).snapshotWorkspace().LastSearch.Query != "a" {
		t.Fatalf("snapshot query = %q, want the typed %q", mdl3.(Model).snapshotWorkspace().LastSearch.Query, "a")
	}
}

// TestQuitFlushesPendingSave: typing (arming the debounce) then pressing ctrl+c
// returns a NON-NIL command (the tea.Sequence(saveNow, Quit) flush). We assert
// the ctrl+c branch returns a flush command and that the flushed saveNow Cmd —
// the first element of that sequence — actually writes the half-typed query
// through the spy (D-10 / OQ-2). tea.Sequence's wrapper msg is unexported, so
// we drive saveNow() directly to prove the write content + single-call
// semantics, and separately assert ctrl+c yields a non-nil (flush) command.
func TestQuitFlushesPendingSave(t *testing.T) {
	m, save, _ := newUnitModel(t)

	// Type a character into the query field (arms the debounce).
	mdl, _ := m.handleSearchBarKey(keyRune('h'))
	mm := mdl.(Model)

	// ctrl+c → must return a (non-nil) flush command, NOT a bare tea.Quit.
	_, cmd := mm.handleKey(tea.KeyPressMsg{Code: 'c', Text: "c", Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("ctrl+c returned a nil cmd, want tea.Sequence(saveNow, Quit) flush")
	}

	// The flushed saveNow Cmd writes the pending half-typed query exactly once.
	drainCmd(mm, mm.saveNow())
	if save.count() != 1 {
		t.Fatalf("quit-flush: saveNow wrote %d times, want exactly 1 (D-10/OQ-2)", save.count())
	}
	if save.last.LastSearch.Query != "h" {
		t.Fatalf("quit-flush: flushed query = %q, want the half-typed %q", save.last.LastSearch.Query, "h")
	}
}

// TestPlainQOverNonInputPaneDoesNotQuit (D-28 amended 2026-06-29): the bare `q`
// quit binding is REMOVED — Ctrl+C is the SOLE quit. Pressing `q` while a NON-input
// pane (results) is focused must NOT quit: it returns no flush/quit sequence and is
// inert (it is no longer bound to any results-pane command). Replaces the prior
// TestPlainQQuitFlushesPendingSave, which asserted the now-removed q-quit flush.
func TestPlainQOverNonInputPaneDoesNotQuit(t *testing.T) {
	m, save, _ := newUnitModel(t)

	// Type a query character (arms the debounce) while the search bar is focused.
	mdl, _ := m.handleSearchBarKey(keyRune('z'))
	mm := mdl.(Model)

	// Move focus off the search bar; `q` must now be inert (no quit binding).
	mm.focus = FocusResults

	mdl2, cmd := mm.handleKey(keyRune('q'))
	mm2 := mdl2.(Model)
	if cmd != nil {
		t.Fatal("plain `q` over the results pane returned a non-nil cmd, want nil (q quit removed — D-28 amended)")
	}
	// `q` must not have triggered any save flush.
	if save.count() != 0 {
		t.Fatalf("plain `q` triggered %d saves, want 0 — it must be fully inert (D-28 amended)", save.count())
	}
	// Focus is unchanged (no pane action fired).
	if mm2.focus != FocusResults {
		t.Fatalf("plain `q` changed focus to %v, want it to remain inert on FocusResults", mm2.focus)
	}
}

// TestQLiteralInQueryField (P2-D19 / D-28 amended): `q` must remain literal text in
// the search bar. Pressing `q` while the query field is focused forwards the
// character to the input rather than quitting (Ctrl+C is the only quit).
func TestQLiteralInQueryField(t *testing.T) {
	m, _, _ := newUnitModel(t)
	// Search bar is the default focus; `q` should type, not quit.
	mdl, cmd := m.handleKey(keyRune('q'))
	mm := mdl.(Model)
	// A literal type produces a batch of (typeCmd, save); never a quit sequence.
	_ = cmd
	if mm.searchbar.Query() != "q" {
		t.Fatalf("`q` in the search bar = query %q, want it typed as literal text \"q\" (P2-D19)", mm.searchbar.Query())
	}
}

// TestCtrlCQuitFlushesSave (D-28): Ctrl+C is the SOLE quit and MUST still flush the
// final synchronous save (folder scope + query + replace) before tea.Quit. Pressing
// Ctrl+C while a non-input pane is focused returns a non-nil flush sequence and the
// flush writes the pending state exactly once. Guards against a regression where
// removing the `q` quit accidentally drops the flush-on-quit seam.
func TestCtrlCQuitFlushesSave(t *testing.T) {
	m, save, _ := newUnitModel(t)

	// Arm a within-debounce edit, then move focus off the search bar.
	mdl, _ := m.handleSearchBarKey(keyRune('z'))
	mm := mdl.(Model)
	mm.focus = FocusResults

	_, cmd := mm.handleKey(tea.KeyPressMsg{Code: 'c', Text: "c", Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("ctrl+c over results returned a nil cmd, want a tea.Sequence(quitFlush, Quit) (D-28)")
	}

	// The flush writes the pending query exactly once — Ctrl+C must not lose the save.
	drainCmd(mm, mm.quitFlush())
	if save.count() != 1 {
		t.Fatalf("ctrl+c quit-flush wrote %d times, want exactly 1 (D-28)", save.count())
	}
	if save.last.LastSearch.Query != "z" {
		t.Fatalf("ctrl+c quit-flush query = %q, want the pending %q (D-28)", save.last.LastSearch.Query, "z")
	}
}

// TestHelpBarShowsCtrlCQuitNotQ (D-28 amended): the one-line help bar must advertise
// `ctrl+c quit` and must NOT advertise the removed `q quit` hint. Asserts against the
// Quit binding's help so the help copy and the actual sole-quit chord never drift.
func TestHelpBarShowsCtrlCQuitNotQ(t *testing.T) {
	k := newKeyMap()
	h := k.Quit.Help()
	if h.Key != "ctrl+c" {
		t.Fatalf("Quit help key = %q, want \"ctrl+c\" (D-28 amended: q quit removed)", h.Key)
	}
	if h.Desc != "quit" {
		t.Fatalf("Quit help desc = %q, want \"quit\"", h.Desc)
	}
	// The Quit binding must no longer match a bare `q` keypress.
	if key.Matches(keyRune('q'), k.Quit) {
		t.Fatal("Quit binding still matches a bare `q` — the q quit key must be removed (D-28 amended)")
	}
	// It must still match ctrl+c.
	if !key.Matches(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}, k.Quit) {
		t.Fatal("Quit binding no longer matches ctrl+c — ctrl+c must remain the sole quit (D-28)")
	}
}

// TestQuitFlushPersistsReplaceText (D-28): a replace-field change made within the
// autosave debounce window must NOT be lost on quit — the synchronous flush
// (quitFlush → snapshotWorkspace → saveFn) writes the current replace text even when
// only a debounced (not-yet-fired) save was pending. Mirrors TestQuitFlushesPendingSave
// but asserts the flushed snapshot's LastSearch.Replace.
func TestQuitFlushPersistsReplaceText(t *testing.T) {
	m, save, _ := newUnitModel(t)

	// Set the replace field (as a within-debounce edit would) without firing a save.
	m.searchbar.SetReplacement("NEWTEXT")

	// ctrl+c → must return a (non-nil) flush command.
	_, cmd := m.handleKey(tea.KeyPressMsg{Code: 'c', Text: "c", Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("ctrl+c returned a nil cmd, want a flush command (D-28)")
	}

	// The flush writes the pending replace text exactly once — no debounce loss.
	drainCmd(m, m.quitFlush())
	if save.count() != 1 {
		t.Fatalf("quit-flush: wrote %d times, want exactly 1 (D-28)", save.count())
	}
	if save.last.LastSearch.Replace != "NEWTEXT" {
		t.Fatalf("quit-flush: flushed replace = %q, want the within-debounce %q (D-28)", save.last.LastSearch.Replace, "NEWTEXT")
	}
}

// TestQuitFlushReportsErrorNotViaMessage (WR-02): on the quit path a failed
// write must NOT be reported via a saveErrMsg (tea.Quit tears the program down
// before any Update can render it). quitFlush returns a nil message regardless
// of outcome (reporting failure to stderr instead), so the flush is never
// silently swallowed and the sequence still proceeds to tea.Quit.
func TestQuitFlushReportsErrorNotViaMessage(t *testing.T) {
	m, save, _ := newUnitModel(t)
	save.err = errors.New("disk full") // force the flush write to fail

	mdl, _ := m.handleSearchBarKey(keyRune('y'))
	mm := mdl.(Model)

	msg := mm.quitFlush()()
	if msg != nil {
		t.Fatalf("quitFlush emitted msg %#v on error, want nil (no un-renderable saveErrMsg, WR-02)", msg)
	}
	if save.count() != 1 {
		t.Fatalf("quitFlush attempted %d writes, want exactly 1 (WR-02)", save.count())
	}
}

// TestEmptyFoldersNoSearch: with m.paths empty, pressing Enter on a non-empty
// query does NOT call startSearchFn; the results pane shows the empty-workspace
// prompt instead (D-04 / Pitfall 1).
func TestEmptyFoldersNoSearch(t *testing.T) {
	m, _, searchCalls := newUnitModel(t)
	m.paths = nil // empty workspace (Plan 03 removes the ["."] New fallback)
	m.searchbar.SetQuery("needle")
	// Give the model a real window so View composes the panes, not the too-small guard.
	sized, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = sized.(Model)

	mdl, cmd := m.handleSearchBarKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	mdl = drainCmd(mdl, cmd)
	mm := mdl.(Model)

	if *searchCalls != 0 {
		t.Fatalf("startSearchFn called %d times with empty paths, want 0 (D-04)", *searchCalls)
	}
	view := mm.View()
	if !bytes.Contains([]byte(view.Content), []byte("No folders in this workspace")) {
		t.Fatalf("View missing the empty-workspace prompt:\n%s", view.Content)
	}
}

// TestFoldersModal (teatest): pressing Ctrl+F opens the modal (output contains
// "Workspace Folders") regardless of focus — focus-independent per D-29 — while open
// Esc closes it.
func TestFoldersModal(t *testing.T) {
	tm := newTestModel(t)
	tm.Send(tea.WindowSizeMsg{Width: 120, Height: 40})

	// D-29: Ctrl+F opens the folders modal from the default search-bar focus (focus-
	// independent — no Tab-to-results needed). Bare `f` no longer opens it.
	tm.Send(tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl})

	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		return bytes.Contains(b, []byte("Workspace Folders"))
	}, teatest.WithDuration(2*time.Second))

	// Esc closes the modal — "Workspace Folders" disappears.
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEscape})
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		return !bytes.Contains(b, []byte("Workspace Folders"))
	}, teatest.WithDuration(2*time.Second))

	tm.Send(tea.Quit())
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}

// ctrlRText / ctrlZText reproduce the REAL D-23 defect: some terminals deliver a
// Ctrl-chord WITH the base letter in Text (legacy / modifyOtherKeys encodings). The
// Bubble Tea key.Matches helper compares msg.String(), and String() returns the bare
// letter ("r"/"z") when Text is non-empty — so key.Matches(msg, ReplaceTrigger/
// UndoTrigger) returns FALSE and the chord falls THROUGH to the focused query
// textinput, which inserts the letter (observed live: Ctrl+R appended/edited the
// query instead of opening the confirm modal). The clean (Text=="") form already
// routed correctly; this Text-bearing form is the load-bearing regression.
var (
	ctrlRText = tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl, Text: "r"}
	ctrlZText = tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl, Text: "z"}
)

// TestCtrlRFullProgramKeepsQuery (D-23 / T-05-25): with the query field focused
// through the FULL teatest Program path, Ctrl+R must NOT edit the query — neither the
// clean chord nor the Text-bearing terminal variant. The query text stays exactly what
// was typed; the focused textinput never receives the chord as input.
func TestCtrlRFullProgramKeepsQuery(t *testing.T) {
	for _, name := range []string{"clean", "withText"} {
		t.Run(name, func(t *testing.T) {
			tm := newTestModel(t)
			tm.Send(tea.WindowSizeMsg{Width: 120, Height: 40})
			tm.Type("foobar")
			if name == "clean" {
				tm.Send(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
			} else {
				tm.Send(ctrlRText)
			}
			tm.Send(tea.Quit())
			fm := tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second)).(Model)
			if got := fm.searchbar.Query(); got != "foobar" {
				t.Fatalf("Ctrl+R (%s) edited the focused query = %q, want unchanged %q (D-23 — the focused textinput must NOT consume the chord)", name, got, "foobar")
			}
		})
	}
}

// TestCtrlZFullProgramKeepsQuery (D-23/D-26 / T-05-26): with the query field focused,
// Ctrl+Z must never edit the query (no stray `z`) and never background the app — the
// Program quits cleanly. Both the clean chord and the Text-bearing terminal variant.
func TestCtrlZFullProgramKeepsQuery(t *testing.T) {
	for _, name := range []string{"clean", "withText"} {
		t.Run(name, func(t *testing.T) {
			tm := newTestModel(t)
			tm.Send(tea.WindowSizeMsg{Width: 120, Height: 40})
			tm.Type("foobar")
			if name == "clean" {
				tm.Send(tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl})
			} else {
				tm.Send(ctrlZText)
			}
			tm.Send(tea.Quit())
			fm := tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second)).(Model)
			if got := fm.searchbar.Query(); got != "foobar" {
				t.Fatalf("Ctrl+Z (%s) edited the focused query = %q, want unchanged %q (D-26 — the focused textinput must NOT consume the chord)", name, got, "foobar")
			}
		})
	}
}

// TestApplySwapsQueryAndReRunsFullProgram (D-24 amended): drives a real apply
// end-to-end through the FULL teatest Program against an on-disk file, then asserts the
// post-apply render. After Ctrl+R → Enter (confirm) writes the file, the QUERY field is
// set to the replacement ("QUX") and the search re-runs showing the NEW text as plain
// rows; the undo batch stays armed for D-25.
func TestApplySwapsQueryAndReRunsFullProgram(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "target.go")
	if err := os.WriteFile(file, []byte("foo bar baz\n"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	// Build a Model with the REAL apply/read seams (so the apply genuinely writes the
	// on-disk file and snapshots it for undo) but a stubbed rg launch so no subprocess
	// spawns. Pre-seed a single match on the real file + a non-empty replacement, then
	// derive the inline diff so Ctrl+R has an included batch.
	m := New(theme.NewStyles(theme.Miami1984()), workspace.Workspace{Folders: []string{dir}}, dir, false)
	m.startSearchFn = func(_ context.Context, _ int, _ []string) tea.Cmd { return nil }
	// The app launches in explorer view (D-01); this test asserts the results/diff render,
	// so observe results view exactly as typing a query would auto-switch (D-02).
	m.viewMode = viewResults
	m.results.Reset()
	m.results.AddBegin(file)
	m.results.AddMatches([]search.Match{{Path: file, LineNumber: 1, Line: "foo bar baz", Submatches: []search.ByteRange{{Start: 4, End: 7}}}})
	m.results.Finish(1)
	m.searchbar.SetQuery("bar")
	m.searchbar.SetReplacement("QUX")

	// Derive the inline diff synchronously (the debounced derive is normally armed by a
	// replace keystroke; here the replacement was pre-seeded) so the Ctrl+R confirm gate
	// has an included batch. Run the off-loop derive Cmd to its ReplaceBatchMsg and deliver
	// it through Update, exactly as the live loop would.
	m.replaceEpoch++
	derive := m.deriveNow(m.replaceEpoch)
	if batch := derive(); batch != nil {
		mm, _ := m.Update(batch)
		m = mm.(Model)
	}

	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(120, 40))
	tm.Send(tea.WindowSizeMsg{Width: 120, Height: 40})

	// Pre-apply: the inline diff renders the original matched-line context.
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		return bytes.Contains(b, []byte("foo")) && bytes.Contains(b, []byte("bar"))
	}, teatest.WithDuration(2*time.Second))

	// Ctrl+R opens the Confirm Replace modal; Enter commits the write (single commit point).
	tm.Send(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})

	// Sync point (D-24 amended): after the apply the query field is swapped to the
	// replacement and the search re-runs — wait until the rendered frame shows the new
	// query "QUX" so the apply+swap has definitely completed before we snapshot the model.
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		return bytes.Contains(b, []byte("QUX"))
	}, teatest.WithDuration(2*time.Second))

	tm.Send(tea.Quit())
	fm := tm.FinalModel(t, teatest.WithFinalTimeout(2*time.Second)).(Model)

	// The on-disk file was actually replaced (RPL-07) and the undo batch is armed (D-25/D-26).
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read replaced file: %v", err)
	}
	if string(got) != "foo QUX baz\n" {
		t.Fatalf("apply must have written the replacement to disk; got %q", string(got))
	}
	if !fm.hasUndo || fm.undoStore == nil {
		t.Fatalf("the undo batch must stay armed after the apply swap (D-25/D-26)")
	}
	// D-24 amended: the query was swapped to the replacement and the replace field cleared.
	if q := fm.searchbar.Query(); q != "QUX" {
		t.Fatalf("a successful apply must swap the query to the replacement; Query()=%q want %q (D-24)", q, "QUX")
	}
	if r := fm.searchbar.Replacement(); r != "" {
		t.Fatalf("a successful apply must clear the replace field; Replacement()=%q want \"\" (D-24)", r)
	}
}

// SC-1: app renders a 3-pane layout. We assert the rendered frame contains
// box-drawing border characters for the bordered panes.
func TestThreePaneRenders(t *testing.T) {
	tm := newTestModel(t)
	tm.Send(tea.WindowSizeMsg{Width: 120, Height: 40})

	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		// Rounded borders draw with ╭ ╰ corners; expect at least the panes' frames.
		return bytes.Contains(b, []byte("╭")) && bytes.Contains(b, []byte("╰"))
	}, teatest.WithDuration(2*time.Second))

	tm.Send(tea.Quit())
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}

// SC-2 / D-31: Shift+Tab moves PANE focus; the focused pane's border color changes. We
// assert the rendered output differs after a Shift+Tab keypress (a no-op Update cannot
// change it).
func TestFocusCycle(t *testing.T) {
	tm := newTestModel(t)
	tm.Send(tea.WindowSizeMsg{Width: 120, Height: 40})

	var before []byte
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		if bytes.Contains(b, []byte("╭")) {
			before = append([]byte(nil), b...)
			return true
		}
		return false
	}, teatest.WithDuration(2*time.Second))

	// Shift+Tab → pane focus should advance, changing the focused border color in the
	// frame (D-31: Shift+Tab cycles panes; Tab now cycles the searchbar sub-focus).
	tm.Send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})

	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		return !bytes.Equal(b, before)
	}, teatest.WithDuration(2*time.Second))

	tm.Send(tea.Quit())
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}

// SC-3: WindowSizeMsg reflows to a ~30/70 split. computeLayout is a pure function
// returning the pane rectangles plus a too-small guard flag. The table asserts the
// 30/70 split, the no-overflow invariant, the leftPct clamp (20–60%), and the
// minimum-size guard (~60×15).
func TestLayoutSplit(t *testing.T) {
	t.Run("30/70 split with no overflow", func(t *testing.T) {
		const w, h = 100, 40
		lay := computeLayout(w, h, 30)

		if lay.TooSmall {
			t.Fatalf("100x40 should not trip the min-size guard")
		}
		if lay.LeftWidth+lay.RightWidth > w {
			t.Fatalf("layout overflow: left(%d)+right(%d) > width(%d)", lay.LeftWidth, lay.RightWidth, w)
		}
		// ~30% left column (allow a few cols of slack for borders/rounding).
		if lay.LeftWidth < 25 || lay.LeftWidth > 35 {
			t.Fatalf("left column = %d, want ~30%% of %d (25..35)", lay.LeftWidth, w)
		}
		// Body + help row must not exceed the terminal height.
		if lay.BodyHeight+lay.HelpHeight > h {
			t.Fatalf("vertical overflow: body(%d)+help(%d) > height(%d)", lay.BodyHeight, lay.HelpHeight, h)
		}
		// Inner (content) dimensions account for the border (2 cols / 2 rows).
		if lay.LeftInnerWidth != lay.LeftWidth-2 {
			t.Fatalf("left inner width = %d, want LeftWidth-2 = %d", lay.LeftInnerWidth, lay.LeftWidth-2)
		}
		if lay.RightInnerWidth != lay.RightWidth-2 {
			t.Fatalf("right inner width = %d, want RightWidth-2 = %d", lay.RightInnerWidth, lay.RightWidth-2)
		}
	})

	t.Run("leftPct clamps to 20..60", func(t *testing.T) {
		const w, h = 100, 40
		low := computeLayout(w, h, 5)  // below clamp → 20%
		high := computeLayout(w, h, 95) // above clamp → 60%
		if low.LeftWidth < 18 || low.LeftWidth > 22 {
			t.Fatalf("leftPct=5 clamped low: LeftWidth=%d, want ~20%% (18..22)", low.LeftWidth)
		}
		if high.LeftWidth < 58 || high.LeftWidth > 62 {
			t.Fatalf("leftPct=95 clamped high: LeftWidth=%d, want ~60%% (58..62)", high.LeftWidth)
		}
	})

	t.Run("min-size guard trips below ~60x15", func(t *testing.T) {
		for _, c := range []struct{ w, h int }{{40, 40}, {100, 10}, {30, 8}} {
			lay := computeLayout(c.w, c.h, 30)
			if !lay.TooSmall {
				t.Fatalf("computeLayout(%d,%d) should trip the min-size guard", c.w, c.h)
			}
		}
		// Exactly at/above the floor must NOT trip.
		if computeLayout(60, 15, 30).TooSmall {
			t.Fatalf("computeLayout(60,15) should be large enough (not too small)")
		}
	})
}
