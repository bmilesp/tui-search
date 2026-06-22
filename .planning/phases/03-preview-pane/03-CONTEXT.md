# Phase 3: Preview Pane - Context

**Gathered:** 2026-06-21
**Status:** Ready for planning

<domain>
## Phase Boundary

When the user opens a search result, the right-hand preview pane renders the
selected file with theme-following syntax highlighting, scrolled so the matched
line is centered with surrounding context, the matched text distinctly
highlighted, and the UI never freezes on large/minified/binary files
(highlighting is viewport-only and runs in a `tea.Cmd`). Delivers **PRV-01**
(syntax-highlighted preview of the selected file/match) and **PRV-02** (preview
centers on the matched line with context).

**In scope:** preview load-on-open, Chroma syntax highlighting (theme-aware,
viewport-only, per-file lexer cache), center-on-match scroll with context,
distinct match highlighting over syntax colors, a line-number gutter, and safe
fallbacks for files that can't be highlighted.

**NOT in this phase:**
- Inline editing of the previewed file — Phase 6 (PRV-03).
- Mouse click-to-focus and wheel scroll — Phase 6 (UI-02). See D-02 note: the
  preview's open-trigger is built so Phase 6 wires left-click into the same code
  path rather than a second mechanism.
- Glamour-rendered markdown — deferred (see Deferred Ideas).
- Replace/diff — Phase 5.

</domain>

<decisions>
## Implementation Decisions

### Preview Trigger (when the file loads)
- **D-01:** The preview loads a file **only on explicit open**, NOT live-follow.
  Arrowing the results cursor up/down does **not** load files; the user must
  explicitly select a match to populate the preview. (Today `Enter` already sets
  `m.selected` in `internal/app/app.go:244-248` — Phase 3 reacts to that.) Rationale:
  deliberate, never loads files scrolled past, cheaper.
- **D-02:** The open-trigger is currently **Enter**. The user also wants
  **left-click-to-open** the result into the preview — but mouse handling is
  scheduled for **Phase 6 (UI-02)**, so Phase 3 ships Enter-to-open and is
  structured so Phase 6 binds left-click to the *same* selection/load code path
  (not a parallel one). Left-click-to-open is therefore an explicit Phase 6
  follow-on, not a new behavior to design later.

### Match Highlighting (legible over any syntax color — SC-3)
- **D-03:** The matched span is marked with a **solid background block** (an
  accent background from the theme) while keeping the syntax foreground color of
  the token. Chosen over reverse-video (too loud, overrides token color) and over
  reusing the results-list `MatchHighlight` (lavender fg + bold + underline,
  which fights the syntax foreground underneath). Background-block is the most
  reliably legible over arbitrary Chroma colors and is the VS Code-like look.
- **D-04:** **Every match occurrence visible in the viewport is highlighted**,
  and the **specific match the user opened gets a brighter/stronger background
  block** so it's distinguishable from the other on-screen occurrences. (VS Code
  behavior.) This requires highlighting all submatches on visible lines, not just
  the opened one.
- **D-05:** Exact accent colors for the two highlight intensities (normal-visible
  vs active) come from the Miami-1984 theme `Styles` — Claude's discretion to
  pick/derive theme roles (e.g. a cyan/lavender background pair) that stay legible
  on the charcoal base. Must follow the active theme (SC-1), never hardcoded
  (SC-5).

### Markdown / File Rendering
- **D-06:** **No special markdown rendering.** `.md`/`.markdown` files render as
  **plain Chroma-highlighted source**, exactly like every other file type. No
  Glamour in this phase. Bonus: source rendering keeps line numbers aligned to
  where ripgrep found the match, so centering and the match highlight stay
  correct. (Glamour-rendered markdown view → Deferred Ideas.)

### Gutter & Line Numbers
- **D-07:** The preview shows a **line-number gutter** down the left side, and the
  **matched line's number is specially marked** (e.g. accent color and/or a
  marker glyph) so the user can locate the match and reconcile it with the line
  they saw in the results list. (VS Code style.) Exact marker styling is Claude's
  discretion, themed.

### Edge-Case Behavior (defaults accepted by user — "apply sensible defaults")
- **D-08:** **Binary / non-UTF8 / unlexable files** fall back to **plain text**
  (no syntax highlighting) rather than erroring; match highlighting + gutter still
  apply. Chroma's lexer detection failure → plaintext lexer.
- **D-09:** **Very large / minified files** must **not freeze the UI**. Highlight
  only the viewport slice in a `tea.Cmd` (per SC-4 and the plan stubs); for files
  beyond a sane threshold, degrade gracefully (e.g. plain text and/or a brief
  notice) instead of attempting full-file work. Exact threshold + degrade style is
  Claude's discretion within "never freeze."
