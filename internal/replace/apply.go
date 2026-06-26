package replace

import (
	"bytes"
	"os"
	"unicode/utf8"

	udiff "github.com/aymanbagabas/go-udiff"
	"github.com/google/renameio/v2"
)

// apply.go is the I/O half of the replace engine — the project's first destructive
// surface. Every on-disk change flows through ONE atomic write path, ONE sha256
// identity guard, and ONE binary gate, so "never destroy data silently" is enforced
// in code (CLAUDE.md). It mirrors internal/workspace/store.go's renameio discipline
// (atomic temp-then-rename) and extends it with WithExistingPermissions so a file's
// mode survives the rewrite (RPL-07).
//
// Safety contract per file (ApplyFile):
//  1. Re-read the bytes from disk.
//  2. Binary gate (D-14): non-UTF8 or NUL byte → skip "binary", never write — the
//     EXACT predicate the preview pane uses (internal/preview/load.go), so a file
//     classified text/binary consistently across panes.
//  3. TOCTOU gate (D-11): the on-disk bytes are re-hashed and compared to the
//     derive-time FileEdits.Hash; a mismatch means the file changed on disk since
//     the preview, so it is skipped "toctou" and NEVER overwritten with stale edits.
//  4. Apply the SAME edits the preview rendered via udiff.ApplyBytes on the RAW
//     bytes (RPL-03 preview==apply; Pitfall 5: no line re-join, no CRLF→LF
//     normalization — \r, BOM and trailing-newline state outside edited spans are
//     preserved automatically).
//  5. Atomic write via renameio.WriteFile(..., WithExistingPermissions()) (RPL-07).

// writeFn is the injectable atomic-write seam (mirrors store.go's renameFn). It
// defaults to renameio.WriteFile with WithExistingPermissions so the original
// file's mode is copied onto the replacement (RPL-07); the 0o644 is only the
// fallback used if the target does not already exist. Tests override it to assert
// no-write paths (e.g. the TOCTOU skip must never call it) without contriving a
// real race.
var writeFn = func(path string, data []byte, perm os.FileMode) error {
	return renameio.WriteFile(path, data, perm, renameio.WithExistingPermissions())
}

// ApplyFile applies one file's edits atomically, enforcing the binary (D-14) and
// TOCTOU (D-11) gates first. It returns (applied, skipReason, err):
//   - applied=true, skipReason=""  → the file was written.
//   - applied=false, skipReason="binary" → non-UTF8/NUL bytes, never written (D-14).
//   - applied=false, skipReason="toctou" → changed on disk since derive, never
//     written (D-11).
//   - err != nil → an unreadable file or a write failure (the caller reports it);
//     in that case applied=false and skipReason="".
//
// The edits are the SAME ones the inline diff was rendered from (RPL-03): apply is
// udiff.ApplyBytes on the derive-time edit set, not a re-derive. Hash equality is
// what makes re-using those edits sound — equal hash ⇒ the bytes are unchanged ⇒
// the offsets still land correctly (preview==apply holds).
func ApplyFile(fe FileEdits) (applied bool, skipReason string, err error) {
	b, err := os.ReadFile(fe.Path)
	if err != nil {
		return false, "", err
	}

	// D-14: binary / non-UTF8 gate — the EXACT preview-pane predicate. Skip first
	// so a binary file is never hashed-then-spliced as text.
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return false, "binary", nil
	}

	// D-11: TOCTOU re-check — re-hash the on-disk bytes and compare to the
	// derive-time hash. A mismatch means the file changed since preview: skip and
	// NEVER write (no writeFn call on this path).
	if Hash(b) != fe.Hash {
		return false, "toctou", nil
	}

	// RPL-03 / Pitfall 5: apply the SAME edits on RAW bytes — udiff.ApplyBytes
	// splices into the byte slice, preserving every \r/BOM/trailing-newline outside
	// the edited spans (no re-join, no CRLF normalization).
	result, aerr := udiff.ApplyBytes(b, fe.Edits)
	if aerr != nil {
		return false, "", aerr
	}

	// RPL-07: atomic write preserving the existing mode. The 0o644 is only the
	// fallback when the target is absent (it always exists here).
	if werr := writeFn(fe.Path, result, 0o644); werr != nil {
		return false, "", werr
	}
	return true, "", nil
}

// RestoreSnapshots is the undo half of the safety loop (RPL-06 / D-12): given the
// in-memory snapshot map (path → the file's ORIGINAL bytes, captured before the
// batch wrote), it rewrites each file back to those EXACT bytes through the SAME
// atomic writeFn (renameio + WithExistingPermissions — RPL-07 carries to restore,
// T-05-11) that ApplyFile uses. The snapshot IS the source of truth: restore writes
// the captured bytes verbatim — it does NOT re-read, re-derive, or re-hash, because
// the whole point of undo is to reproduce the pre-batch bytes regardless of what the
// applied edits did (RPL-06 byte-for-byte). It is non-clobbering: ONLY the paths
// present in the map are written, so an unrelated file on disk is never touched.
//
// The returned ReplaceDoneMsg.OK counts successfully restored files; a write failure
// lands in Errors ("path: reason") without aborting the rest of the restore (one bad
// file does not block the others — mirrors ApplyBatch's per-file independence).
func RestoreSnapshots(undo map[string][]byte) ReplaceDoneMsg {
	var done ReplaceDoneMsg
	for path, orig := range undo {
		// Same atomic seam as ApplyFile — the 0o644 is only the absent-target
		// fallback; WithExistingPermissions copies the real mode (RPL-07).
		if err := writeFn(path, orig, 0o644); err != nil {
			done.Errors = append(done.Errors, path+": "+err.Error())
			continue
		}
		done.OK++
	}
	return done
}

// ApplyBatch applies every file in files through ApplyFile, classifying each
// outcome into the ReplaceDoneMsg the status surface reports (D-11/D-14, never
// destroy data silently). OK counts successful writes; SkippedTOCTOU / SkippedBinary
// name the files skipped by each gate; Errors carries per-file write/read failures
// ("path: reason"). The batch never aborts early — one bad file does not block the
// rest (RPL-02 per-file independence).
func ApplyBatch(files []FileEdits) ReplaceDoneMsg {
	var done ReplaceDoneMsg
	for _, fe := range files {
		applied, skip, err := ApplyFile(fe)
		switch {
		case err != nil:
			done.Errors = append(done.Errors, fe.Path+": "+err.Error())
		case skip == "binary":
			done.SkippedBinary = append(done.SkippedBinary, fe.Path)
		case skip == "toctou":
			done.SkippedTOCTOU = append(done.SkippedTOCTOU, fe.Path)
		case applied:
			done.OK++
			// D-24: record the path of every successfully written file (in batch order)
			// so the post-apply results pane can collapse to exactly the affected files.
			done.Written = append(done.Written, fe.Path)
		}
	}
	return done
}
