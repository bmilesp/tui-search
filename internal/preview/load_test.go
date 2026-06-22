package preview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tui-search/internal/search"
	"tui-search/internal/theme"
)

// Wave 0 (plan 03-00) RED tests for the load+classify+highlight core. They are
// the executable contract that plan 03-01 (classify + plain path) and plan 03-02
// (Chroma lex path) turn GREEN. They reference the real public API stubbed in
// Task 2 (ReadAndHighlight, PreviewLoadedMsg, MiamiChromaStyle) and assert the
// classify outcomes + the verbatim UI-SPEC §Copywriting degrade strings.
//
// These tests fail RED against the Wave 0 stub (ReadAndHighlight returns a bare
// PreviewErrMsg and does no I/O), which is the intended Wave 0 state.
//
// No rg subprocess is ever spawned; these read small temp files only.

// writeTemp writes b to a temp file under t.TempDir() with the given name and
// returns its path, so the table cases can exercise the real os.ReadFile path
// the load Cmd uses without touching the repo tree.
func writeTemp(t *testing.T, name string, b []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatalf("write temp %s: %v", name, err)
	}
	return p
}

// loadedOrFail runs ReadAndHighlight and asserts it returned a PreviewLoadedMsg
// (not an error/stale message), returning it for further field assertions.
func loadedOrFail(t *testing.T, m search.Match, style any) PreviewLoadedMsg {
	t.Helper()
	st := MiamiChromaStyle(theme.Miami1984())
	msg := ReadAndHighlight(1, m, 80, 40, st)
	loaded, ok := msg.(PreviewLoadedMsg)
	if !ok {
		t.Fatalf("expected PreviewLoadedMsg, got %T (%+v)", msg, msg)
	}
	if loaded.Epoch != 1 {
		t.Fatalf("loaded msg must carry the request epoch (1); got %d", loaded.Epoch)
	}
	return loaded
}

// TestLoad_Binary (PRV-01 / D-08): a file with NUL/non-UTF8 bytes must NOT be
// lexed; it falls back to plain text with the verbatim binary notice and still
// yields non-empty Lines so the pane shows something.
func TestLoad_Binary(t *testing.T) {
	p := writeTemp(t, "blob.bin", []byte{0x00, 0x01, 0x02, 'h', 'i', 0x00, 0xff, 0xfe})
	m := search.Match{Path: p, LineNumber: 1, Line: "hi"}

	loaded := loadedOrFail(t, m, nil)
	if loaded.Lexed {
		t.Fatalf("binary/non-UTF8 file must NOT be Lexed (D-08)")
	}
	if loaded.Notice != "Binary or unrecognized file — showing plain text." {
		t.Fatalf("binary notice must be the verbatim UI-SPEC copy; got %q", loaded.Notice)
	}
	if len(loaded.Lines) == 0 {
		t.Fatalf("plain fallback must still produce non-empty Lines (D-08)")
	}
}

// TestLoad_LargeDegrade (D-09 / SC-4): a file over the size threshold must skip
// highlighting (Lexed=false) and carry the verbatim large-file notice so the UI
// never freezes lexing a multi-MB blob.
func TestLoad_LargeDegrade(t *testing.T) {
	// 4 MB of valid ASCII — comfortably over any sane ~256KB–1MB threshold (D-09).
	big := []byte(strings.Repeat("package main\nfunc main() {}\n", 160_000))
	p := writeTemp(t, "huge.go", big)
	m := search.Match{Path: p, LineNumber: 1, Line: "package main"}

	loaded := loadedOrFail(t, m, nil)
	if loaded.Lexed {
		t.Fatalf("oversized file must NOT be Lexed (D-09)")
	}
	if loaded.Notice != "Large file — showing plain text." {
		t.Fatalf("large-file notice must be the verbatim UI-SPEC copy; got %q", loaded.Notice)
	}
	if len(loaded.Lines) == 0 {
		t.Fatalf("large-file plain fallback must still produce Lines (D-09)")
	}
}

// TestStripControls_C1 (WR-01 / T-03-01-01): the plain-path control stripper must
// drop 8-bit C1 controls (U+0080–U+009F) — especially U+009B, the single-byte CSI
// introducer — that survive ansi.Strip when encoded as valid UTF-8. A terminal in
// 8-bit mode would otherwise honor "U+009B 31 m" as an SGR escape from untrusted
// file content. Tabs and ordinary printables must be preserved.
func TestStripControls_C1(t *testing.T) {
	// "\u009b" is the 8-bit single-byte CSI introducer; followed by "31m" it is a
	// valid-UTF-8 SGR injection. The C1 controls (U+0080 to U+009F) survive
	// ansi.Strip (which targets the 7-bit ESC[ form) and must be dropped here.
	in := "a\u009b31mRED\u009b0m\tz"
	got := stripControls(in)
	// Every C1 control must be removed.
	for r := rune(0x80); r <= 0x9f; r++ {
		if strings.ContainsRune(got, r) {
			t.Fatalf("C1 control U+%04X must be stripped (WR-01); got %q", r, got)
		}
	}
	// Printables and the tab survive (only the C1 bytes are removed).
	if want := "a31mRED0m\tz"; got != want {
		t.Fatalf("stripControls must keep printables + tab; got %q want %q", got, want)
	}
}

// TestHighlightFile_Go (PRV-01 / SC-1): a small Go snippet under threshold must
// be Chroma-highlighted (Lexed=true) with the source line count preserved (one
// rendered string per source line) so the gutter/centering line up.
func TestHighlightFile_Go(t *testing.T) {
	src := "package main\n\nfunc main() {\n\tprintln(\"hi\")\n}\n"
	p := writeTemp(t, "main.go", []byte(src))
	m := search.Match{Path: p, LineNumber: 4, Line: "\tprintln(\"hi\")"}

	loaded := loadedOrFail(t, m, nil)
	if !loaded.Lexed {
		t.Fatalf("a small Go file must be Chroma-highlighted (SC-1)")
	}
	// "package main\n\nfunc main() {\n\tprintln(...)\n}\n" → 5 content lines.
	wantLines := strings.Count(strings.TrimRight(src, "\n"), "\n") + 1
	if len(loaded.Lines) != wantLines {
		t.Fatalf("Lexed Lines must preserve source line count: got %d want %d",
			len(loaded.Lines), wantLines)
	}
	if loaded.LineNumber != 4 {
		t.Fatalf("LineNumber must echo the matched line (4); got %d", loaded.LineNumber)
	}
}
