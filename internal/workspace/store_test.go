package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// copyFixture copies testdata/<name> into dir/workspaces/default.toml so the
// seam-tested Load/Save exercise the real on-disk path without touching the
// repo tree. It MkdirAll's the workspaces subdir first.
func copyFixture(t *testing.T, dir, name string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	wsDir := filepath.Join(dir, "workspaces")
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		t.Fatalf("mkdir workspaces: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "default.toml"), b, 0o644); err != nil {
		t.Fatalf("write default.toml: %v", err)
	}
}

// TestCorruptRecovery (T-04-01 / D-09): Load against a dir seeded with a corrupt
// default.toml returns (Default(), corrupt=true, nil); afterward default.toml is
// gone and a .bak exists in its place — the corrupt file is preserved, never
// clobbered or partial-applied.
func TestCorruptRecovery(t *testing.T) {
	dir := t.TempDir()
	copyFixture(t, dir, "corrupt.toml")

	ws, corrupt, err := Load(dir)
	if err != nil {
		t.Fatalf("Load returned ioErr on corrupt file (should be nil): %v", err)
	}
	if !corrupt {
		t.Fatalf("corrupt file must return corrupt=true")
	}
	if !reflect.DeepEqual(ws, Default()) {
		t.Fatalf("corrupt file must return Default(); got %#v", ws)
	}

	orig := filepath.Join(dir, "workspaces", "default.toml")
	if _, err := os.Stat(orig); !os.IsNotExist(err) {
		t.Fatalf("corrupt default.toml must be renamed away; still present (err=%v)", err)
	}
	if _, err := os.Stat(orig + ".bak"); err != nil {
		t.Fatalf("corrupt file must be preserved as default.toml.bak; got err=%v", err)
	}
}

// TestCorruptRecoveryRenameFailsOverwrites (WR-06): when the .bak rename fails,
// Load must not leave the corrupt file in place (which would re-warn forever).
// It falls back to overwriting the file with serialized defaults via the atomic
// writer, so a SECOND Load decodes cleanly and is NOT reported corrupt.
func TestCorruptRecoveryRenameFailsOverwrites(t *testing.T) {
	dir := t.TempDir()
	copyFixture(t, dir, "corrupt.toml")

	// Force the rename step to fail so the overwrite fallback runs.
	orig := renameFn
	renameFn = func(string, string) error { return errors.New("rename refused") }
	t.Cleanup(func() { renameFn = orig })

	// First Load: corrupt detected; rename fails; defaults written over the file.
	_, corrupt, err := Load(dir)
	if err != nil {
		t.Fatalf("first Load ioErr on corrupt file (should be nil): %v", err)
	}
	if !corrupt {
		t.Fatalf("first Load must report corrupt=true")
	}

	p := filepath.Join(dir, "workspaces", "default.toml")
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("file should have been overwritten with defaults, not left missing: %v", err)
	}

	// Second Load: the file now decodes cleanly — NOT corrupt, no permanent warn.
	ws2, corrupt2, err := Load(dir)
	if err != nil {
		t.Fatalf("second Load ioErr: %v", err)
	}
	if corrupt2 {
		t.Fatalf("after overwrite fallback the file must decode cleanly (corrupt=false) — WR-06")
	}
	// The overwritten file is serialized defaults; a TOML round-trip materializes
	// the nil slices in Default() as empty (non-nil) slices, so compare the
	// meaningful fields rather than reflect.DeepEqual against Default().
	if ws2.Version != 1 || ws2.Theme != "miami-1984" || len(ws2.Folders) != 0 {
		t.Fatalf("overwritten file must hold defaults; got %#v", ws2)
	}
}

// TestSaveRoundTrip: Save into a dir that did NOT pre-exist (MkdirAll covers
// Pitfall 6) then Load returns the same ws, corrupt=false.
func TestSaveRoundTrip(t *testing.T) {
	// Nest into a not-yet-created subdir so MkdirAll must create the chain.
	dir := filepath.Join(t.TempDir(), "fresh", "config")

	want := Workspace{
		Version: 1,
		Folders: []string{"/home/dev/a", "/home/dev/b"},
		Theme:   "miami-1984",
		LastSearch: LastSearch{
			Query:    "needle",
			Includes: []string{"*.go"},
			Excludes: []string{"vendor/**"},
			Case:     true,
			Word:     true,
			Regex:    false,
		},
	}

	if err := Save(dir, want); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, corrupt, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if corrupt {
		t.Fatalf("a just-saved file must not be corrupt")
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("save/load round-trip mismatch:\n got %#v\nwant %#v", got, want)
	}
}

// TestScopePersistsRoundTrip (D-21): a Workspace whose LastSearch.Scope holds a
// remembered folder path Save→Load round-trips that field byte-for-byte; an OLD
// file with no `scope` key Loads with Scope=="" (forward-compat, strict decode does
// not error).
func TestScopePersistsRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fresh", "config")

	want := Workspace{
		Version: 1,
		Folders: []string{"/proj/x", "/proj/y"},
		Theme:   "miami-1984",
		LastSearch: LastSearch{
			Query:    "needle",
			Includes: []string{"*.go"},
			Excludes: []string{"vendor/**"},
			Scope:    "/proj/x", // the remembered per-folder scope (D-21)
		},
	}
	if err := Save(dir, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, corrupt, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if corrupt {
		t.Fatalf("a just-saved file must not be corrupt")
	}
	if got.LastSearch.Scope != "/proj/x" {
		t.Fatalf("scope must round-trip: got %q, want %q", got.LastSearch.Scope, "/proj/x")
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("scope round-trip mismatch:\n got %#v\nwant %#v", got, want)
	}

	// An OLD file (good.toml, no `scope` key) decodes cleanly with Scope=="".
	old := t.TempDir()
	copyFixture(t, old, "good.toml")
	ws, corrupt, err := Load(old)
	if err != nil {
		t.Fatalf("Load old file: %v", err)
	}
	if corrupt {
		t.Fatalf("an old file without a scope key must NOT be reported corrupt (forward-compat)")
	}
	if ws.LastSearch.Scope != "" {
		t.Fatalf("an old file without a scope key must leave Scope==\"\": got %q", ws.LastSearch.Scope)
	}
}

// TestLoadMissingIsFresh: Load on an empty temp dir (no file) returns
// (Default(), false, nil) — fs.ErrNotExist is a fresh start, NOT corrupt.
func TestLoadMissingIsFresh(t *testing.T) {
	dir := t.TempDir()

	ws, corrupt, err := Load(dir)
	if err != nil {
		t.Fatalf("Load on missing file returned ioErr (should be nil): %v", err)
	}
	if corrupt {
		t.Fatalf("missing file must NOT be treated as corrupt (fresh start)")
	}
	if !reflect.DeepEqual(ws, Default()) {
		t.Fatalf("missing file must return Default(); got %#v", ws)
	}
}
