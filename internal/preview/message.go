// Package preview owns the right-hand preview pane's load+highlight pipeline:
// reading a selected file off the Bubble Tea Update loop in a tea.Cmd, classifying
// it (binary/large/normal — D-08/D-09), Chroma-highlighting the source when it can
// (SC-1), and handing the rendered lines back as an epoch-stamped tea.Msg. The
// app's Update type-switches on these messages, so the message types and their
// fields are EXPORTED (cross-package consumption requires exported identifiers),
// mirroring the documented-typed-contract idiom of internal/search/message.go.
//
// Wave 0 (plan 03-00) defines this package as compile-able STUBS only: the
// message shapes and function signatures are the contract that plans 03-01
// (load tea.Cmd + classify + pane wiring) and 03-02 (Chroma style + match
// painter) implement against to turn the seeded RED tests GREEN.
package preview

import (
	"tui-search/internal/search"
)

// --- Epoch-stamped tea.Msg wrapper types (mirrors search.*Msg stale-guard) ---
//
// Every message carries the previewEpoch it belongs to. The app's Update bumps
// previewEpoch on each open and drops any Preview*Msg whose Epoch != the current
// previewEpoch, so a slow load from a previously-selected result never overwrites
// the pane after the user has moved on (RESEARCH Pitfall 6 / SC-4 stale-drop).

// PreviewLoadedMsg is the successful result of a preview load: the per-line
// rendered content (Chroma-colored when Lexed, plain otherwise), the 1-based
// matched line to center on, the byte-offset submatch spans on that line (to
// paint the match block), whether Chroma highlighted the file (Lexed), and an
// optional degrade Notice (one of the UI-SPEC §Copywriting strings, or "").
//
// Fields are EXPORTED because internal/app reads them directly when calling
// preview.Preview.Load on a valid (epoch-matching) message.
type PreviewLoadedMsg struct {
	Epoch      int                // previewEpoch this load belongs to (stale-drop guard)
	Lines      []string           // one (colored or plain) string per source line
	LineNumber int                // 1-based matched line to center the viewport on
	Submatches []search.ByteRange // BYTE offsets of the match on the matched line
	Lexed      bool               // true if Chroma highlighted; false on plain/degrade
	Notice     string             // "" or a UI-SPEC degrade copy string (D-08/D-09)
}

// PreviewErrMsg signals a failed preview load (file moved/unreadable between
// search and open — UI-SPEC error copy). The pane renders the two-line error
// state; only the Epoch is needed (the copy is contractual, not per-error).
type PreviewErrMsg struct {
	Epoch int // previewEpoch this failed load belongs to (stale-drop guard)
}
