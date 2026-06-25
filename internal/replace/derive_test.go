package replace

import (
	"regexp"
	"testing"

	"github.com/aymanbagabas/go-udiff"
)

// Wave 0 RED tests for the pure replace engine (RPL-01/02, D-04/D-05/D-06, A1).
//
// These reference CompilePattern and DeriveEdits which do NOT yet exist, so the
// package fails to build (RED). Task 2 implements them and turns these GREEN. The
// tests mirror the pure, table-tested style of internal/search/args_test.go: named
// subtests asserting on deterministic output of a pure function.
//
// Coordinate discipline (Pitfall 2): every Edit.Start/End is a byte offset into
// the WHOLE original file bytes, never a per-line or rg offset. The derive is
// per-line (Pitfall 3 / A1) so the Go match set matches ripgrep's line semantics.

// compile is a tiny helper so the table tests don't repeat error handling.
func compile(t *testing.T, query string, regexOn, caseSensitive bool) *regexp.Regexp {
	t.Helper()
	re, err := CompilePattern(query, regexOn, caseSensitive)
	if err != nil {
		t.Fatalf("CompilePattern(%q) unexpected error: %v", query, err)
	}
	return re
}

// TestParity asserts A1: the Go per-line derive yields the same match count as
// ripgrep's line-oriented search for a representative fixture. The fixture has a
// known, hand-counted number of "foo" occurrences; DeriveEdits must produce one
// Edit per occurrence (3) — proving the per-line Go derive matches rg's count.
func TestParity(t *testing.T) {
	orig := []byte("foo bar foo\nno match here\nbaz foo qux\n")
	// "foo" appears on line 1 twice and line 3 once = 3 occurrences (rg would
	// report 3 matched submatches across 2 matched lines).
	re := compile(t, "foo", false, true)
	edits, err := DeriveEdits(orig, re, []byte("REP"), true)
	if err != nil {
		t.Fatalf("DeriveEdits error: %v", err)
	}
	if got, want := len(edits), 3; got != want {
		t.Fatalf("parity: got %d edits, want %d (rg line-count parity)", got, want)
	}
}

// TestPreviewApply asserts D-06: ApplyBytes(orig, edits) called twice on the SAME
// edits is byte-identical, AND applying the derived edits reproduces the expected
// post-replace fixture. This is the literal mechanism that makes preview==apply
// provable — the preview dry-run and the on-disk write are the same call.
func TestPreviewApply(t *testing.T) {
	orig := []byte("foo bar foo\nbaz foo qux\n")
	re := compile(t, "foo", false, true)
	edits, err := DeriveEdits(orig, re, []byte("X"), true)
	if err != nil {
		t.Fatalf("DeriveEdits error: %v", err)
	}

	first, err := udiff.ApplyBytes(orig, edits)
	if err != nil {
		t.Fatalf("ApplyBytes (first) error: %v", err)
	}
	second, err := udiff.ApplyBytes(orig, edits)
	if err != nil {
		t.Fatalf("ApplyBytes (second) error: %v", err)
	}
	if string(first) != string(second) {
		t.Fatalf("preview != apply: first=%q second=%q", first, second)
	}

	want := "X bar X\nbaz X qux\n"
	if string(first) != want {
		t.Fatalf("applied bytes mismatch\n got: %q\nwant: %q", first, want)
	}
}

