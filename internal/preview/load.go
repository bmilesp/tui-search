package preview

import (
	"bytes"
	"os"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/alecthomas/chroma/v2"
	"github.com/charmbracelet/x/ansi"

	"tui-search/internal/search"
)

// Classify thresholds (D-09). These are deliberately generous: a few hundred KB
// of source highlights in well under a frame, while a multi-MB or minified blob
// would stall Chroma long enough to drop frames. Both checks run BEFORE any
// expensive work so the load tea.Cmd never freezes (SC-4 / T-03-01-02).
const (
	// maxBytes caps the whole-file size eligible for highlighting. Past this we
	// degrade to plain text with the large-file notice (D-09). ~512 KB keeps
	// genuine source files in the highlight path while bailing on data blobs.
	maxBytes = 512 * 1024
	// maxLineCells caps the longest single line eligible for highlighting. A
	// minified bundle is one enormous line that is small in total bytes yet still
	// pathological to lex/wrap; bail on it too (D-09).
	maxLineCells = 4000
)

// UI-SPEC §Copywriting degrade notices — verbatim (D-08/D-09).
const (
	noticeLarge  = "Large file — showing plain text."
	noticeBinary = "Binary or unrecognized file — showing plain text."
)

// LoadCmd is the package's exported entry point for the app's selection seam: it
// returns the load tea.Cmd for a selected match. It is a thin wrapper over the
// unexported loadPreviewCmd so internal/app (and Phase 6 left-click via the
// app's selectAndLoad helper, D-02) can emit the load without reaching into
// package internals.
func LoadCmd(epoch int, m search.Match, innerW, innerH int, style *chroma.Style) tea.Cmd {
	return loadPreviewCmd(epoch, m, innerW, innerH, style)
}

// loadPreviewCmd returns the tea.Cmd that reads + classifies the selected match's
// file OFF the Update loop and emits an epoch-stamped PreviewLoadedMsg (or a
// PreviewErrMsg on read failure). ALL I/O happens inside the returned closure —
// never in Update — mirroring the search/stream.go discipline so a large file
// cannot block the event loop (SC-4). The pane does the center-on-match math from
// the returned LineNumber; this Cmd only reads, classifies, and splits.
//
//   - epoch threads previewEpoch so the app can drop a stale load (Pitfall 6).
//   - innerW/innerH are the viewport's inner dims (truncation/centering context).
//   - style is the theme-derived Chroma style (used by the 03-02 lex path).
func loadPreviewCmd(epoch int, m search.Match, innerW, innerH int, style *chroma.Style) tea.Cmd {
	return func() tea.Msg {
		return ReadAndHighlight(epoch, m, innerW, innerH, style)
	}
}

// ReadAndHighlight is the pure-ish core run inside loadPreviewCmd: it reads the
// selected match's file, classifies it (binary or non-UTF8 → plain + D-08 notice;
// oversized/long-lined → plain + D-09 notice; otherwise — in 03-02 —
// Chroma-highlights with the theme-derived style), and returns either a
// PreviewLoadedMsg (epoch-stamped, with rendered Lines + the match span to
// center/paint) or a PreviewErrMsg on read failure.
//
//   - epoch threads the previewEpoch so the app can drop a stale load (SC-4).
//   - innerW is the viewport's inner cell width (for truncation); innerH is the
//     inner height (for center-on-match math performed by the pane).
//   - style is the MiamiChromaStyle derived from the active theme (built once in
//     the app, threaded in to avoid rebuilding per load — SC-1). Accepted but
//     unused this plan; the 03-02 Chroma path consumes it.
//
// SECURITY (V5 / T-03-01-01): on the PLAIN path every line is run through
// stripControls so a crafted UTF-8 file with embedded ESC/CSI sequences cannot
// emit raw escapes or move the cursor when the pane paints it as display data.
// The future Chroma path controls its own SGR output and is exempt.
func ReadAndHighlight(epoch int, m search.Match, innerW, innerH int, style *chroma.Style) tea.Msg {
	_ = innerW
	_ = innerH
	_ = style

	b, err := os.ReadFile(m.Path)
	if err != nil {
		// File moved/unreadable between search and open — UI-SPEC error state.
		return PreviewErrMsg{Epoch: epoch}
	}

	// --- D-09: size / longest-line degrade (checked BEFORE any lex work) -------
	if len(b) > maxBytes || longestLineCells(b) > maxLineCells {
		return PreviewLoadedMsg{
			Epoch:      epoch,
			Lines:      plainLines(b),
			LineNumber: m.LineNumber,
			Submatches: m.Submatches,
			Lexed:      false,
			Notice:     noticeLarge,
		}
	}

	// --- D-08: binary / non-UTF8 degrade --------------------------------------
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return PreviewLoadedMsg{
			Epoch:      epoch,
			Lines:      plainLines(b),
			LineNumber: m.LineNumber,
			Submatches: m.Submatches,
			Lexed:      false,
			Notice:     noticeBinary,
		}
	}

	// --- Plain UTF-8 path (this plan). The Chroma lex path lands in 03-02. -----
	return PreviewLoadedMsg{
		Epoch:      epoch,
		Lines:      plainLines(b),
		LineNumber: m.LineNumber,
		Submatches: m.Submatches,
		Lexed:      false,
		Notice:     "",
	}
}

// plainLines splits file bytes into display lines on "\n" and strips control
// sequences from each line (T-03-01-01) so untrusted file bytes can never emit
// raw escapes into the terminal. A trailing newline does not yield a spurious
// empty final line (the common file shape), but content with no trailing newline
// keeps its last line.
func plainLines(b []byte) []string {
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	raw := strings.Split(s, "\n")
	out := make([]string, len(raw))
	for i, ln := range raw {
		out[i] = stripControls(ln)
	}
	return out
}

// stripControls removes ANSI escape sequences (ansi.Strip handles CSI/OSC/etc.)
// then drops any remaining C0 control bytes — including a bare ESC and other
// non-printing controls — while preserving tabs, which the pane expands for
// alignment. This is the T-03-01-01 mitigation for the plain render path.
func stripControls(s string) string {
	s = ansi.Strip(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\t' {
			b.WriteRune(r)
			continue
		}
		// Drop C0 controls (incl. ESC 0x1b) and DEL.
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// longestLineCells returns the widest line's display-cell width, used by the D-09
// long-line check so a single huge (minified) line degrades to plain text even
// when total bytes are modest.
func longestLineCells(b []byte) int {
	longest := 0
	for _, ln := range bytes.Split(b, []byte{'\n'}) {
		if w := ansi.StringWidth(string(ln)); w > longest {
			longest = w
		}
	}
	return longest
}
