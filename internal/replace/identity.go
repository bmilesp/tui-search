package replace

import "crypto/sha256"

// identity.go holds the tiny pure file-identity helper used by the TOCTOU guard
// (D-11). The same bytes read at derive time are hashed and stored in
// FileEdits.Hash; at apply time the file is re-read and re-hashed, and a mismatch
// means the file changed on disk since the preview — so that file is skipped and
// reported, never overwritten with stale edits (Pitfall 4: content hash is exact
// where mtime/size are not).

// Hash returns the sha256 content identity of b. It is the authoritative
// file-changed-since-derive check (D-11): equal hash ⇒ the original bytes are
// unchanged ⇒ the derive-time edits still apply cleanly (preview==apply holds).
func Hash(b []byte) [32]byte { return sha256.Sum256(b) }
