---
status: complete
phase: 01-foundation
source:
  - 01-01-SUMMARY.md
  - 01-02-SUMMARY.md
  - 01-03-SUMMARY.md
  - 01-04-SUMMARY.md
started: 2026-06-21
updated: 2026-06-21
---

## Current Test

[testing complete]

## Tests

### 1. Launch & 3-pane Miami-1984 layout (SC-1)
expected: App launches into alt-screen showing search bar + results (left ~30%) and preview (right ~70%) with a gradient help bar at the bottom, all in Miami-1984 charcoal/lavender/cyan colors.
result: pass

### 2. Focus switching with distinct border (SC-2)
expected: Pressing Tab cycles focus searchbar → results → preview (Shift+Tab reverses). The focused pane shows a distinctly colored (lavender) border; blurred panes use a muted gray-purple border. Only the border color changes — content is not dimmed.
result: pass

### 3. Resize reflow, split nudge & too-small guard (SC-3)
expected: Resizing the terminal reflows the layout cleanly to the 30/70 split with no overflow or garbled borders. Pressing `[` / `]` nudges the split left/right by ~5% (clamped 20–60%). Shrinking the terminal very small shows a "Terminal too small" guard instead of a broken layout. `q` or Ctrl+C quits.
result: pass
note: User initially tried `/` (the message separator); confirmed `[` and `]` nudge the split correctly.

### 4. ripgrep-missing install guidance (SC-4)
expected: With `rg` absent from PATH, the app prints "ripgrep (rg) not found on PATH", a labeled install list (Homebrew/apt/dnf/pacman/cargo), and exits non-zero WITHOUT launching the TUI.
result: pass
note: Verified by orchestrator — ran binary with rg masked from PATH; printed full guidance and exited code 1.

## Summary

total: 4
passed: 4
issues: 0
pending: 0
skipped: 0

## Gaps

[none yet]

## Notes

- SC-5 (no pane references raw colors — all styling from injected Styles) is enforced by the automated static guard `TestNoRawHexInPanes`, which is GREEN. It is not user-observable, so it is verified by test rather than manual UAT.
- Full suite `go test ./...` is GREEN (internal/app, internal/preflight, internal/theme).
