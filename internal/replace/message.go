// Package replace is the pure, load-bearing safety core of the replace phase. It
// derives a single []udiff.Edit slice per file (CompilePattern + DeriveEdits) that
// drives BOTH the inline diff preview AND the on-disk write, guaranteeing
// preview == apply (D-06). It also owns the sha256 file-identity helper used for
// the TOCTOU guard (D-11). The package is pure (no Bubble Tea, no I/O in derive)
// and table-tested, mirroring internal/search's engine discipline.
package replace

import (
	"github.com/aymanbagabas/go-udiff"
)

// message.go defines the typed, epoch-stamped tea.Msg contract for the replace
// flow, mirroring internal/search/message.go's idiom: the debounced derive result
// (ReplaceBatchMsg) and the apply result (ReplaceDoneMsg). The contract is the
// single source of truth the app layer type-switches on.
//
// These types and their fields are EXPORTED because the app layer (internal/app)
// type-switches on them in its Update loop and reads their fields directly across
// the package boundary. Cross-package consumption requires exported identifiers.
// Epoch is the stale-drop guard (D-02): the app bumps an epoch on each debounced
// derive and drops any ReplaceBatchMsg whose Epoch != the current epoch, draining
// stale recomputes that arrive out of order while the user keeps typing.

// FileEdits is the per-file derive result: the path, the ordered []udiff.Edit that
// drives both the preview render and the atomic write (D-06 preview==apply), and
// the sha256 content hash captured at derive time for the TOCTOU re-check (D-11).
type FileEdits struct {
	Path  string
	Edits []udiff.Edit // byte offsets into the original file bytes (whole-file coords)
	Hash  [32]byte     // sha256 of the bytes the edits were derived against (D-11)
}

// ReplaceBatchMsg is the debounced derive result for the whole match set (RPL-03).
// Blocked carries the D-05 state: when the search pattern cannot compile in Go,
// replace is blocked (BlockMsg explains why) while search keeps working.
type ReplaceBatchMsg struct {
	Epoch    int         // stale-drop guard (D-02)
	PerFile  []FileEdits // one entry per text file with at least one match
	Blocked  bool        // D-05: pattern uncompilable → replace blocked, search OK
	BlockMsg string      // user-facing reason when Blocked is true
}

// ReplaceDoneMsg is the apply result reported after the write loop (RPL-07). OK is
// the count of files successfully written; the slices name the files skipped for
// each reason so the status surface can report them (D-11/D-14, never destroy data
// silently).
type ReplaceDoneMsg struct {
	OK            int      // files successfully written
	Written       []string // paths successfully written, in batch order (D-24 post-apply summary)
	SkippedTOCTOU []string // files changed on disk since derive (D-11)
	SkippedBinary []string // binary/non-UTF8 files auto-excluded (D-14)
	Errors        []string // per-file write errors
}
