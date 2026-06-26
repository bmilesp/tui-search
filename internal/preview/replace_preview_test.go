package preview

import (
	"strings"
	"testing"

	udiff "github.com/aymanbagabas/go-udiff"

	"tui-search/internal/replace"
	"tui-search/internal/search"
	"tui-search/internal/theme"
)

// Wave 12 (plan 05-12 Task 2) RED tests for the D-30 in-memory replaced preview.
// ReplaceLoadCmd applies the SAME FileEdits the apply uses (udiff.ApplyBytes — D-06
// preview==apply) to the file bytes IN-MEMORY (nothing written) and emits a
// PreviewLoadedMsg whose Submatches are the REPLACED spans (so the pane paints the
// would-be result with the replaced text highlighted like a match). A Hash/TOCTOU
// mismatch falls back to the ORIGINAL bytes + original submatch (never a stale apply).

// runReplaceLoad runs ReplaceLoadCmd(...)() against a real temp file and asserts a
// PreviewLoadedMsg came back, returning it for field assertions.
func runReplaceLoad(t *testing.T, m search.Match, fe replace.FileEdits) PreviewLoadedMsg {
	t.Helper()
	st := MiamiChromaStyle(theme.Miami1984())
	msg := ReplaceLoadCmd(1, m, fe, 80, 40, st)()
	loaded, ok := msg.(PreviewLoadedMsg)
	if !ok {
		t.Fatalf("expected PreviewLoadedMsg, got %T (%+v)", msg, msg)
	}
	if loaded.Epoch != 1 {
		t.Fatalf("loaded msg must carry the request epoch (1); got %d", loaded.Epoch)
	}
	return loaded
}

// joined strips ANSI and joins the rendered Lines so content assertions are robust to
// the Chroma SGR codes the highlight path may emit.
func joinedPlain(lines []string) string {
	return stripControls(strings.Join(lines, "\n"))
}

// TestReplaceLoad_AppliesReplacement (D-30/D-06): with a single edit replacing "bar"
// with "QUX", the previewed Lines contain "QUX" and NOT the original matched token
// "bar", and the Submatches on LineNumber cover the replaced span (mapping to the
// "QUX" cells, not the original "bar").
func TestReplaceLoad_AppliesReplacement(t *testing.T) {
	orig := []byte("foo bar baz\n")
	p := writeTemp(t, "a.go", orig)
	fe := replace.FileEdits{
		Path:  p,
		Edits: []udiff.Edit{{Start: 4, End: 7, New: "QUX"}},
		Hash:  replace.Hash(orig),
	}
	m := search.Match{Path: p, LineNumber: 1, Submatches: []search.ByteRange{{Start: 4, End: 7}}}

	loaded := runReplaceLoad(t, m, fe)

	content := joinedPlain(loaded.Lines)
	if !strings.Contains(content, "QUX") {
		t.Fatalf("preview must show the REPLACED text %q; content=%q", "QUX", content)
	}
	if strings.Contains(content, "bar") {
		t.Fatalf("preview must NOT show the original matched token %q (it was replaced); content=%q", "bar", content)
	}
	if loaded.LineNumber != 1 {
		t.Fatalf("LineNumber should center on the first replaced line (1); got %d", loaded.LineNumber)
	}
	if len(loaded.Submatches) != 1 {
		t.Fatalf("exactly one replaced span on the line; got %d", len(loaded.Submatches))
	}
	// The replaced span "QUX" sits where "bar" was: bytes [4,7) on the line — but length
	// is len("QUX")==3, same as "bar" here, so the line-relative span is [4,7).
	got := loaded.Submatches[0]
	if got.Start != 4 || got.End != 7 {
		t.Fatalf("replaced span must cover the QUX cells [4,7); got [%d,%d)", got.Start, got.End)
	}
	// The replaced span must point at "QUX" in the replaced line, not the original.
	line0 := stripControls(loaded.Lines[0])
	if got.End <= len(line0) && line0[got.Start:got.End] != "QUX" {
		t.Fatalf("replaced span must index the QUX text; got %q", line0[got.Start:got.End])
	}
}

