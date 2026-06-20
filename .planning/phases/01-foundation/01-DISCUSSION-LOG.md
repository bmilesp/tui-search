# Phase 1: Foundation - Discussion Log

> **Audit trail only.** Do not use as input to planning, research, or execution agents.
> Decisions are captured in CONTEXT.md — this log preserves the alternatives considered.

**Date:** 2026-06-20
**Phase:** 1-foundation
**Areas discussed:** Pane layout, Miami-1984 palette, Focus indication, ripgrep-missing UX

---

## Pane Layout — Arrangement

| Option | Description | Selected |
|--------|-------------|----------|
| Top bar + split below | Search bar full-width on top; results (left) + preview (right) below | |
| Left column + preview right | Search + results stacked in left column; preview fills right (VS Code Search panel) | ✓ |
| Top bar + results left (narrow) | Top search bar; deliberately narrow results so preview dominates | |

**User's choice:** Left column + preview right
**Notes:** Closest to VS Code's Search panel muscle memory.

## Pane Layout — Split Width

| Option | Description | Selected |
|--------|-------------|----------|
| ~33% left / 67% preview | Preview-dominant | |
| ~40% left / 60% preview | Balanced | |
| 50/50 even split | Equal weight | |

**User's choice:** Other — "adjustable - default 30%"
**Notes:** Wants a user-adjustable split with a 30% default for the left column. Exact resize affordance left to the planner.

## Pane Layout — Chrome / Help bar

| Option | Description | Selected |
|--------|-------------|----------|
| Bottom help bar | Themed footer with context-aware keybinding hints (Bubbles help) | ✓ |
| Bottom bar, toggleable | Collapsible help bar | |
| No chrome (panes only) | Maximize content; no help bar | |

**User's choice:** Bottom help bar
**Notes:** —

---

## Miami-1984 Palette — Backdrop

| Option | Description | Selected |
|--------|-------------|----------|
| Deep purple-navy | Outrun sunset-sky background (~#1a1033) | |
| True black | Pure #000000, max neon contrast | |
| Near-black charcoal | Very dark gray-purple (~#0d0a14), faint purple tint | ✓ |

**User's choice:** Near-black charcoal
**Notes:** —

## Miami-1984 Palette — Neon Intensity

| Option | Description | Selected |
|--------|-------------|----------|
| Bold neon | Full-saturation hot pink + cyan everywhere | |
| Neon accents, muted base text | Full neon only on focus/selection/matches | |
| Restrained / pastel-synth | Softer outrun pastels throughout | ✓ |

**User's choice:** Restrained / pastel-synth
**Notes:** Calmer, long-session-friendly, still unmistakably outrun.

## Miami-1984 Palette — Accent Pairing

| Option | Description | Selected |
|--------|-------------|----------|
| Salmon pink + teal | Sunset + ocean combo, pastel | |
| Lavender + cyan | Muted purple-lavender + soft cyan, cooler/dreamier | ✓ |
| Coral + mint | Retro Miami-deco pastel | |

**User's choice:** Lavender + cyan
**Notes:** —

## Miami-1984 Palette — Gradient Usage

| Option | Description | Selected |
|--------|-------------|----------|
| One signature gradient | Single sunset gradient (pink→purple→cyan); flat elsewhere | ✓ |
| Flat solid colors only | No gradients | |
| You decide | Claude picks | |

**User's choice:** One signature gradient
**Notes:** Placement decided under Focus indication — ambient on the help bar.

---

## Focus Indication — Distinction style

| Option | Description | Selected |
|--------|-------------|----------|
| Bright border + dim others | Bright focused border + muted borders AND dimmed content on unfocused | |
| Border color only | Bright accent border focused, muted unfocused; no dimming | ✓ |
| Border + accented title | Bright border plus glowing pane title label | |

**User's choice:** Border color only
**Notes:** No content dimming — keeps all panes legible.

## Focus Indication — Gradient placement

| Option | Description | Selected |
|--------|-------------|----------|
| Focused pane's top border | Gradient moves with focus, doubles as focus cue | |
| App title bar only | Gradient on a fixed app title/header | |
| Help bar accent | Subtle ambient gradient along the bottom help bar | ✓ |

**User's choice:** Help bar accent
**Notes:** Gradient is decorative/ambient, decoupled from focus state.

---

## ripgrep-missing UX — Experience

| Option | Description | Selected |
|--------|-------------|----------|
| Full-screen takeover, themed | Themed full-screen message inside the TUI | |
| Shell loads + blocking banner | 3-pane shell renders with a blocking modal | |
| Pre-flight exit to terminal | Print guidance to terminal, exit before entering TUI | ✓ |

**User's choice:** Pre-flight exit to terminal (with confirmed install — see below)
**Notes:** Reconciled with the auto-install answer into a single terminal-level pre-flight gate.

## ripgrep-missing UX — Install guidance

| Option | Description | Selected |
|--------|-------------|----------|
| Detect OS, show one command | Single most-relevant command | |
| Show all common commands | List brew/apt/dnf/pacman/cargo | ✓ |
| One command + 'others' toggle | Detected best + full list behind a key | |

**User's choice:** Show all common commands

## ripgrep-missing UX — Auto-install

| Option | Description | Selected |
|--------|-------------|----------|
| Offer 1-key install (confirmed) | Detect manager, show exact command, run on confirmation, fall back to list | ✓ |
| Detect + guide only (this phase) | Show commands, no auto-run; defer offer-to-install | |
| Full auto-install, silent | Run install automatically without a prompt | |

**User's choice:** Offer 1-key install (confirmed)
**Notes:** User asked "can it auto-install on first launch?" Claude advised against silent install (sudo/network/distro-fragile; beyond scoped UI-03) and proposed a confirmed terminal-level prompt. Reconciled with "pre-flight exit to terminal": the whole rg flow runs at the terminal before Bubble Tea starts, so a `sudo` prompt works naturally; `[y/N]` install on confirm, else show all commands and exit non-zero. Kept in Phase 1 as a cheap, tightly-coupled addition.

---

## Claude's Discretion

- Exact resize affordance for the adjustable left/preview split.
- Hex tuning of palette colors for contrast on the charcoal base.
- Package-manager detection mechanism and command mapping.
- Architecture (focus state machine, Styles factory shape, window-size fan-out, tea.Cmd discipline, XDG resolution) — per CLAUDE.md stack guidance.

## Deferred Ideas

- Silent/unattended ripgrep auto-install — explicitly rejected.
- Window-resize edge cases / minimum-terminal-size handling — standard implementation, not a separate phase.
- App title/branding chrome beyond the help bar — not pursued for Phase 1.
