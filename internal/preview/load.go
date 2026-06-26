package preview

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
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
//     the app, threaded in to avoid rebuilding per load — SC-1). The Chroma path
//     below feeds it to the truecolour formatter so syntax colors follow the theme.
//
// SECURITY (V5 / T-03-01-01): on the PLAIN path every line is run through
// stripControls so a crafted UTF-8 file with embedded ESC/CSI sequences cannot
// emit raw escapes or move the cursor when the pane paints it as display data.
// The Chroma path controls its own SGR output (we generate every escape) and is
// exempt (T-03-02-01).
func ReadAndHighlight(epoch int, m search.Match, innerW, innerH int, style *chroma.Style) tea.Msg {
	// innerW/innerH are RESERVED for a future load-time truncation/centering pass
	// (03-xx) and are intentionally unused here today: the pane currently does all
	// center-on-match math from LineNumber and truncates at paint time. The seam is
	// kept so that work can move into this off-loop Cmd without re-plumbing the
	// signature; until then these are deliberately discarded (IN-01).
	_ = innerW
	_ = innerH

	b, err := os.ReadFile(m.Path)
	if err != nil {
		// File moved/unreadable between search and open — UI-SPEC error state.
		return PreviewErrMsg{Epoch: epoch}
	}

	lines, lexed, notice := classifyAndHighlight(b, filepath.Base(m.Path), style)
	return PreviewLoadedMsg{
		Epoch:      epoch,
		Lines:      lines,
		LineNumber: m.LineNumber,
		Submatches: m.Submatches,
		Lexed:      lexed,
		Notice:     notice,
	}
}

// classifyAndHighlight is the shared classify→highlight core used by BOTH ReadAndHighlight
// (original-file preview) and ReplaceLoadCmd (the D-30 in-memory replaced preview). Given
// file bytes, the base filename (for lexer selection), and the theme-derived Chroma style,
// it applies the IDENTICAL degrade gates — D-09 size/long-line and D-08 binary/non-UTF8 →
// plain (control-stripped) lines + the verbatim notice — and otherwise whole-file
// Chroma-highlights, falling back to the plain path on any lex/format failure. It returns
// the per-line rendered content, whether Chroma lexed it, and the degrade notice ("" when
// none). Factoring it here guarantees the replaced preview degrades identically to the
// original preview (T-05-12-ID): post-apply bytes are highlighted exactly as original bytes,
// so a crafted replacement cannot emit raw escapes the original path would have stripped.
func classifyAndHighlight(b []byte, filename string, style *chroma.Style) (lines []string, lexed bool, notice string) {
	// --- D-09: size / longest-line degrade (checked BEFORE any lex work) -------
	if len(b) > maxBytes || longestLineCells(b) > maxLineCells {
		return plainLines(b), false, noticeLarge
	}

	// --- D-08: binary / non-UTF8 degrade --------------------------------------
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return plainLines(b), false, noticeBinary
	}

	// --- Normal UTF-8 path: whole-file Chroma lex once → per-line colored lines.
	// Lexing the WHOLE file (not a slice) keeps multi-line tokens (block comments,
	// strings) correctly colored; TTY16m resets ANSI per line so the pane can slice
	// the result freely (Pattern 1 / Pitfall 2). On any lex/format failure we fall
	// back to the plain (control-stripped) path with Lexed=false.
	hl, ok := highlightFile(string(b), filename, style)
	if !ok {
		// Plain fallback: strip control bytes (T-03-01-01) since these bytes did not
		// pass through Chroma's SGR-controlled output.
		return plainLines(b), false, ""
	}
	return hl, true, ""
}

// highlightFile lexes the whole file once with a theme-derived Chroma style and
// returns one truecolour-ANSI string per source line plus whether a real lexer
// (not the plaintext fallback) was matched. The line count equals the source line
// count so the gutter and center-on-match math stay aligned.
//
// Lexer selection: by filename first (lexers.Match), then a content sniff
// (lexers.Analyse); if neither matches we use lexers.Fallback (plaintext) and
// report lexed=false so the caller takes the control-stripped plain path. Markdown
// is intentionally lexed as source via lexers.Match — NO Glamour (D-06).
//
// TTY16m (terminal16m) emits 24-bit SGR and resets/re-emits state at each newline,
// so splitting on "\n" yields self-contained colored lines (Pitfall 2). On any
// tokenise/format error we return the raw split with lexed=false.
func highlightFile(content, filename string, style *chroma.Style) ([]string, bool) {
	lexer := lexers.Match(filename)
	if lexer == nil {
		lexer = lexers.Analyse(content)
	}
	lexed := lexer != nil
	if lexer == nil {
		lexer = lexers.Fallback
	}
	if style == nil || !lexed {
		// No theme style or no real lexer → let the caller take the plain path.
		return nil, false
	}

	it, err := lexer.Tokenise(nil, content)
	if err != nil {
		return nil, false
	}
	var buf bytes.Buffer
	if err := formatters.TTY16m.Format(&buf, style, it); err != nil {
		return nil, false
	}

	out := buf.String()
	// Chroma echoes the source verbatim between SGR codes, so a trailing newline in
	// the file produces a trailing empty segment; drop it to match the source line
	// count (Lexed Lines must equal source line count).
	out = strings.TrimSuffix(out, "\n")
	return strings.Split(out, "\n"), true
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

// stripControls removes ANSI escape sequences (ansi.Strip handles the 7-bit
// CSI/OSC/etc. forms) then drops any remaining control characters — C0 (incl. a
// bare ESC 0x1b), DEL (0x7f), and the 8-bit C1 controls (U+0080–U+009F) — while
// preserving tabs (the pane expands them for alignment). Dropping C1 is essential:
// a valid-UTF-8 file can encode U+009B (the 8-bit single-byte CSI introducer, as
// bytes 0xC2 0x9B); it passes utf8.Valid and survives ansi.Strip (which targets
// the 7-bit ESC[… form), so a terminal in 8-bit/UTF-8 mode would otherwise
// interpret "U+009B 3 1 m" as an SGR escape. This is the T-03-01-01 mitigation for
// the plain render path (WR-01).
func stripControls(s string) string {
	s = ansi.Strip(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\t' {
			b.WriteRune(r)
			continue
		}
		// Drop C0 controls (incl. ESC 0x1b), DEL, and C1 controls (U+0080–U+009F,
		// incl. the 8-bit CSI U+009B).
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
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
