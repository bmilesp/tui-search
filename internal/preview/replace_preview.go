package preview

import (
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"github.com/alecthomas/chroma/v2"
	udiff "github.com/aymanbagabas/go-udiff"

	"tui-search/internal/replace"
	"tui-search/internal/search"
)

// replace_preview.go is the D-30 sibling of load.go: it renders the selected file with the
// active replacement applied IN-MEMORY (the would-be result) so the preview pane shows what
// each file BECOMES before any apply, with the replaced spans highlighted exactly like a
// found match. NOTHING is written to disk — it is read + apply-in-memory only.
//
// preview==apply (D-06): the in-memory result is computed via the SAME udiff.ApplyBytes call
// on the SAME FileEdits the inline diff and the on-disk ApplyFile consume, so the preview can
// never paint a replacement the apply would not write. A Hash/TOCTOU mismatch (the file
// changed on disk since the derive — D-11) falls back to previewing the ORIGINAL bytes with
// the original submatch, so the preview never paints a replacement the apply's TOCTOU gate
// would refuse (T-05-12-PA).

// ReplaceLoadCmd returns the tea.Cmd that reads the selected match's file OFF the Update
// loop, applies fe.Edits in-memory (udiff.ApplyBytes), highlights the replaced bytes, and
// emits an epoch-stamped PreviewLoadedMsg whose Submatches are the REPLACED spans on the
// first replaced line (so the pane paints the would-be result highlighted). It mirrors
// LoadCmd's signature plus the FileEdits to apply.
//
//   - epoch threads previewEpoch so the app can drop a stale load (Pitfall 6).
//   - fe carries the SAME edits + Hash the derive produced (preview==apply, D-06/D-11).
//   - innerW/innerH/style mirror LoadCmd (the pane does center-on-match from LineNumber).
func ReplaceLoadCmd(epoch int, m search.Match, fe replace.FileEdits, innerW, innerH int, style *chroma.Style) tea.Cmd {
	return func() tea.Msg {
		return replaceLoad(epoch, m, fe, innerW, innerH, style)
	}
}

// replaceLoad is the pure-ish core run inside ReplaceLoadCmd (mirrors ReadAndHighlight).
func replaceLoad(epoch int, m search.Match, fe replace.FileEdits, innerW, innerH int, style *chroma.Style) tea.Msg {
	// innerW/innerH are reserved like ReadAndHighlight's — the pane does the center math.
	_ = innerW
	_ = innerH

	b, err := os.ReadFile(m.Path)
	if err != nil {
		return PreviewErrMsg{Epoch: epoch}
	}

	// TOCTOU-soft guard (D-11 / preview==apply safety): if the on-disk bytes no longer
	// match the derive-time hash, the file changed since the derive — DO NOT apply the
	// stale edits (the on-disk apply's TOCTOU gate would skip this file). Preview the
	// ORIGINAL bytes with the original submatch so the preview stays honest.
	if replace.Hash(b) != fe.Hash {
		return originalFallback(epoch, m, b, style)
	}

	// preview==apply (D-06): the SAME call ApplyFile uses on the SAME edits. On error fall
	// back to the original-bytes path (never paint a result the apply could not produce).
	replaced, aerr := udiff.ApplyBytes(b, fe.Edits)
	if aerr != nil {
		return originalFallback(epoch, m, b, style)
	}

	// Compute the replaced-span byte offsets IN the patched bytes via the running-delta
	// walk, then map the FIRST replaced span to its line + line-relative offsets so the
	// pane centers on the first change and paints the replaced span highlighted.
	lineNumber, submatches := replacedSpansOnFirstLine(replaced, fe.Edits)
	if lineNumber == 0 {
		// No edits (defensive) — center on the match's line with no extra highlight.
		lineNumber = m.LineNumber
	}

	lines, lexed, notice := classifyAndHighlight(replaced, filepath.Base(m.Path), style)
	return PreviewLoadedMsg{
		Epoch:      epoch,
		Lines:      lines,
		LineNumber: lineNumber,
		Submatches: submatches,
		Lexed:      lexed,
		Notice:     notice,
	}
}

// originalFallback highlights the ORIGINAL bytes with the original submatch — the D-10
// behavior — used when the TOCTOU hash mismatches or ApplyBytes errors so the preview never
// paints a stale/forged replacement (T-05-12-PA).
func originalFallback(epoch int, m search.Match, b []byte, style *chroma.Style) tea.Msg {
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

// replacedSpansOnFirstLine walks the (sorted, non-overlapping) edits tracking the running
// byte-length delta to derive each replaced span's offsets IN the patched bytes, finds the
// line each span falls on, and returns the 1-based line number of the FIRST replaced span
// plus the LINE-RELATIVE byte ranges of every replaced span that lands on that line (the
// pane's painter expects offsets into the matched line). Per <interfaces>: for each edit the
// patched span is [edit.Start+delta, edit.Start+delta+len(edit.New)), then delta accumulates
// len(edit.New) - (edit.End - edit.Start).
func replacedSpansOnFirstLine(patched []byte, edits []udiff.Edit) (lineNumber int, submatches []search.ByteRange) {
	if len(edits) == 0 {
		return 0, nil
	}

	// Precompute line start offsets in the patched bytes so a whole-file offset maps to
	// (line index, line-relative offset). lineStart[i] is the byte offset where line i
	// (0-based) begins.
	lineStart := []int{0}
	for i := 0; i < len(patched); i++ {
		if patched[i] == '\n' {
			lineStart = append(lineStart, i+1)
		}
	}

	// lineOf returns the 0-based line index containing whole-file byte offset off.
	lineOf := func(off int) int {
		// Linear-ish search is fine: edits are few. Find the last lineStart <= off.
		idx := 0
		for i, s := range lineStart {
			if s <= off {
				idx = i
			} else {
				break
			}
		}
		return idx
	}

	delta := 0
	firstLine := -1
	for _, e := range edits {
		start := e.Start + delta
		end := start + len(e.New)
		delta += len(e.New) - (e.End - e.Start)

		li := lineOf(start)
		if firstLine == -1 {
			firstLine = li
		}
		if li != firstLine {
			continue // only collect spans on the first replaced line
		}
		// Line-relative offsets into the first replaced line.
		base := lineStart[li]
		submatches = append(submatches, search.ByteRange{Start: start - base, End: end - base})
	}
	if firstLine == -1 {
		return 0, nil
	}
	return firstLine + 1, submatches // 1-based line number
}
