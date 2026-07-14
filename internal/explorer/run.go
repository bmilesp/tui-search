package explorer

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// run.go runs the whole directory listing OFF the Bubble Tea Update loop (D-08): a
// bounded `rg --files` shell-out plus an os.ReadDir empty-dir probe/merge, behind
// two package-level seams (runRG, readDir) that tests reassign so no real rg spawns
// and no real disk is read (mirrors internal/search/stream.go's runRG idiom).

// DirListedMsg is the epoch-stamped result of one ListDirCmd run (implements
// tea.Msg implicitly). Epoch is echoed unchanged so the app can drop a stale return
// from a superseded listing (stale-drop is the app's job, Plan 03). On exit 2 Err
// holds the rg stderr first line and Entries is nil; otherwise Entries holds the
// merged immediate children and Err is "".
type DirListedMsg struct {
	Epoch   int
	Path    string
	Entries []Child
	Err     string
}

// runRG is the injectable subprocess seam (default: spawn real rg). It captures the
// full stdout of a single bounded listing into a buffer (not a streaming pipe) and
// returns (stdout, exitCode, stderrFirstLine, startErr).
//
// SECURITY (T-51-01 / RESEARCH §V5): it invokes rg via
// exec.CommandContext(ctx, "rg", args...) with a []string argv and the
// BuildListArgs "--" separator. It NEVER uses `sh -c` and NEVER string-interpolates
// the directory path into a shell — an untrusted directory name cannot inject a
// shell command (the same no-shell contract as internal/search/stream.go). The
// per-subdir probe reuses this same seam + BuildListArgs, so subdir names cross the
// identical safe boundary.
//
// Exit semantics (verified rg 14.1.0): 0 = files found, 1 = no files (empty /
// all-ignored), 2 = real error (e.g. "rg: <dir>: Permission denied (os error 13)").
var runRG = func(ctx context.Context, args []string) (stdout []byte, code int, errLine string, err error) {
	cmd := exec.CommandContext(ctx, "rg", args...)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	runErr := cmd.Run()
	if runErr == nil {
		return out.Bytes(), 0, "", nil
	}
	if ec, ok := runErr.(interface{ ExitCode() int }); ok {
		code = ec.ExitCode()
	} else {
		code = 2 // could not start / non-exit failure → treat as error
	}
	if code == 2 {
		errLine = firstLine(errb.String())
		if errLine == "" {
			errLine = firstLine(runErr.Error())
		}
	}
	return out.Bytes(), code, errLine, runErr
}

// readDir is the injectable directory-enumeration seam (default: os.ReadDir). Tests
// reassign it to feed canned immediate entries with no real disk read. It exists so
// empty / all-ignored-content non-ignored subdirs — which recursive `rg --files`
// never surfaces — can still be probed and rendered (VS Code parity, A2/Q3).
var readDir = os.ReadDir

// ListDirCmd lists the immediate children of absDir entirely off the Update loop
// (D-08) and returns an epoch-stamped DirListedMsg. It:
//
//  1. runs `runRG(BuildListArgs(absDir))` and branches on exit code —
//     2 → error (Err = stderr first line, nil Entries, NO merge);
//     0 → children = DeriveChildren(absDir, stdout);
//     1 → children = nil (empty dir is NOT an error).
//  2. for exit 0 and 1, enumerates immediate subdirs via readDir(absDir) (a readDir
//     error is ignored — children pass through unchanged) and, for each subdir that
//     is NOT already a derived directory child, runs the empty-dir probe
//     `runRG(BuildListArgs(<subdir>))`. A probe that yields ZERO paths means the
//     subdir is empty or all-its-content is individually ignored → SHOW it; a probe
//     that yields ≥1 path means the subdir is itself gitignored (node_modules-style)
//     → HIDE it. ripgrep stays the single source of truth for the decision (D-06).
//  3. returns DirListedMsg with Entries = MergeDirs(children, shownSubdirs). MergeDirs
//     with an empty shown list leaves children untouched, so the exit-0 no-empty and
//     exit-1 no-subdir cases behave exactly as DeriveChildren left them.
func ListDirCmd(epoch int, absDir string) tea.Cmd {
	return func() tea.Msg {
		stdout, code, errLine, _ := runRG(context.Background(), BuildListArgs(absDir))
		if code == 2 {
			return DirListedMsg{Epoch: epoch, Path: absDir, Err: errLine} // no merge on error
		}

		var children []Child
		if code == 0 {
			children = DeriveChildren(absDir, stdout)
		}

		// Which names are already directory children (skip the probe for them).
		existingDirs := make(map[string]bool)
		for _, c := range children {
			if c.IsDir {
				existingDirs[c.Name] = true
			}
		}

		var shown []string
		if entries, rderr := readDir(absDir); rderr == nil {
			for _, e := range entries {
				if !e.IsDir() {
					continue // immediate gitignored/regular files stay hidden
				}
				name := e.Name()
				if existingDirs[name] {
					continue // already surfaced by the recursive listing
				}
				probeOut, probeCode, _, _ := runRG(context.Background(), BuildListArgs(filepath.Join(absDir, name)))
				if probeCode == 1 || !hasPaths(probeOut) {
					shown = append(shown, name) // empty / all-ignored-content → SHOW
				}
				// probe yielded ≥1 path → subdir is itself gitignored → HIDE (skip)
			}
		}

		return DirListedMsg{Epoch: epoch, Path: absDir, Entries: MergeDirs(children, shown)}
	}
}

// hasPaths reports whether NUL-delimited rg stdout contains at least one non-empty
// path segment (i.e. rg listed ≥1 file).
func hasPaths(nulOutput []byte) bool {
	for _, raw := range bytes.Split(nulOutput, []byte{0}) {
		if len(raw) > 0 {
			return true
		}
	}
	return false
}

// firstLine returns the first line of s (without the trailing newline), or "".
// Mirrors internal/search.firstLine (unexported there; duplicated for package
// independence — the same tiny helper, no cross-package coupling).
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
