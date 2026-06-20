# Phase 1: Foundation - Context

**Gathered:** 2026-06-20
**Status:** Ready for planning

<domain>
## Phase Boundary

A runnable 3-pane TUI shell — search bar, results, preview — with Tab/Shift+Tab focus switching, window-resize reflow, a friendly "ripgrep missing" pre-flight gate, and the Miami-1984 theme injected into every pane via a Styles factory (no pane hardcodes a color). Delivers requirements **UI-03** (detect missing ripgrep + install guidance) and **THM-01** (Miami-1984 default theme).

This phase establishes the visual + interaction foundation everything else inherits. It does NOT implement search, preview rendering, persistence, or replace — those are later phases. The panes are styled shells, not yet wired to ripgrep.

</domain>

<decisions>
## Implementation Decisions

### Pane Layout
- **D-01:** Layout is a **left column + preview-right** arrangement (VS Code Search-panel muscle memory). Left column stacks the search bar (query + include/exclude glob fields) on top of the results list; the preview pane fills the right side.
- **D-02:** The left-column / preview split is **adjustable**, defaulting to **~30% left / ~70% preview**. The resize affordance itself is a small detail the planner can size (e.g. a keybinding to widen/narrow); what's locked is "user-adjustable, 30% default."
- **D-03:** A **persistent bottom help bar** shows context-aware keybinding hints (use the Bubbles `help` component). Present in the foundation shell from the start for discoverability.

### Miami-1984 Palette (Theme struct)
- **D-04:** Background is **near-black charcoal with a faint purple tint** (around `#0d0a14`) — almost black but still reads as synthwave. (Not pure black, not deep purple-navy.)
- **D-05:** Overall intensity is **restrained / pastel-synth** — calmer outrun pastels rather than full-saturation arcade neon. Optimizes for long-session readability while staying unmistakably Miami/outrun.
- **D-06:** Primary accent pairing is **lavender + cyan** — muted purple-lavender (~`#b794f6`) with soft cyan (~`#7dd3fc`). These anchor focus borders, selection, and (in later phases) match highlights. Hex values are starting points, not contractual — tune for legibility on the charcoal base.
- **D-07:** The theme uses **one signature multi-color sunset gradient** (pink→purple→cyan) — flat solid colors everywhere else. Lip Gloss v2 supports the gradient. See D-10 for placement.

### Focus Indication (works with locked Tab/Shift+Tab)
- **D-08:** Focus is shown by **border color only** — the focused pane gets the bright lavender/cyan accent border; unfocused panes get a muted gray-purple border.
- **D-09:** **No content dimming** of unfocused panes — content stays full brightness everywhere. Keeps the UI clean and content legible across all three panes.
- **D-10:** The signature sunset gradient lives **ambiently on the bottom help bar**, NOT on the focused pane. It is decorative/branding, not the focus indicator (which is the border per D-08). This deliberately decouples the gradient from focus state.

### ripgrep-Missing Flow (pre-flight terminal gate)
- **D-11:** The ripgrep check is a **pre-flight gate that runs entirely at the terminal level, BEFORE Bubble Tea starts.** None of the missing-rg handling happens inside the TUI rendering layer. This keeps `sudo`/network/package-manager messiness out of the full-screen renderer.
- **D-12:** Flow: on launch, check PATH for `rg`. If present → enter the TUI. If missing → print install guidance to the terminal listing **all** common install commands (brew / apt / dnf / pacman / cargo), and detect the likely package manager.
- **D-13:** Offer an interactive confirmed install: **`Install ripgrep now via <detected manager>? [y/N]`** at the normal terminal prompt (so a `sudo` password entry works naturally). On **y** → run the detected command, re-check PATH, launch the app on success. On **n**, unknown manager, or install failure → the full command list is already shown; **exit non-zero**.
- **D-14:** Scope note: the 1-key confirmed install is a small step beyond the strictly-scoped UI-03 ("detect + guide"), but it's tightly coupled to this same flow and cheap, so it is **kept in Phase 1** (not deferred). Silent/unattended auto-install was explicitly rejected as invasive and failure-prone.

### Claude's Discretion
- Exact resize affordance for the adjustable split (D-02) — keybinding choice, increments.
- Exact hex tuning of palette colors (D-04, D-06) for contrast/legibility on the charcoal base.
- Package-manager detection mechanism and command mapping (D-12, D-13).
- Architecture: focus state machine, Styles factory shape, window-size fan-out, tea.Cmd I/O discipline, XDG path resolution — all per the existing stack guidance in CLAUDE.md; not user decisions.

</decisions>

<canonical_refs>
## Canonical References

**Downstream agents MUST read these before planning or implementing.**

### Project planning
- `.planning/ROADMAP.md` §"Phase 1: Foundation" — phase goal, success criteria, and the four plan stubs (01-01 scaffold/pin stack, 01-02 AppModel/focus/layout, 01-03 Theme+Styles factory+Miami-1984, 01-04 XDG + ripgrep discovery).
- `.planning/REQUIREMENTS.md` — UI-03 and THM-01 definitions; also the broader requirement set that later phases inherit from this foundation.
- `.planning/PROJECT.md` §"Context" and §"Constraints" — Miami-1984 theme identity (synthwave/outrun), charm.land stack, single-binary distribution, Linux/macOS-first.

### Stack & implementation guidance
- `CLAUDE.md` (repo root) — authoritative tech-stack decisions: Bubble Tea v2 (`charm.land/*` vanity paths), Lip Gloss v2 (canvas/compositor for multi-pane layout + gradients), Bubbles v2 (`help`, `viewport`, `textinput`), `adrg/xdg` for config paths, ripgrep-on-PATH requirement. Read before scaffolding.

No external ADRs or design specs exist yet — requirements and look-and-feel are fully captured in the decisions above.

</canonical_refs>

<code_context>
## Existing Code Insights

### Reusable Assets
- None yet — greenfield repo. No `go.mod`, no `.go` files. Phase 1 plan 01-01 creates the module and pins the charm.land v2 stack.

### Established Patterns
- None in-repo yet. CLAUDE.md prescribes the patterns to establish: tea.Cmd I/O discipline, Theme→Styles factory injected through panes (no raw colors in panes), XDG config resolution.

### Integration Points
- This phase IS the integration substrate. The Styles factory built here is the seam every later pane (search, results, preview, dialogs) plugs into. The focus state machine and window-size fan-out are the contracts later panes consume.

</code_context>

<specifics>
## Specific Ideas

- Reference UX is **VS Code's Search panel** — left-column search controls + results, preview to the right (D-01).
- Aesthetic target is **outrun/synthwave dialed back to pastel** — "calm Miami at night," not arcade neon (D-04, D-05, D-06).
- Starting hex values offered as anchors: charcoal `#0d0a14`, lavender `#b794f6`, cyan `#7dd3fc`. Treat as direction, not contract.

</specifics>

<deferred>
## Deferred Ideas

- **Silent/unattended ripgrep auto-install** — explicitly rejected (invasive, sudo/network/distro-fragile). Not revisited.
- **Window-resize edge cases / minimum-terminal-size handling** — surfaced as a possible "more gray areas" topic but the user opted to proceed; planner should handle reflow + a sensible minimum-size guard as standard implementation. Not a separate phase.
- **App title/branding chrome beyond the help bar** — not pursued; help bar is the only chrome locked for Phase 1.

None of the above represents scope creep into other phases — discussion stayed within the Foundation domain.

</deferred>

---

*Phase: 1-foundation*
*Context gathered: 2026-06-20*
