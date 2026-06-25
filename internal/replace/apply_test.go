package replace

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	udiff "github.com/aymanbagabas/go-udiff"
)

// deriveFor is a tiny test helper: it compiles a literal-mode pattern and derives
// the FileEdits (with the derive-time Hash) for orig, mirroring how the app's
// off-loop derive captures the batch the confirm modal later applies. Tests use
// it so the edits + Hash always come from the SAME bytes (the preview==apply /
// TOCTOU contract under test).
func deriveFor(t *testing.T, orig []byte, query, repl string) FileEdits {
	t.Helper()
	re, err := CompilePattern(query, false, true)
	if err != nil {
		t.Fatalf("CompilePattern(%q): %v", query, err)
	}
	edits, err := DeriveEdits(orig, re, []byte(repl), true)
	if err != nil {
		t.Fatalf("DeriveEdits: %v", err)
	}
	return FileEdits{Path: "", Edits: edits, Hash: Hash(orig)}
}

// TestAtomicPreserve_CRLF asserts the apply path operates on RAW bytes: a CRLF
// fixture keeps every \r outside the edited span (no line re-join, no CRLF→LF
// normalization — RPL-07 / Pitfall 5). Only the matched span changes.
func TestAtomicPreserve_CRLF(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "crlf.txt")
	orig := []byte("alpha foo beta\r\ngamma foo delta\r\n")
	if err := os.WriteFile(p, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	fe := deriveFor(t, orig, "foo", "bar")
	fe.Path = p

	applied, skip, err := ApplyFile(fe)
	if err != nil {
		t.Fatalf("ApplyFile err: %v", err)
	}
	if !applied || skip != "" {
		t.Fatalf("expected applied with no skip; got applied=%v skip=%q", applied, skip)
	}

	got, _ := os.ReadFile(p)
	want := "alpha bar beta\r\ngamma bar delta\r\n"
	if string(got) != want {
		t.Fatalf("CRLF not preserved / wrong splice:\n got %q\nwant %q", got, want)
	}
}

// TestAtomicPreserve_Permissions asserts WithExistingPermissions keeps a 0o755
// file's mode after the atomic write (RPL-07 — no permission drift to 0o644).
func TestAtomicPreserve_Permissions(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "script.sh")
	orig := []byte("#!/bin/sh\necho foo\n")
	if err := os.WriteFile(p, orig, 0o755); err != nil {
		t.Fatal(err)
	}
	fe := deriveFor(t, orig, "foo", "bar")
	fe.Path = p

	if _, _, err := ApplyFile(fe); err != nil {
		t.Fatalf("ApplyFile err: %v", err)
	}

	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o755 {
		t.Fatalf("mode not preserved: got %o want 0755", fi.Mode().Perm())
	}
	got, _ := os.ReadFile(p)
	if want := "#!/bin/sh\necho bar\n"; string(got) != want {
		t.Fatalf("content wrong: got %q want %q", got, want)
	}
}

// TestAtomicPreserve_TrailingNewline asserts the trailing-newline state outside
// the edited span survives (a file with no trailing \n keeps none).
func TestAtomicPreserve_TrailingNewline(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "no-nl.txt")
	orig := []byte("foo")
	if err := os.WriteFile(p, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	fe := deriveFor(t, orig, "foo", "bar")
	fe.Path = p

	if _, _, err := ApplyFile(fe); err != nil {
		t.Fatalf("ApplyFile err: %v", err)
	}
	got, _ := os.ReadFile(p)
	if string(got) != "bar" {
		t.Fatalf("trailing-newline state changed: got %q want %q", got, "bar")
	}
}

// TestTOCTOU_Skip asserts that when the on-disk bytes change between derive and
// apply (hash mismatch), ApplyFile skips and NEVER writes (D-11). It overrides
// the write seam to prove writeFn is not called on the skip path.
func TestTOCTOU_Skip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "race.txt")
	orig := []byte("hello foo world\n")
	if err := os.WriteFile(p, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	// Derive the edits + hash against orig.
	fe := deriveFor(t, orig, "foo", "bar")
	fe.Path = p

	// Mutate the file on disk AFTER deriving — the hash no longer matches.
	changed := []byte("hello foo world — edited externally\n")
	if err := os.WriteFile(p, changed, 0o644); err != nil {
		t.Fatal(err)
	}

	// Trip-wire: writeFn must not be called on a TOCTOU skip.
	origWriteFn := writeFn
	called := false
	writeFn = func(path string, data []byte, perm os.FileMode) error {
		called = true
		return origWriteFn(path, data, perm)
	}
	t.Cleanup(func() { writeFn = origWriteFn })

	applied, skip, err := ApplyFile(fe)
	if err != nil {
		t.Fatalf("ApplyFile err: %v", err)
	}
	if applied {
		t.Fatalf("changed-on-disk file must NOT be applied")
	}
	if skip != "toctou" {
		t.Fatalf("expected skip reason 'toctou'; got %q", skip)
	}
	if called {
		t.Fatalf("writeFn called on TOCTOU skip — file would be overwritten (D-11 violation)")
	}
	// The on-disk bytes must be the externally-edited ones, untouched.
	got, _ := os.ReadFile(p)
	if string(got) != string(changed) {
		t.Fatalf("TOCTOU-skipped file was modified: got %q want %q", got, changed)
	}
}

