package workspace

import "os"

// FolderState is the runtime validation result for one workspace folder: its
// stored path plus a Missing flag computed by stat'ing it on launch/modal-open.
// Missing-ness is RUNTIME-ONLY — it is never persisted to TOML (the Workspace
// schema stores only the path); recomputing it here keeps a moved/deleted
// folder visible-but-flagged instead of silently dropped (D-08).
type FolderState struct {
	Path    string // the stored folder path, verbatim (D-08)
	Missing bool   // true if the path does not exist or is not a directory (D-08, runtime-only)
}

// ReValidate stat-checks each folder and returns a FolderState per input, in the
// SAME order, with the SAME length — it FLAGS missing folders, it NEVER prunes
// them (D-08). A path that does not exist OR exists but is not a directory is
// flagged Missing. It is pure beyond the stat syscalls: it allocates a fresh
// slice and has no side effects, mirroring search.BuildArgs' pure-mapper idiom.
//
// This package only stat's paths; it never opens, traverses, or resolves
// symlinks (T-04-05 — scope decisions are enforced app-side).
func ReValidate(folders []string) []FolderState {
	out := make([]FolderState, len(folders))
	for i, p := range folders {
		fi, err := os.Stat(p)
		out[i] = FolderState{Path: p, Missing: err != nil || !fi.IsDir()}
	}
	return out
}
