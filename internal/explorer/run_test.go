package explorer

import (
	"context"
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"
)

// Wave 1 RED tests for D-08 (the off-loop rg seam + empty-dir probe + ListDirCmd).
// They override the runRG and readDir seams with fakes so NO real rg spawns and NO
// real disk is read (mirrors internal/search/stream_test.go withSeams/fakeRun).
// FAILS until run.go implements runRG/readDir/ListDirCmd and DirListedMsg.

// withSeams snapshots and restores the runRG + readDir seams so each test overrides
// them in isolation (mirrors internal/search/stream_test.go withSeams).
func withSeams(t *testing.T) {
	t.Helper()
	origRG, origRD := runRG, readDir
	t.Cleanup(func() { runRG, readDir = origRG, origRD })
}

// nul joins absolute paths with NUL, matching rg --null stdout.
func nulJoin(paths ...string) string { return strings.Join(paths, "\x00") }

// rgResp is one canned runRG response keyed by the positional dir arg.
type rgResp struct {
	out     string
	code    int
	errLine string
}

// dispatchRG builds a runRG fake that dispatches on the positional dir arg (the
// last element of the argv, since BuildListArgs ends with "--", absDir).
func dispatchRG(t *testing.T, responses map[string]rgResp) func(context.Context, []string) ([]byte, int, string, error) {
	t.Helper()
	return func(_ context.Context, args []string) ([]byte, int, string, error) {
		dir := args[len(args)-1]
		r, ok := responses[dir]
		if !ok {
			t.Fatalf("unexpected runRG for dir %q (args %v)", dir, args)
		}
		return []byte(r.out), r.code, r.errLine, nil
	}
}

// fakeDirEntry is a canned os.DirEntry for the readDir seam (no real disk).
type fakeDirEntry struct {
	name  string
	isDir bool
}

func (f fakeDirEntry) Name() string { return f.name }
func (f fakeDirEntry) IsDir() bool  { return f.isDir }
func (f fakeDirEntry) Type() fs.FileMode {
	if f.isDir {
		return fs.ModeDir
	}
	return 0
}
func (f fakeDirEntry) Info() (fs.FileInfo, error) { return nil, nil }

// entries builds a []os.DirEntry from name/isDir pairs.
func entries(es ...fakeDirEntry) []os.DirEntry {
	out := make([]os.DirEntry, 0, len(es))
	for _, e := range es {
		out = append(out, e)
	}
	return out
}

// runList resolves ListDirCmd into its DirListedMsg.
func runList(t *testing.T, epoch int, absDir string) DirListedMsg {
	t.Helper()
	cmd := ListDirCmd(epoch, absDir)
	if cmd == nil {
		t.Fatalf("ListDirCmd returned nil cmd")
	}
	msg := cmd()
	m, ok := msg.(DirListedMsg)
	if !ok {
		t.Fatalf("expected DirListedMsg, got %T", msg)
	}
	if m.Epoch != epoch {
		t.Fatalf("DirListedMsg epoch = %d, want %d", m.Epoch, epoch)
	}
	if m.Path != absDir {
		t.Fatalf("DirListedMsg path = %q, want %q", m.Path, absDir)
	}
	return m
}

// TestListDirCmdExit0NoEmptySubdirs: parent lists src(dir via a file) + b.txt; the
// src probe yields a path (already a derived child anyway). No empty subdir merged.
func TestListDirCmdExit0NoEmptySubdirs(t *testing.T) {
	withSeams(t)
	runRG = dispatchRG(t, map[string]rgResp{
		"/root":     {out: nulJoin("/root/src/a.go", "/root/b.txt"), code: 0},
		"/root/src": {out: nulJoin("/root/src/a.go"), code: 0},
	})
	readDir = func(string) ([]os.DirEntry, error) {
		return entries(fakeDirEntry{"src", true}, fakeDirEntry{"b.txt", false}), nil
	}

	m := runList(t, 7, "/root")
	want := []Child{{"src", true}, {"b.txt", false}}
	if !reflect.DeepEqual(m.Entries, want) {
		t.Fatalf("Entries\n got: %v\nwant: %v", m.Entries, want)
	}
	if m.Err != "" {
		t.Fatalf("Err = %q, want empty", m.Err)
	}
}