// TestBinarySkip asserts a file with a NUL byte / non-UTF8 bytes is auto-skipped
// and never written (D-14), using the exact preview-pane binary predicate.
func TestBinarySkip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "blob.bin")
	orig := []byte("foo\x00\xff\xfebar")
	if err := os.WriteFile(p, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	// Even with a derive that "matches", the binary gate must win first.
	fe := FileEdits{
		Path:  p,
		Edits: []udiff.Edit{{Start: 0, End: 3, New: "bar"}},
		Hash:  Hash(orig),
	}

	applied, skip, err := ApplyFile(fe)
	if err != nil {
		t.Fatalf("ApplyFile err: %v", err)
	}
	if applied {
		t.Fatalf("binary file must NOT be applied")
	}
	if skip != "binary" {
		t.Fatalf("expected skip reason 'binary'; got %q", skip)
	}
	got, _ := os.ReadFile(p)
	if string(got) != string(orig) {
		t.Fatalf("binary file was modified: got %q want %q", got, orig)
	}
}

// TestPreviewApply_FileWrite asserts the bytes ApplyFile writes equal
// udiff.ApplyBytes on the SAME edits the preview rendered (RPL-03 preview==apply):
// apply must use the identical edit set, not a re-derive. (The derive-level parity
// — two ApplyBytes calls byte-identical — is covered by TestPreviewApply in
// derive_test.go; this asserts the I/O write path reproduces it.)
func TestPreviewApply_FileWrite(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "multi.txt")
	orig := []byte("foo and foo and foo\nplain line\nfoo again\n")
	if err := os.WriteFile(p, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	fe := deriveFor(t, orig, "foo", "XX")
	fe.Path = p

	// The previewed bytes: the same edits applied to the same original (the exact
	// dry-run the inline diff is derived from).
	previewed, err := udiff.ApplyBytes(orig, fe.Edits)
	if err != nil {
		t.Fatalf("preview ApplyBytes: %v", err)
	}

	if _, _, err := ApplyFile(fe); err != nil {
		t.Fatalf("ApplyFile err: %v", err)
	}
	got, _ := os.ReadFile(p)
	if string(got) != string(previewed) {
		t.Fatalf("apply != preview:\n got %q\nwant %q", got, previewed)
	}
}

// TestApplyBatch_Classifies asserts ApplyBatch loops a mixed batch and sorts each
// file into OK / SkippedTOCTOU / SkippedBinary, so the confirm/status surface can
// report skips before & after apply (D-11/D-14, never destroy data silently).
func TestApplyBatch_Classifies(t *testing.T) {
	dir := t.TempDir()

	// OK file.
	okPath := filepath.Join(dir, "ok.txt")
	okOrig := []byte("foo here\n")
	if err := os.WriteFile(okPath, okOrig, 0o644); err != nil {
		t.Fatal(err)
	}
	okFE := deriveFor(t, okOrig, "foo", "bar")
	okFE.Path = okPath

	// TOCTOU file (derived, then mutated).
	racePath := filepath.Join(dir, "race.txt")
	raceOrig := []byte("foo there\n")
	if err := os.WriteFile(racePath, raceOrig, 0o644); err != nil {
		t.Fatal(err)
	}
	raceFE := deriveFor(t, raceOrig, "foo", "bar")
	raceFE.Path = racePath
	if err := os.WriteFile(racePath, []byte("foo there changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Binary file.
	binPath := filepath.Join(dir, "blob.bin")
	binOrig := []byte("foo\x00bar")
	if err := os.WriteFile(binPath, binOrig, 0o644); err != nil {
		t.Fatal(err)
	}
	binFE := FileEdits{Path: binPath, Edits: []udiff.Edit{{Start: 0, End: 3, New: "x"}}, Hash: Hash(binOrig)}

	done := ApplyBatch([]FileEdits{okFE, raceFE, binFE})
	if done.OK != 1 {
		t.Fatalf("OK count: got %d want 1", done.OK)
	}
	if len(done.SkippedTOCTOU) != 1 || done.SkippedTOCTOU[0] != racePath {
		t.Fatalf("SkippedTOCTOU: got %v want [%s]", done.SkippedTOCTOU, racePath)
	}
	if len(done.SkippedBinary) != 1 || done.SkippedBinary[0] != binPath {
		t.Fatalf("SkippedBinary: got %v want [%s]", done.SkippedBinary, binPath)
	}
	if len(done.Errors) != 0 {
		t.Fatalf("unexpected Errors: %v", done.Errors)
	}

	// The OK file is the only one written.
	if got, _ := os.ReadFile(okPath); string(got) != "bar here\n" {
		t.Fatalf("ok file content: got %q", got)
	}
}
