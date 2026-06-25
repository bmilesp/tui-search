package panes

import (
	"fmt"

	"charm.land/lipgloss/v2"

	"tui-search/internal/theme"
)

// ConfirmModal is the project's first destructive-action gate (RPL-05 / D-03): the
// mandatory "Confirm Replace" dialog shown before ANY on-disk write. It mirrors
// FoldersModal's render discipline exactly — it builds a []string of rows,
// JoinVerticals them, and wraps the result in the injected Styles.Modal frame. It
// returns a STRING and NEVER places itself; the app centers it via lipgloss.Place
// (identical capture/overlay precedent to the Phase 4 folders modal). Like every
// pane it consumes ONLY the injected theme.Styles and references no raw color
// (SC-5 — no hex literal, no lipgloss.Color in this file).
//
// It carries no input surface of its own: the app's confirm-capture swallows every
// key except ctrl+c (quit) and esc (cancel), and Enter commits — so this pane only
// renders the pre-computed counts + skip lists the app hands it via SetSummary.
type ConfirmModal struct {
	styles theme.Styles

	matchCount int // total INCLUDED matches in the batch (D-03 blast-radius copy)
	fileCount  int // total INCLUDED files in the batch (D-03 blast-radius copy)
	toctou     int // files already known changed-on-disk that will be skipped (D-11)
	binary     int // binary/non-text files auto-excluded (D-14)

	width  int
	height int
}

// NewConfirmModal builds the modal from the injected Styles.
func NewConfirmModal(s theme.Styles) ConfirmModal {
	return ConfirmModal{styles: s}
}

// SetSummary records the counts the app gathered for the included batch plus any
// pre-known skip counts (TOCTOU/binary) so the modal surfaces blast radius and
// skips BEFORE the user commits (D-03/D-11/D-14, "never destroy data silently").
func (m *ConfirmModal) SetSummary(matchCount, fileCount, toctou, binary int) {
	m.matchCount = matchCount
	m.fileCount = fileCount
	m.toctou = toctou
	m.binary = binary
}

// SetWidth records the clamped modal width (min(width-8, 72) per UI-SPEC — the
// SAME clamp the folders modal uses, reused via clampModalWidth).
func (m *ConfirmModal) SetWidth(w int) { m.width = clampModalWidth(w) }

// SetHeight records the allotted height.
func (m *ConfirmModal) SetHeight(h int) { m.height = h }

// MatchCount / FileCount expose the recorded counts (status-copy + test helpers).
func (m ConfirmModal) MatchCount() int { return m.matchCount }
func (m ConfirmModal) FileCount() int  { return m.fileCount }

// View renders the bordered dialog STRING (the app centers it via lipgloss.Place —
// the modal never places itself). It paints the lavender title, the D-03 summary
// stating BOTH match and file counts, the TOCTOU/binary skip lines when those
// counts are non-zero (surfaced BEFORE apply per D-11/D-14), and the faint action
// hints. Color comes ONLY from the injected Styles (SC-5).
func (m ConfirmModal) View() string {
	var rows []string

	// Title (reuse the bold-lavender field-label role — UI-SPEC Confirm modal title).
	rows = append(rows, m.styles.FieldLabelActive.Render("Confirm Replace"))
	rows = append(rows, "")

	// D-03 summary — BOTH counts so the user grasps blast radius before committing.
	matchWord := "matches"
	if m.matchCount == 1 {
		matchWord = "match"
	}
	fileWord := "files"
	if m.fileCount == 1 {
		fileWord = "file"
	}
	rows = append(rows, m.styles.Base.Render(
		fmt.Sprintf("Replace %d %s in %d %s?", m.matchCount, matchWord, m.fileCount, fileWord)))

	// Skip lines (TOCTOU/binary) surfaced BEFORE apply when non-zero (D-11/D-14).
	// One blank row separates the summary from the skip notices (UI-SPEC spacing).
	if m.toctou > 0 || m.binary > 0 {
		rows = append(rows, "")
		if m.toctou > 0 {
			rows = append(rows, m.styles.ModalError.Render(
				fmt.Sprintf("%d files changed on disk — they will be skipped", m.toctou)))
		}
		if m.binary > 0 {
			rows = append(rows, m.styles.ModalError.Render(
				fmt.Sprintf("%d binary/non-text files excluded automatically", m.binary)))
		}
	}
	rows = append(rows, "")

	// Faint action hints (BorderMuted via the Banner role).
	rows = append(rows, m.styles.Banner.Render("⏎ apply · esc cancel"))

	body := lipgloss.JoinVertical(lipgloss.Left, rows...)

	style := m.styles.Modal
	if m.width > 0 {
		style = style.Width(m.width)
	}
	return style.Render(body)
}
