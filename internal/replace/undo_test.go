package replace

import (
	"os"
	"path/filepath"
	"testing"
)

// undo_test.go covers the RPL-06 / D-12 snapshot-restore contract: given the
// in-memory snapshot of each target file's ORIGINAL bytes (captured before the
// batch wrote), RestoreSnapshots returns each file to its EXACT original bytes
// through the SAME atomic writeFn (renameio + WithExistingPermissions) the apply
// path uses. The two properties under test are (1) exact-bytes restore (RPL-06 —
// byte-for-byte, including CRLF/trailing-newline state) and (2) no-clobber (only
// the paths present in the passed snapshot map are written; an unrelated file on
// disk is never touched).

// TestUndo_ExactBytesRestore asserts that after a replace mutates a file on disk,
// RestoreSnapshots(snapshot) rewrites the ORIGINAL bytes verbatim — the restored
// on-disk bytes equal the original snapshot byte-for-byte (RPL-06). The snapshot
// is the single source of truth: restore writes the captured bytes, never a
// re-derive (D-12). CRLF and trailing-newline state must survive the round-trip
// because the snapshot is the raw original byte slice.
func TestUndo_ExactBytesRestore(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "doc.txt")
	// Original bytes include CRLF and a non-trailing-newline tail so an accidental
	// line re-join / normalization would be caught by the byte-for-byte compare.
	orig := []byte("alpha foo beta\r\ngamma foo delta\r\nno newline tail")
	if err := os.WriteFile(p, orig, 0o644); err != nil {
		t.Fatal(err)
	}

	// Snapshot the ORIGINAL bytes (a copy, as the app captures pre-write inside the
	// apply Cmd) BEFORE the replace mutates the file (D-12 timing).
	snapBytes := make([]byte, len(orig))
	copy(snapBytes, orig)
	snapshot := map[string][]byte{p: snapBytes}

	// Apply a real replace so the on-disk bytes diverge from the snapshot.
	fe := deriveFor(t, orig, "foo", "bar")
	fe.Path = p
	if applied, skip, err := ApplyFile(fe); err != nil || !applied || skip != "" {
		t.Fatalf("setup ApplyFile: applied=%v skip=%q err=%v", applied, skip, err)
	}
	// Sanity: the file changed on disk (the replace took effect).
	if cur, _ := os.ReadFile(p); string(cur) == string(orig) {
		t.Fatalf("setup did not mutate the file — nothing to undo")
	}

	// Undo: restore the snapshot through the atomic write path.
	done := RestoreSnapshots(snapshot)
	if done.OK != 1 {
		t.Fatalf("RestoreSnapshots OK: got %d want 1 (errors=%v)", done.OK, done.Errors)
	}
	if len(done.Errors) != 0 {
		t.Fatalf("RestoreSnapshots unexpected errors: %v", done.Errors)
	}

	// RPL-06: the restored bytes equal the original snapshot EXACTLY (byte-for-byte).
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(orig) {
		t.Fatalf("undo did not restore exact bytes:\n got %q\nwant %q", got, orig)
	}
}

// TestUndo_NoClobber asserts RestoreSnapshots writes ONLY the paths present in the
// passed snapshot map: an unrelated file on disk (never part of the batch) is left
// byte-for-byte untouched. This is the restore-side of the "skip-and-report" /
// never-destroy-data-silently discipline — undo restores exactly the batch it was
// given and nothing else.
func TestUndo_NoClobber(t *testing.T) {
	dir := t.TempDir()

	// The undone file: snapshot captured, file then mutated, restore should rewrite it.
	target := filepath.Join(dir, "target.txt")
	targetOrig := []byte("hello foo world\n")
	if err := os.WriteFile(target, targetOrig, 0o644); err != nil {
		t.Fatal(err)
	}
	snapBytes := make([]byte, len(targetOrig))
	copy(snapBytes, targetOrig)

	fe := deriveFor(t, targetOrig, "foo", "bar")
	fe.Path = target
	if _, _, err := ApplyFile(fe); err != nil {
		t.Fatalf("setup ApplyFile: %v", err)
	}

	// An unrelated file NOT in the snapshot map. Its bytes must be untouched after
	// the restore (no clobber).
	other := filepath.Join(dir, "other.txt")
	otherBytes := []byte("unrelated content — must not change\n")
	if err := os.WriteFile(other, otherBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// The snapshot map contains ONLY the target — never `other`.
	done := RestoreSnapshots(map[string][]byte{target: snapBytes})
	if done.OK != 1 {
		t.Fatalf("RestoreSnapshots OK: got %d want 1 (errors=%v)", done.OK, done.Errors)
	}

	// The target was restored to its original bytes.
	if got, _ := os.ReadFile(target); string(got) != string(targetOrig) {
		t.Fatalf("target not restored: got %q want %q", got, targetOrig)
	}
	// The unrelated file is byte-for-byte untouched (no clobber).
	if got, _ := os.ReadFile(other); string(got) != string(otherBytes) {
		t.Fatalf("unrelated file was clobbered: got %q want %q", got, otherBytes)
	}
}

// TestUndo_UsesWriteFnSeam asserts RestoreSnapshots routes EVERY restore write
// through the SAME package writeFn seam ApplyFile uses (atomic renameio +
// WithExistingPermissions — RPL-07 carries to restore, T-05-11). Overriding the
// seam proves the restore never bypasses the atomic path with a raw os.WriteFile.
func TestUndo_UsesWriteFnSeam(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "seam.txt")
	orig := []byte("foo seam\n")
	if err := os.WriteFile(p, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	snapBytes := make([]byte, len(orig))
	copy(snapBytes, orig)

	origWriteFn := writeFn
	var gotPath string
	var gotBytes []byte
	called := 0
	writeFn = func(path string, data []byte, perm os.FileMode) error {
		called++
		gotPath = path
		gotBytes = append([]byte(nil), data...)
		return origWriteFn(path, data, perm)
	}
	t.Cleanup(func() { writeFn = origWriteFn })

	done := RestoreSnapshots(map[string][]byte{p: snapBytes})
	if done.OK != 1 {
		t.Fatalf("RestoreSnapshots OK: got %d want 1", done.OK)
	}
	if called != 1 {
		t.Fatalf("writeFn calls: got %d want 1 (restore must use the atomic seam)", called)
	}
	if gotPath != p {
		t.Fatalf("writeFn path: got %q want %q", gotPath, p)
	}
	// The bytes handed to the atomic seam are the snapshot's original bytes verbatim.
	if string(gotBytes) != string(orig) {
		t.Fatalf("writeFn bytes: got %q want %q (restore writes the snapshot verbatim)", gotBytes, orig)
	}
}
