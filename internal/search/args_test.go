package search

import (
	"reflect"
	"testing"
)

// Wave 0 RED tests for SRCH-01/03/04/05/08/09 (argv builder, RESEARCH §Q5).
//
// These FAIL until args.go implements BuildArgs. They mirror the pure,
// table-tested style of internal/app/layout.go (TestLayoutSplit): named subtests
// asserting on a deterministic []string output.

func TestBuildArgs(t *testing.T) {
	// Basic: regex OFF (default toggle states all false) → --json -i -F -- query path.
	got := BuildArgs(SearchOpts{Query: "foo", Paths: []string{"."}})
	want := []string{"--json", "-i", "-F", "--", "foo", "."}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("BuildArgs basic\n got: %v\nwant: %v", got, want)
	}
}

func TestToggleFlags(t *testing.T) {
	cases := []struct {
		name string
		opts SearchOpts
		want []string
	}{
		{
			name: "case sensitive ON → -s, no -i",
			opts: SearchOpts{Query: "q", CaseSensitive: true, Paths: []string{"."}},
			want: []string{"--json", "-s", "-F", "--", "q", "."},
		},
		{
			name: "case sensitive OFF → -i",
			opts: SearchOpts{Query: "q", CaseSensitive: false, Paths: []string{"."}},
			want: []string{"--json", "-i", "-F", "--", "q", "."},
		},
		{
			name: "whole word ON appends -w",
			opts: SearchOpts{Query: "q", WholeWord: true, Paths: []string{"."}},
			want: []string{"--json", "-i", "-w", "-F", "--", "q", "."},
		},
		{
			name: "regex ON omits -F",
			opts: SearchOpts{Query: "q.*", Regex: true, Paths: []string{"."}},
			want: []string{"--json", "-i", "--", "q.*", "."},
		},
		{
			name: "regex OFF appends -F (fixed-strings)",
			opts: SearchOpts{Query: "a.b", Regex: false, Paths: []string{"."}},
			want: []string{"--json", "-i", "-F", "--", "a.b", "."},
		},
		{
			name: "all toggles on: -s -w, no -F",
			opts: SearchOpts{Query: "q", CaseSensitive: true, WholeWord: true, Regex: true, Paths: []string{"."}},
			want: []string{"--json", "-s", "-w", "--", "q", "."},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := BuildArgs(c.opts)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("\n got: %v\nwant: %v", got, c.want)
			}
		})
	}
}

func TestGlobs(t *testing.T) {
	cases := []struct {
		name string
		opts SearchOpts
		want []string
	}{
		{
			name: "include glob → -g pat",
			opts: SearchOpts{Query: "q", Includes: []string{"*.go"}, Paths: []string{"."}},
			want: []string{"--json", "-i", "-F", "-g", "*.go", "--", "q", "."},
		},
		{
			name: "exclude glob → -g !pat",
			opts: SearchOpts{Query: "q", Excludes: []string{"vendor"}, Paths: []string{"."}},
			want: []string{"--json", "-i", "-F", "-g", "!vendor", "--", "q", "."},
		},
		{
			name: "multiple includes and excludes in order",
			opts: SearchOpts{
				Query:    "q",
				Includes: []string{"*.go", "*.md"},
				Excludes: []string{"node_modules", "*.min.js"},
				Paths:    []string{"."},
			},
			want: []string{
				"--json", "-i", "-F",
				"-g", "*.go", "-g", "*.md",
				"-g", "!node_modules", "-g", "!*.min.js",
				"--", "q", ".",
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := BuildArgs(c.opts)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("\n got: %v\nwant: %v", got, c.want)
			}
		})
	}
}

// TestLeadingDashGuard verifies the "--" separator precedes the query so a
// leading-dash query is never parsed as a flag (CLAUDE.md / RESEARCH §Q5).
func TestLeadingDashGuard(t *testing.T) {
	got := BuildArgs(SearchOpts{Query: "-foo", Paths: []string{"."}})
	// Find the "--" separator; the query must come strictly after it.
	sep := -1
	for i, a := range got {
		if a == "--" {
			sep = i
			break
		}
	}
	if sep < 0 {
		t.Fatalf("BuildArgs must include a -- separator; got %v", got)
	}
	if sep+1 >= len(got) || got[sep+1] != "-foo" {
		t.Fatalf("query -foo must immediately follow --; got %v", got)
	}
}

// TestBuildArgsPure asserts BuildArgs returns a fresh slice (no shared backing
// array mutation across calls) — purity guarantee mirroring computeLayout.
func TestBuildArgsPure(t *testing.T) {
	o := SearchOpts{Query: "q", Includes: []string{"*.go"}, Paths: []string{"."}}
	a := BuildArgs(o)
	b := BuildArgs(o)
	if &a[0] == &b[0] {
		t.Fatalf("BuildArgs must return a fresh slice each call")
	}
	a[0] = "MUTATED"
	if b[0] == "MUTATED" {
		t.Fatalf("BuildArgs results must not share backing storage")
	}
}
