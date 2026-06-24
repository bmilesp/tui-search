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
//   - Missing file (fs.ErrNotExist): fresh start — (Default(), false, nil). A
//     missing file is NOT corrupt; it is the first-launch case.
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
		backupCorrupt(p) // rename → .bak, never clobber (D-09)
		return Default(), true, nil
	}
	return ws, false, nil
}

// backupCorrupt renames a corrupt workspace file to path+".bak", never
// clobbering an existing backup (a prior .bak is preserved by falling back to a
// timestamped name — T-04-03 / D-09). It is best-effort: a rename failure must
// not crash startup (the caller already has Default() to fall back on).
func backupCorrupt(p string) {
	bak := p + ".bak"
	if _, err := os.Stat(bak); err == nil {
		bak = p + "." + time.Now().Format("20060102-150405") + ".bak" // don't clobber an old .bak
	}
	_ = os.Rename(p, bak) // best-effort; failure must not crash startup
}