- **D-10:** When the match is **near the top or bottom of the file**, centering
  **clamps to the file edges** (you can't scroll past line 1 or past EOF) — the
  match stays as centered as the edges allow.

### Claude's Discretion
- Chroma integration mechanics: per-file lexer cache, viewport-only highlighting,
  byte→rune offset mapping for the match background block, the `tea.Cmd` load/
  highlight pipeline — all per CLAUDE.md + the plan stubs; not user decisions.
- Exact theme roles/hex for the two match-highlight intensities (D-05) and the
  gutter/match-marker styling (D-07), tuned for legibility on charcoal.
- Large-file threshold and degrade strategy (D-09).
- How the preview reacts to selecting a *different* match in the *same* file
  (re-center) vs a new file (reload) — standard implementation.

</decisions>

<canonical_refs>
## Canonical References

**Downstream agents MUST read these before planning or implementing.**

### Project planning
- `.planning/ROADMAP.md` §"Phase 3: Preview Pane" — goal, the 4 success criteria,
  and the two plan stubs (03-01 viewport + file-load via `tea.Cmd` + center-on-
  match scroll; 03-02 Chroma lazy viewport-only highlighting + per-file lexer
  cache + theme-aware match highlight).
- `.planning/REQUIREMENTS.md` — **PRV-01** (syntax-highlighted preview of the
  selected file/match) and **PRV-02** (centers on matched line with context).
  Note PRV-03 (inline edit) is explicitly Phase 6, not here.
- `.planning/PROJECT.md` §"Context" — Glamour/Chroma roles in the stack;
  Miami-1984 theme identity that the highlighting must follow.

### Stack & implementation guidance
- `CLAUDE.md` (repo root) — authoritative stack: Chroma (`github.com/alecthomas/
  chroma/v2`) ANSI/terminal formatter for non-markdown syntax highlighting;
  Bubbles v2 `viewport` for the scrollable preview; Glamour available but
  intentionally NOT used this phase (D-06). Read before implementing.

### Existing code this phase extends
- `internal/panes/preview.go` — current preview shell (Bubbles `viewport`,
  empty-state copy "Select a result to preview."). The seam to flesh out.
- `internal/app/app.go` — `m.selected` / `SelectedResult()` (set on Enter,
  `app.go:244-248`); resize fan-out sets preview width/height
  (`app.go:414-415`). The preview load reacts here.
- `internal/search/message.go` — `search.Match` (`Path`, `LineNumber`, `Line`,
  `Submatches []ByteRange` as **byte** offsets) is the input to centering +
  match highlight; `ByteRange` is byte offsets, convert to rune/cell before
  painting.
- `internal/search/highlight.go` — existing byte→rune match-highlight logic for
  the results list; reuse/adapt the offset-mapping approach for the preview's
  background-block highlight.
- `internal/theme/styles.go` + `theme/theme.go` — `Styles` factory + Miami-1984
  palette; add the new preview/match-highlight/gutter roles here (no raw colors
  in panes — SC-5).

No external ADRs or design specs exist — requirements and UX are fully captured
in the decisions above.

</canonical_refs>

<code_context>
## Existing Code Insights

### Reusable Assets
- **`internal/panes/preview.go`** — already a `viewport.Model` shell with
  width/height fan-out wired; Phase 3 replaces its static content with loaded +
  highlighted file content and drives its scroll offset for centering.
- **`internal/search/highlight.go` (`HighlightLine`)** — established byte-offset →
  rune/cell highlighting with a fg-style + base-style; the preview's per-line
  background-block highlight can follow the same offset-mapping pattern.
- **`search.Match` + `ByteRange`** — selection already carries `Path`,
  `LineNumber` (1-based), `Line`, and byte-offset `Submatches`; enough to load
  the file, center on `LineNumber`, and highlight spans without re-running rg.
- **`theme.Styles` factory** — single source of color; add match-highlight
  (normal + active intensities) and gutter roles here.

### Established Patterns
- **tea.Cmd I/O discipline** (Phase 2 streaming) — file read + Chroma highlight
  must run in a `tea.Cmd`, never in `Update`, to keep the UI responsive (SC-4).
- **Epoch/stale-guard** (Phase 2 `search.message`) — if previews can be triggered
  rapidly, an analogous "latest selection wins" guard prevents a slow file-load
  from painting over a newer selection. Claude's discretion whether needed given
  D-01 (explicit open only, no live-follow).
- **No raw colors in panes** (SC-5 / Phase 1 D-08/D-09) — all preview styling via
  injected `Styles`; focus shown by border color only, no content dimming.

### Integration Points
- **Selection seam:** `app.go` Enter handler sets `m.selected`/`m.hasSelected`
  (`app.go:244-248`). Phase 3 emits a load `tea.Cmd` from this transition.
- **Resize seam:** `app.go:414-415` already feeds `RightInnerWidth`/
  `BodyInnerHeight` into the preview; centering math + viewport-only highlight
  must use the current inner height.
- **Focus seam:** preview is `FocusPreview` in the focus FSM; `View(focused)`
  already switches border color only (D-08/D-09 carried forward).

</code_context>

<specifics>
## Specific Ideas

- Reference UX is **VS Code's preview/peek**: line-number gutter, matched line
  marked, matched text on a colored background block, all visible occurrences of
  the term highlighted with the active one brighter.
- "Skip md rendering, just show the text" — the user explicitly wants `.md` shown
  as source, not formatted prose (D-06).
- Open trigger is deliberate (Enter / future left-click), not preview-follows-
  cursor — the user does not want a file loaded just by scrolling the results
  list (D-01).

</specifics>

<deferred>
## Deferred Ideas

- **Glamour-rendered markdown view** — opening `.md` as formatted markdown
  (headings/bold/lists). Explicitly skipped for Phase 3 (D-06). Could return as a
  future toggle/enhancement, but note it breaks line-to-match alignment, so it
  would need a separate non-centered reading mode. Not pursued now.
- **Live-follow / auto-preview as the results cursor moves** — considered and
  rejected for this phase (D-01). Could be revisited as an optional toggle later.
- **Left-click-to-open the preview** — wanted by the user but belongs to **Phase
  6 (UI-02, mouse polish)**; Phase 3 builds the open path so Phase 6 binds click
  into it. Tracked, not lost.
- **Next/prev-match navigation within the previewed file** (jump between hits in
  the same file from inside the preview) — not raised as required; a natural
  future enhancement once the preview exists.

None of the above is scope creep into the current phase — discussion stayed
within the Preview Pane domain.

</deferred>

---

*Phase: 3-preview-pane*
*Context gathered: 2026-06-21*