// TestExpand asserts D-04: in regex mode $1/${name} expand via regexp.Expand and
// $$ yields a literal $; in literal mode a literal $ in the replacement stays a $.
func TestExpand(t *testing.T) {
	t.Run("numbered capture group", func(t *testing.T) {
		orig := []byte("ann@x bob@y\n")
		re := compile(t, `(\w+)@`, true, true)
		// ${1} braces are required to delimit group 1 from the following "_AT"
		// (Go's Expand longest-name rule reads bare "$1_AT" as group "1_AT").
		edits, err := DeriveEdits(orig, re, []byte("${1}_AT"), false)
		if err != nil {
			t.Fatalf("DeriveEdits error: %v", err)
		}
		got, err := udiff.ApplyBytes(orig, edits)
		if err != nil {
			t.Fatalf("ApplyBytes error: %v", err)
		}
		if want := "ann_ATx bob_ATy\n"; string(got) != want {
			t.Fatalf("$1 expand\n got: %q\nwant: %q", got, want)
		}
	})

	t.Run("named capture group", func(t *testing.T) {
		orig := []byte("ann@x\n")
		re := compile(t, `(?P<user>\w+)@`, true, true)
		edits, err := DeriveEdits(orig, re, []byte("${user}_AT"), false)
		if err != nil {
			t.Fatalf("DeriveEdits error: %v", err)
		}
		got, err := udiff.ApplyBytes(orig, edits)
		if err != nil {
			t.Fatalf("ApplyBytes error: %v", err)
		}
		if want := "ann_ATx\n"; string(got) != want {
			t.Fatalf("${name} expand\n got: %q\nwant: %q", got, want)
		}
	})

	t.Run("$$ is a literal dollar in regex mode", func(t *testing.T) {
		orig := []byte("price foo\n")
		re := compile(t, "foo", true, true)
		edits, err := DeriveEdits(orig, re, []byte("$$5"), false)
		if err != nil {
			t.Fatalf("DeriveEdits error: %v", err)
		}
		got, err := udiff.ApplyBytes(orig, edits)
		if err != nil {
			t.Fatalf("ApplyBytes error: %v", err)
		}
		if want := "price $5\n"; string(got) != want {
			t.Fatalf("$$ escape\n got: %q\nwant: %q", got, want)
		}
	})

	t.Run("literal mode leaves $ untouched", func(t *testing.T) {
		orig := []byte("price foo\n")
		// Literal mode: query matched verbatim (QuoteMeta), replacement NOT expanded.
		re := compile(t, "foo", false, true)
		edits, err := DeriveEdits(orig, re, []byte("$1 dollars"), true)
		if err != nil {
			t.Fatalf("DeriveEdits error: %v", err)
		}
		got, err := udiff.ApplyBytes(orig, edits)
		if err != nil {
			t.Fatalf("ApplyBytes error: %v", err)
		}
		if want := "price $1 dollars\n"; string(got) != want {
			t.Fatalf("literal $ preserve\n got: %q\nwant: %q", got, want)
		}
	})
}

// TestDivergenceGuard asserts D-05: a pattern Go RE2 cannot compile makes
// CompilePattern return a non-nil error (replace blocked), while a plain pattern
// compiles fine (replace allowed, search unaffected).
func TestDivergenceGuard(t *testing.T) {
	t.Run("lookahead is rejected by RE2", func(t *testing.T) {
		if _, err := CompilePattern(`foo(?=bar)`, true, true); err == nil {
			t.Fatal("expected lookahead pattern to fail CompilePattern (D-05 block)")
		}
	})

	t.Run("backreference is rejected by RE2", func(t *testing.T) {
		if _, err := CompilePattern(`(\w)\1`, true, true); err == nil {
			t.Fatal("expected backreference pattern to fail CompilePattern (D-05 block)")
		}
	})

	t.Run("plain pattern compiles", func(t *testing.T) {
		if _, err := CompilePattern(`foo[0-9]+`, true, true); err != nil {
			t.Fatalf("plain pattern should compile, got error: %v", err)
		}
	})

	t.Run("literal mode quotes regex metachars", func(t *testing.T) {
		// In literal mode the query is QuoteMeta'd, so even regex-special input
		// compiles fine and matches verbatim.
		if _, err := CompilePattern(`a(b`, false, true); err != nil {
			t.Fatalf("literal mode should quote-meta and compile, got error: %v", err)
		}
	})
}