// TestReplaceLoad_MultiEditOffsets (D-30): two edits on different lines, one longer and
// one shorter than the original, prove the running-delta offset math lands each replaced
// span on the correct line at the correct columns.
func TestReplaceLoad_MultiEditOffsets(t *testing.T) {
	// Line 1: "foo bar\n" (bytes 0..7, newline at 7)
	// Line 2: "qux\n"     (bytes 8..11, newline at 11)
	orig := []byte("foo bar\nqux\n")
	p := writeTemp(t, "multi.go", orig)
	// Edit A: replace "bar" [4,7) on line 1 with "LONGER" (longer than original).
	// Edit B: replace "qux" [8,11) on line 2 with "Q" (shorter than original).
	fe := replace.FileEdits{
		Path: p,
		Edits: []udiff.Edit{
			{Start: 4, End: 7, New: "LONGER"},
			{Start: 8, End: 11, New: "Q"},
		},
		Hash: replace.Hash(orig),
	}
	m := search.Match{Path: p, LineNumber: 1, Submatches: []search.ByteRange{{Start: 4, End: 7}}}

	loaded := runReplaceLoad(t, m, fe)

	content := joinedPlain(loaded.Lines)
	if !strings.Contains(content, "LONGER") || !strings.Contains(content, "Q") {
		t.Fatalf("both replacements must appear; content=%q", content)
	}
	if strings.Contains(content, "bar") || strings.Contains(content, "qux") {
		t.Fatalf("original tokens must be gone; content=%q", content)
	}
	// The first replaced span centers the pane on line 1.
	if loaded.LineNumber != 1 {
		t.Fatalf("LineNumber should be the first replaced line (1); got %d", loaded.LineNumber)
	}
	// The first replaced span on line 1 covers "LONGER" at columns [4, 10).
	if len(loaded.Submatches) == 0 {
		t.Fatalf("line 1 must carry the LONGER replaced span")
	}
	sm := loaded.Submatches[0]
	line0 := stripControls(loaded.Lines[0])
	if sm.End > len(line0) || line0[sm.Start:sm.End] != "LONGER" {
		t.Fatalf("first replaced span must index LONGER on line 1; got %q (span [%d,%d), line=%q)", safeSlice(line0, sm.Start, sm.End), sm.Start, sm.End, line0)
	}
}

// TestReplaceLoad_TOCTOUFallsBackToOriginal (D-30 safety / preview==apply): when the
// on-disk bytes no longer match the derive-time Hash, the preview must show the ORIGINAL
// file with the original submatch — NOT a stale apply the on-disk write would refuse.
func TestReplaceLoad_TOCTOUFallsBackToOriginal(t *testing.T) {
	orig := []byte("foo bar baz\n")
	p := writeTemp(t, "stale.go", orig)
	fe := replace.FileEdits{
		Path:  p,
		Edits: []udiff.Edit{{Start: 4, End: 7, New: "QUX"}},
		Hash:  replace.Hash([]byte("DIFFERENT CONTENT")), // mismatched on purpose
	}
	m := search.Match{Path: p, LineNumber: 1, Submatches: []search.ByteRange{{Start: 4, End: 7}}}

	loaded := runReplaceLoad(t, m, fe)

	content := joinedPlain(loaded.Lines)
	if !strings.Contains(content, "bar") {
		t.Fatalf("a TOCTOU mismatch must preview the ORIGINAL bytes (still containing %q); content=%q", "bar", content)
	}
	if strings.Contains(content, "QUX") {
		t.Fatalf("a TOCTOU mismatch must NOT paint the stale replacement; content=%q", content)
	}
	if len(loaded.Submatches) != 1 || loaded.Submatches[0].Start != 4 || loaded.Submatches[0].End != 7 {
		t.Fatalf("TOCTOU fallback must keep the ORIGINAL submatch [4,7); got %+v", loaded.Submatches)
	}
}

// safeSlice returns s[a:b] clamped to the string bounds, for failure messages.
func safeSlice(s string, a, b int) string {
	if a < 0 {
		a = 0
	}
	if b > len(s) {
		b = len(s)
	}
	if a >= b {
		return ""
	}
	return s[a:b]
}
