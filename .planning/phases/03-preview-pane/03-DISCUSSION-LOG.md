# Phase 3: Preview Pane - Discussion Log

> **Audit trail only.** Do not use as input to planning, research, or execution agents.
> Decisions are captured in CONTEXT.md — this log preserves the alternatives considered.

**Date:** 2026-06-21
**Phase:** 3-preview-pane
**Areas discussed:** Preview trigger, Match highlighting, Markdown files, Gutter & line numbers

---

## Preview Trigger

| Option | Description | Selected |
|--------|-------------|----------|
| Live-follow cursor | Preview updates as you arrow through results (VS Code). Needs debounce. | |
| Enter to open | Preview loads only on Enter (matches today's wiring). | ✓ (extended) |
| Live-follow, debounced | Follow cursor but fire only after it settles ~150ms. | |

**User's choice:** "Enter and left click to open only."
**Notes:** Explicit open only — no live-follow as the results cursor moves. User
also wants left-click-to-open; reconciled with roadmap by recording left-click as
a Phase 6 (mouse polish) follow-on wired into the same selection/load path. Phase 3
ships Enter-to-open.

---

## Match Highlighting

| Option | Description | Selected |
|--------|-------------|----------|
| Background block | Solid accent background behind the matched span, keep syntax fg. | ✓ |
| Reverse video | Invert fg/bg on the span. High-contrast but loud. | |
| Reuse results style | Lavender fg + bold + underline (fights syntax fg). | |

**User's choice:** Background block.

| Option (which matches) | Description | Selected |
|--------|-------------|----------|
| All, active brighter | Highlight all visible occurrences; opened match brighter. | ✓ |
| Active match only | Only the opened span highlighted. | |
| All, uniform | All visible matches highlighted identically. | |

**User's choice:** "All visible matches highlighted, active one brighter."
**Notes:** User's first free-text reply described the results-list grouping
(already built in Phase 2). Clarified the question was about the right-hand
full-file preview; user then confirmed all-visible + active-brighter for the
preview pane.

---

## Markdown Files

| Option | Description | Selected |
|--------|-------------|----------|
| Source (Chroma) | Render .md as syntax-highlighted source like any file; keeps line alignment. | ✓ |
| Rendered (Glamour) | Formatted markdown; reflows, breaks match-line alignment. | |
| Source now, rendered later | Chroma now, defer a Glamour toggle. | |

**User's choice:** "Lets skip md file rendering and just show the text."
**Notes:** Equivalent to Chroma source rendering — no Glamour this phase. Glamour
view recorded as a deferred idea.

---

## Gutter & Line Numbers

| Option | Description | Selected |
|--------|-------------|----------|
| Gutter, match marked | Line-number gutter, matched line specially marked. | ✓ |
| Gutter, plain | Line numbers, matched line not specially marked. | |
| No gutter | Clean text, no line numbers. | |

**User's choice:** Gutter, match marked.

---

## Edge Cases

**User's choice:** "Ready for context" — apply sensible defaults (no further
questions). Defaults recorded as D-08/D-09/D-10 in CONTEXT.md: binary/unlexable →
plain-text fallback; oversized/minified → degrade without freezing; match near
file edge → clamp centering to the edges.

---

## Claude's Discretion

- Chroma integration mechanics (per-file lexer cache, viewport-only highlight,
  byte→rune offset mapping, tea.Cmd pipeline).
- Exact theme roles/hex for the two match-highlight intensities and gutter/marker
  styling.
- Large-file threshold and degrade strategy.
- Re-center vs reload behavior when selecting another match in the same file.

## Deferred Ideas

- Glamour-rendered markdown view (breaks line-to-match alignment).
- Live-follow / auto-preview as the results cursor moves.
- Left-click-to-open the preview — Phase 6 (UI-02) follow-on.
- Next/prev-match navigation within the previewed file.