// TestListDirCmdExit0WithEmptySubdir: an empty non-ignored subdir (probe → zero
// paths) is merged; a node_modules-style itself-gitignored subdir (probe → paths)
// is hidden. Result is dirs-first re-sorted.
func TestListDirCmdExit0WithEmptySubdir(t *testing.T) {
	withSeams(t)
	runRG = dispatchRG(t, map[string]rgResp{
		"/root":              {out: nulJoin("/root/src/a.go", "/root/b.txt"), code: 0},
		"/root/src":          {out: nulJoin("/root/src/a.go"), code: 0},
		"/root/empty":        {out: "", code: 1},                                    // zero paths → SHOW
		"/root/node_modules": {out: nulJoin("/root/node_modules/pkg/index.js"), code: 0}, // paths → HIDE
	})
	readDir = func(string) ([]os.DirEntry, error) {
		return entries(
			fakeDirEntry{"src", true},
			fakeDirEntry{"empty", true},
			fakeDirEntry{"node_modules", true},
			fakeDirEntry{"b.txt", false},
		), nil
	}

	m := runList(t, 1, "/root")
	want := []Child{{"empty", true}, {"src", true}, {"b.txt", false}}
	if !reflect.DeepEqual(m.Entries, want) {
		t.Fatalf("Entries\n got: %v\nwant: %v", m.Entries, want)
	}
	if m.Err != "" {
		t.Fatalf("Err = %q, want empty", m.Err)
	}
}

// TestListDirCmdExit1WithEmptySubdir: parent has no non-ignored files (exit 1) but
// holds an empty subdir; the subdir still surfaces via the readDir probe. Empty
// parent is NOT an error.
func TestListDirCmdExit1WithEmptySubdir(t *testing.T) {
	withSeams(t)
	runRG = dispatchRG(t, map[string]rgResp{
		"/root":       {out: "", code: 1},
		"/root/empty": {out: "", code: 1},
	})
	readDir = func(string) ([]os.DirEntry, error) {
		return entries(fakeDirEntry{"empty", true}), nil
	}

	m := runList(t, 2, "/root")
	want := []Child{{"empty", true}}
	if !reflect.DeepEqual(m.Entries, want) {
		t.Fatalf("Entries\n got: %v\nwant: %v", m.Entries, want)
	}
	if m.Err != "" {
		t.Fatalf("Err = %q, want empty (empty dir is not an error)", m.Err)
	}
}

// TestListDirCmdExit1TrulyEmpty: exit 1 and no subdirs → nil entries, no error.
func TestListDirCmdExit1TrulyEmpty(t *testing.T) {
	withSeams(t)
	runRG = dispatchRG(t, map[string]rgResp{
		"/root": {out: "", code: 1},
	})
	readDir = func(string) ([]os.DirEntry, error) { return nil, nil }

	m := runList(t, 3, "/root")
	if m.Entries != nil {
		t.Fatalf("Entries = %v, want nil", m.Entries)
	}
	if m.Err != "" {
		t.Fatalf("Err = %q, want empty", m.Err)
	}
}

// TestListDirCmdExit2: exit 2 sets Err to the stderr first line, nil entries, and
// performs NO readDir/probe merge on an error.
func TestListDirCmdExit2(t *testing.T) {
	withSeams(t)
	const errLine = "rg: /root: Permission denied (os error 13)"
	runRG = func(_ context.Context, args []string) ([]byte, int, string, error) {
		dir := args[len(args)-1]
		if dir != "/root" {
			t.Fatalf("no probe/merge must run on exit 2; got runRG for %q", dir)
		}
		return nil, 2, errLine, nil
	}
	readDir = func(string) ([]os.DirEntry, error) {
		t.Fatalf("readDir must NOT be called on exit 2")
		return nil, nil
	}

	m := runList(t, 4, "/root")
	if m.Entries != nil {
		t.Fatalf("Entries = %v, want nil on error", m.Entries)
	}
	if m.Err != errLine {
		t.Fatalf("Err = %q, want %q", m.Err, errLine)
	}
}
