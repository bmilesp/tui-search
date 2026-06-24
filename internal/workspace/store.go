package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/google/renameio/v2"
	toml "github.com/pelletier/go-toml/v2"
)

// workspacesSubdir is the directory (under the caller-supplied config dir) that
// holds workspace files. The single Phase-4 file is default.toml; keeping it in
// a workspaces/ subdir lets Phase 7's named-workspace manager add sibling
// *.toml files beside it without migrating this one (RESEARCH A3, forward-compat).
const workspacesSubdir = "workspaces"

// defaultFile is the Phase-4 single-workspace filename.
const defaultFile = "default.toml"

// path returns the absolute workspace-file path under dir. dir is supplied by
// the caller (main.go passes config.ConfigDir()), never resolved here — this is
// the seam that keeps Save/Load t.TempDir-testable.
func path(dir string) string {
	return filepath.Join(dir, workspacesSubdir, defaultFile)
}

// Save writes ws to the workspace file under dir, atomically.
//
// It MkdirAll's the workspaces/ subdir FIRST (Pitfall 6 — renameio's temp file
// would otherwise fail on a never-created config dir), marshals to TOML, then
// writes via renameio.WriteFile (temp-on-same-fs + atomic rename) so a crash
// mid-write never leaves a half/0-byte file (T-04-02, CLAUDE.md "never destroy
// data silently"). A plain (non-atomic) overwrite is deliberately NOT used.
func Save(dir string, ws Workspace) error {
	if err := os.MkdirAll(filepath.Join(dir, workspacesSubdir), 0o755); err != nil {
		return err
	}
	data, err := toml.Marshal(ws)
	if err != nil {
		return err
	}
	return renameio.WriteFile(path(dir), data, 0o644)
}

// Load reads the workspace file under dir and returns (ws, corrupt, ioErr).
//
//   - Absent file (fs.ErrNotExist): fresh start — (Default(), false, nil). An
//     absent file is NOT corrupt; it is the first-launch case.
//   - Any other open error: (Default(), false, err) — surfaced to the caller.
//   - Decode error (strict, via DisallowUnknownFields): the file is corrupt or
//     hand-edited garbage. backupCorrupt renames it to a non-clobbering .bak and
//     we return (Default(), true, nil) — never partial-apply garbage (T-04-01 /
//     D-09). corrupt=true lets the app notify the user and start empty.
func Load(dir string) (Workspace, bool, error) {
	p := path(dir)
	f, err := os.Open(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Default(), false, nil // fresh start, not corrupt
		}
		return Default(), false, err
	}
	defer f.Close()

	dec := toml.NewDecoder(f)
	dec.DisallowUnknownFields()
	var ws Workspace
	if err := dec.Decode(&ws); err != nil {
		// Close the handle before we move/overwrite the file (the deferred Close
		// is harmless but the rename/write should not race the open descriptor).
		f.Close()
		recoverCorrupt(dir, p) // move → .bak, else overwrite with defaults (D-09 / WR-06)
		return Default(), true, nil
	}
	return ws, false, nil
}

// recoverCorrupt recovers from a corrupt workspace file so the NEXT launch is
// clean (WR-06). It first tries to rename the file to a non-clobbering .bak
// (preserving the corrupt bytes for inspection — T-04-03 / D-09). If the rename
// fails (e.g. read-only dir, unwritable .bak target), it falls back to
// overwriting the corrupt file with serialized defaults via the SAME atomic
// writer Save uses — so the file decodes cleanly next time and the user is not
// warned on every launch about a corrupt file that was never recovered. Both
// steps are best-effort: a failure must not crash startup (the caller already
// has Default() to fall back on), but unlike the old silent `_ = os.Rename`, the
// outcome now actually leaves the on-disk state recoverable.
func recoverCorrupt(dir, p string) {
	bak := p + ".bak"
	if _, err := os.Stat(bak); err == nil {
		bak = p + "." + time.Now().Format("20060102-150405") + ".bak" // don't clobber an old .bak
	}
	if err := renameFn(p, bak); err == nil {
		return // moved aside successfully — the corrupt bytes are preserved
	}
	// Rename failed: overwrite the corrupt file with defaults so it decodes next
	// launch instead of re-warning forever. Save MkdirAll's + atomic-writes.
	_ = Save(dir, Default())
}

// renameFn is the os.Rename seam (WR-06). Tests inject a failing rename to
// exercise the overwrite-with-defaults fallback without contriving a read-only
// filesystem.
var renameFn = os.Rename
