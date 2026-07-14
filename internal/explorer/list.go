// Package explorer is the tested data engine for Phase 5.1 (file-explorer). It
// turns a single directory path into ripgrep argv (list.go BuildListArgs), derives
// one level of immediate children from `rg --files` NUL output (list.go
// DeriveChildren), merges empty / all-ignored-content non-ignored subdirectories
// back in for VS Code parity (list.go MergeDirs), and runs the whole listing —
// the rg shell-out plus an os.ReadDir empty-dir probe — off the Bubble Tea Update
// loop behind a seam-injectable tea.Cmd (run.go ListDirCmd).
//
// ripgrep is the SINGLE source of truth for the ignore/dotfile decision AND for
// the per-subdir empty-vs-itself-gitignored decision (D-06). There is NO Go glob
// or gitignore engine here — the tree honors exactly what `rg --files --hidden`
// surfaces, minus the .git dir, plus empty non-ignored folders (VS Code always
// shows empty folders). This package mirrors internal/search (args.go + stream.go)
// so the app layer stays thin.
package explorer

import (
	"path/filepath"
	"sort"
	"strings"
)

// Child is one immediate entry under a listed directory: a display name (the first
// path segment relative to the listed dir) and whether it is a directory. It is the
// typed contract the tree pane (Plan 02) renders and the app (Plans 03/04) navigates.
type Child struct {
	Name  string
	IsDir bool
}

// BuildListArgs maps a single absolute directory to the exact ripgrep listing argv.
// It is PURE: no Bubble Tea, no global state, a fresh slice every call, fully
// table-testable — mirroring internal/search/args.go BuildArgs.
//
// Order (verified against rg 14.1.0, RESEARCH §"Build the listing argv"):
//
//	--files --hidden -g !.git --null -- <absDir>
//
//   - --files  : list files rg would search (honors .gitignore) instead of matching
//   - --hidden : show dotfiles (D-06 superset — search's BuildArgs deliberately omits
//     this; the tree ADDS it, making the tree a superset of search visibility)
//   - -g !.git : suppress the .git directory (the one dir users never browse)
//   - --null   : NUL-delimit paths so a filename with a newline can't corrupt parsing
//   - --        : guards a leading-dash directory name (CLAUDE.md); rg treats absDir
//     literally, never as a flag
//
// A4 (Claude discretion, RESOLVED): BuildListArgs takes ONLY absDir. The search
// bar's include/exclude globs are NOT threaded in — the tree is a pure file browser
// honoring only .gitignore + --hidden − .git.
func BuildListArgs(absDir string) []string {
	return []string{"--files", "--hidden", "-g", "!.git", "--null", "--", absDir}
}

// DeriveChildren turns rg's NUL-delimited `--files` stdout into the immediate
// children of absDir: one entry per distinct first path segment, deduped,
// directories first then files, each group case-insensitive alphabetical (VS Code
// default sort). It is PURE (no I/O, no globals).
//
// For each NUL-separated absolute path it computes filepath.Rel(absDir, path) and
// takes the first segment via strings.Cut on the OS path separator; the Cut "found"
// bool marks a directory child (there was a deeper segment). Skips: an empty
// segment, a path equal to absDir (Rel "."), and any path that escapes absDir
// (Rel error or a ".." parent-escape first segment) so an out-of-scope path never
// leaks a child. Dedupe is by name (a name seen as a dir is not re-added as a file).
func DeriveChildren(absDir string, nulOutput []byte) []Child {
	seen := make(map[string]bool)
	var dirs, files []Child

	for _, raw := range strings.Split(string(nulOutput), "\x00") {
		if raw == "" {
			continue
		}
		rel, err := filepath.Rel(absDir, raw)
		if err != nil {
			continue // path not expressible under absDir → out of scope
		}
		// First path segment; found==true means there was a deeper segment (dir).
		first, _, isDir := strings.Cut(rel, string(filepath.Separator))
		if first == "" || first == "." || first == ".." {
			continue // empty, absDir itself, or a parent-escape → skip
		}
		if seen[first] {
			continue
		}
		seen[first] = true
		child := Child{Name: first, IsDir: isDir}
		if isDir {
			dirs = append(dirs, child)
		} else {
			files = append(files, child)
		}
	}

	sortByNameFold(dirs)
	sortByNameFold(files)
	return append(dirs, files...)
}

// MergeDirs folds a set of extra directory names (the empty / all-ignored-content
// non-ignored subdirs probed in run.go) into an existing child set so they render
// as browsable nodes (VS Code parity). It is PURE.
//
// Each name in extraDirNames becomes a directory child, added only if no existing
// Child already has that Name (dedupe against both dir and file children). The
// combined directory group is then re-sorted case-insensitive alphabetical and the
// existing files are appended after it, preserving their DeriveChildren order.
//
// A nil / empty extraDirNames is a NO-OP: children is returned unchanged, in order
// (so the exit-0 no-empty-subdir and exit-1 no-subdir cases in run.go behave
// exactly as DeriveChildren left them, with no re-sort).
func MergeDirs(children []Child, extraDirNames []string) []Child {
	if len(extraDirNames) == 0 {
		return children
	}

	existing := make(map[string]bool, len(children))
	for _, c := range children {
		existing[c.Name] = true
	}

	var dirs, files []Child
	for _, c := range children {
		if c.IsDir {
			dirs = append(dirs, c)
		} else {
			files = append(files, c)
		}
	}
	for _, name := range extraDirNames {
		if existing[name] {
			continue // already present (as a dir or file child) → skip
		}
		existing[name] = true
		dirs = append(dirs, Child{Name: name, IsDir: true})
	}

	sortByNameFold(dirs)
	return append(dirs, files...)
}

// sortByNameFold sorts children in place by case-insensitive name (strings.ToLower
// compare) — the VS Code default alphabetical sort applied within a group.
func sortByNameFold(cs []Child) {
	sort.SliceStable(cs, func(i, j int) bool {
		return strings.ToLower(cs[i].Name) < strings.ToLower(cs[j].Name)
	})
}
