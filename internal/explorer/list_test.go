package explorer

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Wave 1 RED tests for D-06 (the pure listing engine). They mirror the pure,
// table-tested style of internal/search/args_test.go: named subtests asserting on
// deterministic outputs. FAIL until list.go implements BuildListArgs /
// DeriveChildren / MergeDirs and the Child type.

// TestBuildListArgs asserts the exact 7-element argv (order-exact): the tree lists
// via `rg --files --hidden -g !.git --null -- <absDir>` so listing honors
// .gitignore, shows dotfiles, suppresses the .git dir, and NUL-delimits paths.
// The "--" guards a leading-dash directory name (CLAUDE.md). A4: takes ONLY absDir
// — the search bar's include/exclude globs are NOT threaded in.
func TestBuildListArgs(t *testing.T) {
	got := BuildListArgs("/abs/dir")
	want := []string{"--files", "--hidden", "-g", "!.git", "--null", "--", "/abs/dir"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("BuildListArgs\n got: %v\nwant: %v", got, want)
	}
}

// TestBuildListArgsPure asserts a fresh slice per call (no shared backing array).
func TestBuildListArgsPure(t *testing.T) {
	a := BuildListArgs("/x")
	b := BuildListArgs("/x")
	if &a[0] == &b[0] {
		t.Fatalf("BuildListArgs must return a fresh slice each call")
	}
	a[0] = "MUTATED"
	if b[0] == "MUTATED" {
		t.Fatalf("BuildListArgs results must not share backing storage")
	}
}

// TestDeriveChildren asserts immediate-children derivation: first path segment
// only, deduped, directories first then files, each case-insensitive alphabetical
// (VS Code default sort). Dotfiles (.gitignore/.github) surface; a path equal to
// absDir, an empty first segment, or a path outside absDir (Rel error) is skipped.
func TestDeriveChildren(t *testing.T) {
	nul := func(paths ...string) []byte {
		return []byte(strings.Join(paths, "\x00"))
	}

	cases := []struct {
		name    string
		absDir  string
		raw     []byte
		want    []Child
	}{
		{
			name:   "dirs-first, dedupe, dotfiles, case-insensitive sort",
			absDir: "/root",
			raw: nul(
				"/root/src/main.go",
				"/root/src/util.go", // dedupe: src already seen
				"/root/README.md",
				"/root/.gitignore",
				"/root/.github/ci.yml",
			),
			want: []Child{
				{".github", true},
				{"src", true},
				{".gitignore", false},
				{"README.md", false},
			},
		},
		{
			name:   "skip absDir itself, empty segments, and out-of-scope paths",
			absDir: "/root",
			raw: nul(
				"/root",             // equal to absDir → Rel "." → skip
				"/root/a.txt",       // file child
				"",                  // empty NUL segment → skip
				"/elsewhere/x.go",   // outside absDir → still a Rel but "../elsewhere/x.go"
			),
			want: []Child{
				{"a.txt", false},
			},
		},
		{
			name:   "case-insensitive dir sort: Zeta before alpha? no — a before Z",
			absDir: "/r",
			raw: nul(
				"/r/Zeta/f",
				"/r/alpha/f",
				"/r/Beta.txt",
				"/r/apple.txt",
			),
			want: []Child{
				{"alpha", true},
				{"Zeta", true},
				{"apple.txt", false},
				{"Beta.txt", false},
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := DeriveChildren(c.absDir, c.raw)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("DeriveChildren\n got: %v\nwant: %v", got, c.want)
			}
		})
	}
}

// TestDeriveChildrenOutOfScope makes the Rel-error / parent-escape skip explicit:
// a path that filepath.Rel cannot express under absDir without escaping must not
// leak an ".." segment as a child.
func TestDeriveChildrenOutOfScope(t *testing.T) {
	// On the same volume, Rel("/root", "/elsewhere/x") = "../elsewhere/x"; the
	// first segment ".." must be rejected (not surfaced as a browsable child).
	rel, _ := filepath.Rel("/root", "/elsewhere/x")
	if !strings.HasPrefix(rel, "..") {
		t.Skipf("platform Rel gave %q; test assumes a parent-escape prefix", rel)
	}
	got := DeriveChildren("/root", []byte("/elsewhere/x"))
	for _, ch := range got {
		if ch.Name == ".." || strings.HasPrefix(ch.Name, "..") {
			t.Fatalf("out-of-scope path leaked a %q child: %v", ch.Name, got)
		}
	}
}

// TestMergeDirs asserts the empty-dir merge seam: extra directory names fold into
// the child set, dedupe against existing dir children, and re-sort the directory
// group case-insensitive alphabetical BEFORE the (unchanged-order) files. A nil /
// empty extra list is a no-op returning the input order unchanged.
func TestMergeDirs(t *testing.T) {
	cases := []struct {
		name     string
		children []Child
		extra    []string
		want     []Child
	}{
		{
			name:     "fold two empty dirs, dirs-first re-sort",
			children: []Child{{"src", true}, {"README.md", false}},
			extra:    []string{"empty", "assets"},
			want: []Child{
				{"assets", true},
				{"empty", true},
				{"src", true},
				{"README.md", false},
			},
		},
		{
			name:     "dedupe extra against existing dir child",
			children: []Child{{"src", true}, {"a.txt", false}},
			extra:    []string{"src", "docs"},
			want: []Child{
				{"docs", true},
				{"src", true},
				{"a.txt", false},
			},
		},
		{
			name:     "nil extra is a no-op preserving order",
			children: []Child{{"src", true}, {"z.txt", false}, {"a.txt", false}},
			extra:    nil,
			want:     []Child{{"src", true}, {"z.txt", false}, {"a.txt", false}},
		},
		{
			name:     "empty extra is a no-op preserving order",
			children: []Child{{"b", true}, {"a", true}},
			extra:    []string{},
			want:     []Child{{"b", true}, {"a", true}},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := MergeDirs(c.children, c.extra)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("MergeDirs\n got: %v\nwant: %v", got, c.want)
			}
		})
	}
}
