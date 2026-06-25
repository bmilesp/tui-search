package replace

import (
	"regexp"

	"github.com/aymanbagabas/go-udiff"
)

// derive.go is the pure core of the replace engine. CompilePattern is the D-05
// gate (a pattern Go RE2 cannot compile blocks replace while search keeps working);
// DeriveEdits turns a compiled pattern + replacement into the single []udiff.Edit
// slice that drives BOTH the inline diff preview and the on-disk write (D-06
// preview==apply). Both are PURE — no I/O, no Bubble Tea — and table-tested.
//
// Coordinate discipline (Pitfall 2): every Edit.Start/End is a byte offset into the
// WHOLE original file bytes. We never reuse ripgrep's per-line offsets. The derive
// is PER LINE (Pitfall 3 / A1) so the Go match set matches ripgrep's line-oriented
// semantics (^/$ behave per line, and the per-line spans make the D-07 inline
// render trivial).

// CompilePattern builds the Go RE2 *regexp.Regexp used to locate match spans. In
// literal mode the query is regexp.QuoteMeta'd so it matches verbatim (and a
// regex-special query like "a(b" still compiles); case-insensitive prepends the
// (?i) flag. Its returned error IS the D-05 block signal: the caller blocks replace
// and leaves search intact. No Rust-vs-RE2 semantic emulation is needed — "can Go
// compile it?" is the authoritative replace-ability check (RESEARCH §State of the
// Art).
func CompilePattern(query string, regexOn, caseSensitive bool) (*regexp.Regexp, error) {
	pat := query
	if !regexOn {
		pat = regexp.QuoteMeta(query) // literal mode: match the query verbatim (D-04)
	}
	if !caseSensitive {
		pat = "(?i)" + pat
	}
	return regexp.Compile(pat) // err != nil → D-05 block; search stays working
}

// DeriveEdits derives the ordered, non-overlapping []udiff.Edit for orig. It
// iterates orig line by line keeping a running absolute byte offset, runs
// re.FindAllSubmatchIndex on each line's bytes, converts each per-line span to
// whole-file offsets, and builds one udiff.Edit per match.
//
// New is computed once per match and is the SAME value the write will splice
// (D-06): in literal mode New is repl verbatim — Expand is NOT called, so a literal
// "$" survives untouched (D-04); in regex mode New is re.Expand(nil, repl, line,
// loc), which implements $1/${name} with $$ as a literal $ (D-04). loc indices are
// relative to the line bytes Expand reads, so Expand is given the line — not the
// whole file — while the Edit offsets are translated to whole-file coordinates.
//
// FindAllSubmatchIndex returns non-overlapping, left-to-right matches per line, and
// lines are processed in order, so the resulting edits are globally sorted and
// non-overlapping — exactly what udiff.ApplyBytes expects (Pitfall 7).
func DeriveEdits(orig []byte, re *regexp.Regexp, repl []byte, literal bool) ([]udiff.Edit, error) {
	var edits []udiff.Edit

	lineStart := 0 // absolute byte offset of the current line's first byte
	n := len(orig)
	for lineStart <= n {
		// Find the end of the current line (exclusive of the newline) and the
		// start of the next line. A trailing line with no newline is still
		// processed once; a file ending in "\n" yields one final empty line that
		// produces no matches.
		nl := indexByteFrom(orig, '\n', lineStart)
		var lineEnd, nextStart int
		if nl < 0 {
			lineEnd = n
			nextStart = n + 1 // terminate the loop after this last line
		} else {
			lineEnd = nl
			nextStart = nl + 1
		}

		line := orig[lineStart:lineEnd]
		for _, loc := range re.FindAllSubmatchIndex(line, -1) {
			start, end := loc[0], loc[1] // per-line byte span of the whole match
			var newText []byte
			if literal {
				newText = repl // D-04: literal mode — no $ expansion, "$" stays "$"
			} else {
				// D-04: Expand implements $1/${name}; $$ is a literal $. loc is
				// relative to line, so Expand reads line (not the whole file).
				newText = re.Expand(nil, repl, line, loc)
			}
			edits = append(edits, udiff.Edit{
				Start: lineStart + start, // translate to whole-file offset (Pitfall 2)
				End:   lineStart + end,
				New:   string(newText),
			})
		}

		lineStart = nextStart
	}

	return edits, nil
}

// indexByteFrom returns the index of the first c in b at or after from, or -1.
// Kept tiny and local to avoid importing bytes for a one-liner and to keep the
// whole-file offset math obvious at the call site.
func indexByteFrom(b []byte, c byte, from int) int {
	for i := from; i < len(b); i++ {
		if b[i] == c {
			return i
		}
	}
	return -1
}
