package preview

import (
	tea "charm.land/bubbletea/v2"
	"github.com/alecthomas/chroma/v2"

	"tui-search/internal/search"
)

// ReadAndHighlight is the pure-ish core run inside the preview load tea.Cmd: it
// reads the selected match's file off the Update loop, classifies it (binary or
// non-UTF8 → plain + D-08 notice; oversized → plain + D-09 notice; otherwise
// Chroma-highlights with the theme-derived style), and returns either a
// PreviewLoadedMsg (epoch-stamped, with rendered Lines + the match span to
// center/paint) or a PreviewErrMsg on read failure.
//
//   - epoch threads the previewEpoch so the app can drop a stale load (SC-4).
//   - innerW is the viewport's inner cell width (for truncation); innerH is the
//     inner height (for center-on-match math performed by the pane).
//   - style is the MiamiChromaStyle derived from the active theme (built once in
//     the app, threaded in to avoid rebuilding per load — SC-1).
//
// Signature is the contract plans 03-01 (wire the load Cmd + classify) and 03-02
// (fill the Chroma lex + match-span plumbing) implement against.
//
// STUB (Wave 0): returns a zero PreviewErrMsg so the package compiles and the
// seeded RED tests can reference the real symbol; it performs NO I/O and NO
// highlighting yet.
func ReadAndHighlight(epoch int, m search.Match, innerW, innerH int, style *chroma.Style) tea.Msg {
	// TODO(03-01): os.ReadFile(m.Path); classify binary (utf8.Valid + NUL scan,
	//   D-08) and large (len > threshold, D-09) into the plain path with the
	//   matching UI-SPEC notice; otherwise hand off to the Chroma path.
	// TODO(03-02): lex the whole file with chroma using `style`, split on "\n"
	//   into Lines, and return PreviewLoadedMsg{Epoch, Lines, m.LineNumber,
	//   m.Submatches, Lexed:true, Notice:""}.
	_ = innerW
	_ = innerH
	_ = style
	return PreviewErrMsg{Epoch: epoch}
}
