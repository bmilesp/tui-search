# Phase 1: Foundation - Research

**Researched:** 2026-06-20
**Domain:** Go terminal-UI (charm.land Bubble Tea **v2** stack), multi-pane layout, theming, pre-flight tooling checks
**Confidence:** HIGH (every library version, import path, and key API verified against the live Go module proxy and the downloaded v2 source in the module cache)

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions

**Pane Layout**
- **D-01:** Left column + preview-right (VS Code Search-panel muscle memory). Left column stacks the search bar (query + include/exclude glob fields) on top of the results list; preview pane fills the right side.
- **D-02:** Left/preview split is **adjustable**, defaulting to **~30% left / ~70% preview**. The resize affordance (keybinding to widen/narrow) is Claude's discretion; locked = "user-adjustable, 30% default."
- **D-03:** A **persistent bottom help bar** showing context-aware keybinding hints, using the Bubbles `help` component. Present from the start.

**Miami-1984 Palette (Theme struct)**
- **D-04:** Background = **near-black charcoal with faint purple tint** (~`#0d0a14`). Not pure black, not deep purple-navy.
- **D-05:** Overall intensity = **restrained / pastel-synth** — calmer outrun pastels, not full-saturation arcade neon. Optimize for long-session readability while staying unmistakably Miami/outrun.
- **D-06:** Primary accent pairing = **lavender + cyan** — muted purple-lavender (~`#b794f6`) + soft cyan (~`#7dd3fc`). Anchor focus borders, selection, later match highlights. Hex values are starting points, tune for legibility.
- **D-07:** **One signature multi-color sunset gradient** (pink→purple→cyan); flat solid colors everywhere else. Lip Gloss v2 supports the gradient. Placement per D-10.

**Focus Indication (with locked Tab/Shift+Tab)**
- **D-08:** Focus shown by **border color only** — focused pane gets the bright lavender/cyan accent border; unfocused panes get a muted gray-purple border.
- **D-09:** **No content dimming** of unfocused panes — content stays full brightness everywhere.
- **D-10:** Signature sunset gradient lives **ambiently on the bottom help bar**, NOT on the focused pane. Decorative/branding, deliberately decoupled from focus state (focus = border per D-08).

**ripgrep-Missing Flow (pre-flight terminal gate)**
- **D-11:** ripgrep check is a **pre-flight gate at the terminal level, BEFORE Bubble Tea starts.** None of the missing-rg handling happens inside the TUI rendering layer.
- **D-12:** On launch, check PATH for `rg`. Present → enter TUI. Missing → print install guidance listing **all** common install commands (brew / apt / dnf / pacman / cargo) and detect the likely package manager.
- **D-13:** Offer interactive confirmed install: **`Install ripgrep now via <detected manager>? [y/N]`** at the normal terminal prompt (so `sudo` password entry works naturally). On **y** → run detected command, re-check PATH, launch on success. On **n** / unknown manager / install failure → full command list already shown; **exit non-zero**.
- **D-14:** The 1-key confirmed install is kept in Phase 1 (small, tightly coupled, cheap). Silent/unattended auto-install was explicitly REJECTED.

### Claude's Discretion
- Exact resize affordance for the adjustable split (D-02) — keybinding choice, increments.
- Exact hex tuning of palette colors (D-04, D-06) for contrast/legibility on the charcoal base.
- Package-manager detection mechanism and command mapping (D-12, D-13).
- Architecture: focus state machine, Styles factory shape, window-size fan-out, tea.Cmd I/O discipline, XDG path resolution — per CLAUDE.md stack guidance; not user decisions.

### Deferred Ideas (OUT OF SCOPE)
- **Silent/unattended ripgrep auto-install** — explicitly rejected (invasive, sudo/network/distro-fragile). Not revisited.
- **Window-resize edge cases / minimum-terminal-size handling** — planner handles reflow + a sensible minimum-size guard as standard implementation. Not a separate phase.
- **App title/branding chrome beyond the help bar** — not pursued; help bar is the only chrome locked for Phase 1.
</user_constraints>

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| **UI-03** | App detects missing ripgrep and shows a clear error with install guidance | Pre-flight gate via `exec.LookPath("rg")` BEFORE `tea.NewProgram` (D-11); OS/package-manager detection via `/etc/os-release` + `runtime.GOOS` + `exec.LookPath` probing of `brew`/`apt`/`dnf`/`pacman`/`cargo`; `[y/N]` prompt via `bufio.Scanner` on stdin at the real terminal so `sudo` works (D-12/D-13). See [§ripgrep Pre-Flight Gate](#ripgrep-pre-flight-gate-ui-03) for full code. |
| **THM-01** | App ships with a Miami-1984 default theme | `Theme` struct (palette) → `Styles` factory (per-pane `lipgloss.Style` values) injected into every pane so no pane hardcodes a color (success criterion 5). Gradient via `lipgloss.Blend1D`. See [§Theme→Styles Factory](#theme-styles-factory-architecture-thm-01). |
</phase_requirements>

## Summary

This is a greenfield Go TUI built on the **charm.land v2** generation. The single highest-value research output is **correct, verified v2 API usage**, because Bubble Tea v2 changed several core idioms that nearly all training data and web examples (which are v1) get wrong. I verified every version, import path, and the breaking API shapes directly against `proxy.golang.org` and the downloaded v2 source in the module cache.

**The three v2 idioms a planner MUST encode** (all confirmed in source):
1. `Model.View()` returns a **`tea.View` struct**, not a `string`. Wrap content with `tea.NewView(s)` or set `view.Content`.
2. **Alt-screen and mouse are fields on the `tea.View` struct** (`v.AltScreen = true`, `v.MouseMode = tea.MouseModeCellMotion`) — NOT `tea.WithAltScreen()` / `tea.WithMouseCellMotion()` program options (those don't exist in v2).
3. `help.Model.View(keymap)` takes a `KeyMap` argument; `viewport.New(opts...)` takes functional options and uses `SetWidth`/`SetHeight`; `key.Matches` is now generic `Matches[Key fmt.Stringer]`.

**Two environment/version corrections to CLAUDE.md** (CLAUDE.md is the authority on *what* to use, but its version/Go-floor numbers are now stale):
- **Lip Gloss v2 latest is `v2.0.4`** (2026-06-12), not `v2.0.0`. Pin v2.0.4.
- **The v2 stack requires Go 1.25**, not 1.22. Every v2 module's `go.mod` declares `go 1.25.0`; `go get` refuses to build them on the floor of 1.22 and auto-downloads the `go1.25.x` toolchain. Local Go is **1.22.2** — set `go 1.25` in go.mod and rely on Go's toolchain auto-download (verified working), or install Go 1.25 explicitly.

**Validation correction:** the standard `github.com/charmbracelet/x/exp/teatest` package still imports **v1** Bubble Tea and is incompatible with v2 models. The v2-compatible harness is **`github.com/charmbracelet/x/exp/teatest/v2`** (imports `charm.land/bubbletea/v2`). Use the `/v2` path or you will get a compile error against your v2 `View() tea.View` signature.

**Primary recommendation:** Scaffold `go.mod` with `go 1.25`, pin `bubbletea/v2 v2.0.7` + `lipgloss/v2 v2.0.4` + `bubbles/v2 v2.1.0` + `adrg/xdg v0.5.3`, build the root `AppModel` around the v2 `View() tea.View` idiom with alt-screen as a View field, gate ripgrep entirely before `tea.NewProgram`, and route 100% of color through a `Theme → Styles` factory.

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| ripgrep presence check + install prompt (UI-03) | Pre-TUI terminal (plain stdin/stdout) | — | D-11 mandates this runs BEFORE the full-screen renderer so `sudo`/PM output isn't swallowed by alt-screen. Pure `os/exec` + `bufio`, no Bubble Tea. |
| 3-pane layout + focus state machine | Root `AppModel` (Bubble Tea Update/View) | Bubbles components per pane | The root owns focus and window dimensions; child components own their own scroll/input state. |
| Window-resize reflow | Root `AppModel` (`WindowSizeMsg` handler) | Child `.SetWidth/.SetHeight` | One `WindowSizeMsg` arrives at the root; root computes the 30/70 split and fans dimensions out to children. |
| Theme palette → concrete styles (THM-01) | `theme` package (`Theme` struct + `NewStyles(Theme)` factory) | Every pane consumes injected `Styles` | Single source of truth for color; panes receive `Styles`, never raw hex (success criterion 5). |
| Signature gradient help bar (D-07/D-10) | Help-bar render (root View) | `lipgloss.Blend1D` | Gradient is branding chrome owned by the root, decoupled from focus. |
| XDG config path | `config` package (`adrg/xdg`) | — | Foundation only establishes the path; persistence is Phase 4. |

## Standard Stack

All versions below were resolved against `proxy.golang.org` on 2026-06-20 and the full set was confirmed to resolve together into one consistent `go.mod`/`go.sum`.

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| Go toolchain | **1.25** (go.mod floor) | Language/build | `[VERIFIED: go get]` Every charm v2 module declares `go 1.25.0`; the toolchain auto-downloads `go1.25.x` when the floor is set. CLAUDE.md's "1.22 works" is **stale and wrong** for these pinned versions. |
| Bubble Tea v2 | `charm.land/bubbletea/v2` **v2.0.7** | TUI runtime (MVU loop, input, mouse, renderer) | `[VERIFIED: proxy.golang.org]` Latest v2.0.7 (2026-06-01). go.mod `module charm.land/bubbletea/v2`. |
| Lip Gloss v2 | `charm.land/lipgloss/v2` **v2.0.4** | Styling, color, layout, gradients | `[VERIFIED: proxy.golang.org]` Latest is **v2.0.4** (2026-06-12) — **correct CLAUDE.md's v2.0.0**. go.mod `module charm.land/lipgloss/v2`. |
| Bubbles v2 | `charm.land/bubbles/v2` **v2.1.0** | `help`, `textinput`, `viewport`, `key` components | `[VERIFIED: proxy.golang.org]` Latest v2.1.0 (2026-03-25). go.mod `module charm.land/bubbles/v2`; requires bubbletea/v2 + lipgloss/v2. |

### Supporting (needed in Phase 1)
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| `github.com/adrg/xdg` | **v0.5.3** | Resolve XDG config dir | `[VERIFIED: proxy.golang.org]` Phase 1 only establishes the path (`xdg.ConfigFile("tui-search/...")`). Persistence is Phase 4. |
| `os/exec`, `bufio`, `runtime` (stdlib) | — | ripgrep check, PM detection, `[y/N]` prompt | No dependency needed for UI-03. |

### Deferred to later phases (do NOT install in Phase 1 unless scaffolding wants them pinned early)
| Library | Version | Phase | Notes |
|---------|---------|-------|-------|
| `github.com/charmbracelet/glamour/v2` **or** `charm.land/glamour/v2` | **v2.0.1** | 3 | `[VERIFIED: proxy.golang.org]` **Resolves identically on BOTH paths** at v2.0.1 — this resolves the STATE.md "Glamour import-path ambiguity" blocker. Pick one path and pin it. |
| `github.com/alecthomas/chroma/v2` | **v2.27.0** | 3 | `[VERIFIED: proxy.golang.org]` |
| `github.com/aymanbagabas/go-udiff` | **v0.4.1** | 5 | `[VERIFIED: proxy.golang.org]` (already a transitive dep of lipgloss/v2). |
| `github.com/google/renameio/v2` | **v2.0.2** | 4/5 | `[VERIFIED: proxy.golang.org]` |
| `github.com/pelletier/go-toml/v2` | **v2.4.0** | 4 | `[VERIFIED: proxy.golang.org]` |
| `github.com/lrstanley/bubblezone/v2` | v2.0.0 | 6 | `[VERIFIED: proxy.golang.org]` Prototype native v2 mouse first (STATE.md blocker). |
| `github.com/bmatcuk/doublestar/v4` | v4.10.0 | 2 (optional) | `[VERIFIED: proxy.golang.org]` Client-side glob preview only, never matching. |

**Installation (Phase 1):**
```bash
go mod init tui-search        # then edit go.mod: set `go 1.25`
GOFLAGS=-mod=mod go get \
  charm.land/bubbletea/v2@v2.0.7 \
  charm.land/lipgloss/v2@v2.0.4 \
  charm.land/bubbles/v2@v2.1.0 \
  github.com/adrg/xdg@v0.5.3
go mod tidy
```
> ⚠️ On first `go get`, Go will print `requires go >= 1.25.0; switching to go1.25.x` and download the toolchain. This is expected and verified working on this machine (local Go 1.22.2).

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Bubble Tea v2 | Bubble Tea v1 | CLAUDE.md forbids v1 for greenfield; v1/v2 type incompatibility. Never. |
| `tea.View` struct return | (none — it's the v2 contract) | You cannot return a `string` from `View()` in v2; it won't satisfy the interface. |
| `adrg/xdg` | stdlib `os.UserConfigDir` | CLAUDE.md prefers xdg for spec-correctness; small dep, keep it. |

## Package Legitimacy Audit

> Go modules have a fundamentally different trust model than npm/PyPI: the module **path is the source URL**, the proxy records the **origin VCS repo** in the `Origin` field, and `go.sum` provides cryptographic checksums verified on every build. There is no slopsquatting vector equivalent to npm. Authoritative verification here is `proxy.golang.org` `Origin` + go.sum, NOT slopcheck (which cannot follow the `charm.land` vanity redirect).

| Package | Registry | Origin (verified) | Age (latest tag) | slopcheck | Disposition |
|---------|----------|-------------------|------------------|-----------|-------------|
| `charm.land/bubbletea/v2` v2.0.7 | Go proxy | github.com/charmbracelet/bubbletea | 18 days | [SUS]* | **Approved** |
| `charm.land/lipgloss/v2` v2.0.4 | Go proxy | github.com/charmbracelet/lipgloss | 7 days | [SUS]* | **Approved** |
| `charm.land/bubbles/v2` v2.1.0 | Go proxy | github.com/charmbracelet/bubbles | 86 days | [OK] | Approved |
| `github.com/adrg/xdg` v0.5.3 | Go proxy | github.com/adrg/xdg | ~20 mo | [OK] | Approved |

\* **slopcheck [SUS] verdicts are false positives, explained:** slopcheck flagged bubbletea/lipgloss because (a) it reads the **latest patch tag's** publish date (v2.0.7 = 18 days, v2.0.4 = 7 days) and treats "new" as suspicious — but these are patch releases of a GA library, not new packages; and (b) it reports "No source repository linked" because it cannot follow the `charm.land` vanity-import redirect to `github.com/charmbracelet/*`. The Go proxy `Origin.URL` field **does** resolve to the official charmbracelet GitHub repos (verified above), and `go.sum` provides integrity. These are the real, official Charm v2 libraries.

**Packages removed due to [SLOP] verdict:** none.
**Packages flagged [SUS] requiring a checkpoint:** none — the [SUS] flags are explained false positives from vanity-path + patch-recency; the `Origin` field confirms authenticity. No `checkpoint:human-verify` needed, but the planner may add one for `bubbletea/v2`/`lipgloss/v2` if it wants belt-and-suspenders confirmation before first install.

## Architecture Patterns

### System Architecture Diagram

```
                         ┌─────────────────────────────────────────────┐
   `tui-search` launch ─▶│  main() — PRE-TUI terminal layer (D-11)     │
                         │  exec.LookPath("rg")                         │
                         └───────────────┬─────────────────────────────┘
                            present?      │ missing?
                  ┌──────────────────────┘ └────────────────────────────┐
                  ▼                                                       ▼
        ┌──────────────────┐                         ┌──────────────────────────────────┐
        │ tea.NewProgram   │                         │ detect OS/PM (/etc/os-release,     │
        │ (AppModel)       │                         │  runtime.GOOS, LookPath brew/apt/  │
        └────────┬─────────┘                         │  dnf/pacman/cargo)                 │
                 │                                    │ print ALL install commands (D-12)  │
                 │  WindowSizeMsg / KeyPressMsg       │ prompt "Install via X? [y/N]" (D-13)│
                 ▼                                    └──────┬─────────────────┬───────────┘
   ┌──────────────────────────────────┐                    │ y               │ n / fail / unknown
   │ AppModel.Update(msg)             │                     ▼                 ▼
   │  • Tab/Shift+Tab → focus FSM     │            run install,        print list,
   │  • WindowSizeMsg → compute 30/70 │            re-LookPath         exit(1)  (D-13)
   │    split, fan-out SetWidth/Height│                 │ success → goto tea.NewProgram
   │  • route key to focused child    │
   └────────────┬─────────────────────┘
                │ AppModel.View() tea.View          ┌──────────────────────────────┐
                ▼                                    │ theme.Theme (Miami-1984)     │
   ┌──────────────────────────────────┐   inject    │   ↓ NewStyles(theme)         │
   │ View struct:                      │◀────────────│ theme.Styles (per-pane       │
   │  Content = JoinHorizontal(        │             │   lipgloss.Style values)     │
   │     leftCol(searchBar/results),   │             └──────────────────────────────┘
   │     previewPane)  + helpBar       │   every pane reads Styles, NO raw hex (THM-01)
   │  AltScreen = true                 │
   │  MouseMode = MouseModeCellMotion  │  ← v2: alt-screen & mouse are VIEW FIELDS
   └──────────────────────────────────┘
```

### Recommended Project Structure
```
tui-search/
├── go.mod                  # go 1.25; pinned v2 stack
├── main.go                 # PRE-TUI ripgrep gate (D-11) → tea.NewProgram
├── internal/
│   ├── preflight/          # ripgrep check, PM detection, [y/N] install (UI-03)
│   │   └── ripgrep.go
│   ├── theme/              # Theme struct + Styles factory + Miami-1984 (THM-01)
│   │   ├── theme.go        # Theme struct (palette)
│   │   ├── styles.go       # NewStyles(Theme) Styles
│   │   └── miami1984.go    # the embedded default Theme
│   ├── app/               # root AppModel: focus FSM, layout, resize fan-out
│   │   ├── app.go         # Model/Init/Update/View, focus state machine
│   │   ├── layout.go      # 30/70 split computation + reflow
│   │   └── keys.go        # key.Binding set + help KeyMap (D-03)
│   ├── panes/             # styled shells (no search/preview logic yet)
│   │   ├── searchbar.go   # textinput fields (query/include/exclude)
│   │   ├── results.go     # placeholder list shell
│   │   └── preview.go     # viewport shell
│   └── config/            # xdg path resolution (path only this phase)
│       └── paths.go
```

### Pattern 1: v2 Model with `View() tea.View`
**What:** The defining v2 idiom. `View()` returns a `tea.View` struct; alt-screen and mouse mode are set ON that struct.
**When to use:** The root `AppModel` (every Bubble Tea v2 program).
```go
// Source: charm.land/bubbletea/v2@v2.0.7 tea.go (Model interface L53-64, View struct L84+)
package app

import tea "charm.land/bubbletea/v2"

type Model struct {
	width, height int
	focus         Focus
	styles        theme.Styles
	// ... child components ...
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:                 // {Width, Height int}
		m.width, m.height = msg.Width, msg.Height
		m.layout()                          // fan-out to children
	case tea.KeyPressMsg:                   // v2 key message type
		switch {
		case key.Matches(msg, m.keys.Quit):
			return m, tea.Quit
		case key.Matches(msg, m.keys.NextPane):   // Tab
			m.focus = m.focus.Next()
		case key.Matches(msg, m.keys.PrevPane):   // Shift+Tab
			m.focus = m.focus.Prev()
		}
	}
	return m, nil
}

func (m Model) View() tea.View {            // ⬅ returns tea.View, NOT string
	body := lipgloss.JoinHorizontal(lipgloss.Top, m.leftColumn(), m.previewPane())
	content := lipgloss.JoinVertical(lipgloss.Left, body, m.helpBar())

	v := tea.NewView(content)
	v.AltScreen = true                       // ⬅ v2: alt-screen is a View field
	v.MouseMode = tea.MouseModeCellMotion    // ⬅ v2: mouse is a View field
	return v
}
```
> **v1→v2 landmine:** In v1 you wrote `func (m model) View() string` and started the program with `tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())`. In v2 **none of those options exist**; alt-screen/mouse move onto the `tea.View` struct. Any web example using `WithAltScreen()` is v1 and will not compile.

### Pattern 2: Starting the program (v2)
```go
// Source: charm.land/bubbletea/v2@v2.0.7 options.go (WithContext etc.)
p := tea.NewProgram(app.New(styles), tea.WithContext(ctx))
if _, err := p.Run(); err != nil { /* ... */ }
```
> v2 program options that DO exist: `WithContext`, `WithOutput`, `WithInput`, `WithEnvironment`, `WithoutSignalHandler`, `WithoutCatchPanics`, `WithoutSignals`, `WithoutRenderer`, `WithFilter`, `WithFPS`, `WithColorProfile`, `WithWindowSize`. `[VERIFIED: options.go]`

### Pattern 3: Window-size fan-out + 30/70 split (D-02, success criterion 3)
**What:** One `WindowSizeMsg` arrives at the root; root computes pane dimensions and pushes them down.
```go
// Source: bubbles/v2@v2.1.0 viewport.go (SetWidth/SetHeight)
func (m *Model) layout() {
	helpH := 1
	bodyH := m.height - helpH
	leftW := m.width * 30 / 100          // D-02 default 30%; make this a tunable field for the resize affordance
	rightW := m.width - leftW
	// account for borders (each bordered pane consumes 2 cols / 2 rows)
	m.preview.SetWidth(rightW - 2)
	m.preview.SetHeight(bodyH - 2)
	m.query.SetWidth(leftW - 2)          // textinput uses SetWidth
	// ... results list height = remaining left-column space ...
}
```

### Pattern 4: Border-only focus indication (D-08, D-09)
```go
// Source: lipgloss/v2@v2.0.4 set.go (Border, BorderForeground)
func (s Styles) Pane(focused bool) lipgloss.Style {
	b := lipgloss.NewStyle().Border(lipgloss.RoundedBorder())
	if focused {
		return b.BorderForeground(s.theme.AccentLavender)   // bright accent
	}
	return b.BorderForeground(s.theme.BorderMuted)          // muted gray-purple
}
// D-09: do NOT change Foreground/dim content based on focus — only the border color.
```

### Pattern 5: Signature sunset gradient on the help bar (D-07, D-10)
**What:** Build a per-character color ramp with `lipgloss.Blend1D(steps, pink, purple, cyan)` and apply it across the help bar text. The gradient is ambient branding, NOT a focus indicator.
```go
// Source: lipgloss/v2@v2.0.4 blending.go (Blend1D L18), set.go (StyleRanges / per-rune Foreground)
func (s Styles) GradientHelpBar(text string, width int) string {
	stops := lipgloss.Blend1D(width, s.theme.SunsetPink, s.theme.SunsetPurple, s.theme.SunsetCyan)
	var b strings.Builder
	for i, r := range []rune(text) {
		c := stops[min(i, len(stops)-1)]
		b.WriteString(lipgloss.NewStyle().Foreground(c).Render(string(r)))
	}
	return b.String()
}
```
> **Alternative for a gradient border** (not needed for D-10, but available): `lipgloss.Style.BorderForegroundBlend(c ...color.Color)` renders a gradient along a border natively. `[VERIFIED: set.go L628]` Keep this in mind if a later phase wants gradient borders — but per D-10 the gradient stays on the help bar, not panes.

### Pattern 6: Bubbles `help` bottom bar (D-03)
```go
// Source: bubbles/v2@v2.1.0 help/help.go (New L93, View(KeyMap) L108), key/key.go
type keyMap struct{ NextPane, PrevPane, Quit, WidenLeft, NarrowLeft key.Binding }
func (k keyMap) ShortHelp() []key.Binding { return []key.Binding{k.NextPane, k.Quit} }
func (k keyMap) FullHelp() [][]key.Binding { /* ... */ }

h := help.New()
helpView := h.View(m.keys)   // ⬅ v2: View takes the KeyMap as an argument
```
> **v2 note:** `help.Model.View(k KeyMap) string` — the KeyMap is passed to `View`, not stored on the model. `[VERIFIED: help/help.go L108]`

### Anti-Patterns to Avoid
- **`func View() string` / `tea.WithAltScreen()` / `tea.WithMouseCellMotion()`** — v1 only; do not compile in v2. Use the `tea.View` struct fields.
- **Hardcoding hex anywhere in a pane** — violates success criterion 5 + THM-01. All color flows from `theme.Styles`.
- **Running the ripgrep `[y/N]` prompt inside the Bubble Tea model** — violates D-11. The alt-screen renderer swallows `sudo` password prompts and PM output. Keep it pre-TUI.
- **Mixing v1 and v2 charm libs** — type-incompatible (`tea.Model`, `lipgloss.Style` differ across majors). Pin all four on the same v2 generation.
- **Using `github.com/charmbracelet/x/exp/teatest` (no `/v2`)** for tests — it imports v1 Bubble Tea; incompatible with `View() tea.View`. Use the `/v2` module.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Bottom help bar | Manual key-hint string assembly | Bubbles `help` (D-03) | Handles short/full toggle, width truncation, styling. |
| Query / glob input fields | Custom rune buffer + cursor | Bubbles `textinput` | Cursor, scrolling, placeholder, paste handled. |
| Scrollable preview | Manual line windowing | Bubbles `viewport` | Scroll math, `SetContent`, key/mouse scroll built in. |
| Color gradient | RGB lerp by hand | `lipgloss.Blend1D` (CIELAB) | Perceptually-correct blending in the right color space. |
| Pane composition | ANSI-width-aware string padding | `lipgloss.JoinHorizontal/JoinVertical/Place` | Correct handling of multi-width runes + ANSI codes. |
| XDG config path | Hardcoded `~/.config` | `adrg/xdg` | Honors `XDG_CONFIG_HOME`, macOS conventions. |
| Key matching | `if msg.String() == "tab"` chains | `key.Binding` + `key.Matches` | One source of truth for keys, feeds the help bar. |
| TUI integration test driver | Custom PTY harness | `x/exp/teatest/v2` | Drives the model, captures output, golden files. |

**Key insight:** The entire charm v2 stack exists so you don't rebuild input/layout/scroll primitives. Phase 1's job is wiring, not primitive-building.

## Common Pitfalls

### Pitfall 1: Writing v1 code from training data / web examples
**What goes wrong:** `View() string`, `tea.WithAltScreen()`, `tea.WithMouseCellMotion()` — all fail to compile against v2.
**Why it happens:** ~99% of Bubble Tea examples online are v1; the v2 GA is recent (Feb 2026).
**How to avoid:** Use the verified snippets in this doc. `View()` returns `tea.View`; alt-screen/mouse are `View` struct fields; check the [v2 UPGRADE guide](https://github.com/charmbracelet/bubbletea/blob/main/UPGRADE_GUIDE_V2.md).
**Warning signs:** Compiler error "cannot use ... as tea.View" or "undefined: tea.WithAltScreen".

### Pitfall 2: Go version floor (1.25, not 1.22)
**What goes wrong:** `go build` errors `module requires go >= 1.25.0` on the local 1.22.2.
**Why it happens:** Every charm v2 `go.mod` declares `go 1.25.0`; CLAUDE.md's "1.22 works" is stale.
**How to avoid:** Set `go 1.25` in `go.mod`. Go's toolchain auto-download fetches `go1.25.x` automatically (verified working). Optionally install Go 1.25 system-wide for faster, offline-safe builds.
**Warning signs:** "switching to go1.25.x" messages, or build failure if `GOTOOLCHAIN=local` is set (it is NOT here — auto works).

### Pitfall 3: ripgrep prompt inside alt-screen
**What goes wrong:** `sudo` password prompt and package-manager output disappear or corrupt the screen.
**Why it happens:** The alt-screen buffer captures terminal I/O; an interactive `sudo` can't render.
**How to avoid:** Run the entire UI-03 flow in `main()` BEFORE `tea.NewProgram` (D-11). Plain `os.Stdin`/`os.Stdout`.
**Warning signs:** Garbled output, hung `sudo`, prompt never appears.

### Pitfall 4: Non-TTY / piped stdin in the install prompt
**What goes wrong:** `Install via X? [y/N]` reads EOF immediately when stdin is not a terminal (CI, pipe), or hangs.
**Why it happens:** No interactive terminal to read `y`.
**How to avoid:** Detect a TTY (`golang.org/x/term.IsTerminal(int(os.Stdin.Fd()))`, or check `term` via the already-present `charmbracelet/x/term`). If not a TTY, skip the prompt, print the command list, exit non-zero. Treats D-13's "n/unknown/failure → exit non-zero" path as the default for non-interactive.
**Warning signs:** Hung CI, or an install firing without confirmation.

### Pitfall 5: Border width double-counting in the 30/70 split
**What goes wrong:** Panes overflow the terminal width / wrap incorrectly after resize.
**Why it happens:** A bordered `lipgloss.Style` adds 2 columns and 2 rows; forgetting to subtract them breaks the split.
**How to avoid:** Subtract border thickness when calling `SetWidth/SetHeight` on child components (see Pattern 3). Add a minimum-size guard (deferred note): below e.g. 60×15, render a single "terminal too small" message instead of the 3-pane layout.
**Warning signs:** Horizontal scrollbars, wrapped borders, panes off-screen on small terminals.

## Runtime State Inventory

> Not applicable. Phase 1 is greenfield scaffolding — no rename/refactor/migration. No stored data, live service config, OS-registered state, secrets, or build artifacts exist yet. Verified: repo has no `go.mod` and no `.go` files (checked `ls go.mod` → "no go.mod").

## Code Examples

### ripgrep Pre-Flight Gate (UI-03)
```go
// Source: stdlib os/exec, bufio, runtime; pattern verified against env (Pop!_OS: apt+cargo present, rg 14.1.1 present)
package preflight

import (
	"bufio"; "fmt"; "os"; "os/exec"; "runtime"; "strings"
)

// EnsureRipgrep returns nil if rg is on PATH (possibly after a confirmed install),
// or an error if the user declined / install failed / no TTY (caller exits non-zero).
func EnsureRipgrep() error {
	if _, err := exec.LookPath("rg"); err == nil {
		return nil // present → proceed (D-12)
	}
	mgr, cmd := detectInstaller()          // D-12: detect likely PM
	printAllInstallCommands()              // D-12: print ALL (brew/apt/dnf/pacman/cargo)

	if mgr == "" || !isTTY() {             // unknown PM or non-interactive → exit (D-13)
		return fmt.Errorf("ripgrep not found; install it and re-run")
	}
	fmt.Printf("\nInstall ripgrep now via %s? [y/N] ", mgr)
	sc := bufio.NewScanner(os.Stdin)
	if !sc.Scan() || strings.ToLower(strings.TrimSpace(sc.Text())) != "y" {
		return fmt.Errorf("ripgrep not found; install it and re-run")  // n → exit (D-13)
	}
	// run the detected command at the REAL terminal so sudo can prompt (D-13)
	c := exec.Command("sh", "-c", cmd)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("install failed: %w", err)                  // failure → exit (D-13)
	}
	if _, err := exec.LookPath("rg"); err != nil {
		return fmt.Errorf("ripgrep still not found after install")
	}
	return nil // success → launch (D-13)
}

// detectInstaller picks the most likely PM by OS + PATH probing (Claude's discretion, D-12/D-13).
func detectInstaller() (name, command string) {
	type pm struct{ bin, label, cmd string }
	var candidates []pm
	switch runtime.GOOS {
	case "darwin":
		candidates = []pm{{"brew", "Homebrew", "brew install ripgrep"}}
	default: // linux
		// prefer the distro PM, then cargo as a universal fallback
		candidates = []pm{
			{"apt-get", "apt", "sudo apt-get install -y ripgrep"},
			{"dnf", "dnf", "sudo dnf install -y ripgrep"},
			{"pacman", "pacman", "sudo pacman -S --noconfirm ripgrep"},
		}
	}
	candidates = append(candidates, pm{"cargo", "cargo", "cargo install ripgrep"})
	// Optionally read /etc/os-release ID/ID_LIKE to break ties; PATH presence is the strongest signal.
	for _, c := range candidates {
		if _, err := exec.LookPath(c.bin); err == nil {
			return c.label, c.cmd
		}
	}
	return "", ""
}
```
> Verified against the live environment: `exec.LookPath` for `apt-get`, `cargo` succeed on this Pop!_OS box; `/etc/os-release` reports `ID=pop ID_LIKE="ubuntu debian"` (so apt is correctly preferred). On a fresh machine missing `rg`, the same flow runs.

### Theme→Styles Factory (THM-01)
```go
// Source: lipgloss/v2@v2.0.4 color.go (Color L68), set.go (Foreground/Border/BorderForeground)
package theme

import "charm.land/lipgloss/v2"
import "image/color"

// Theme = pure palette (Miami-1984). Hex values are D-04/D-06 starting points, tune for legibility.
type Theme struct {
	BgCharcoal     color.Color // ~#0d0a14  (D-04)
	FgText         color.Color // soft off-white
	AccentLavender color.Color // ~#b794f6  (D-06, focused border)
	AccentCyan     color.Color // ~#7dd3fc  (D-06)
	BorderMuted    color.Color // muted gray-purple (D-08 unfocused)
	SunsetPink     color.Color // gradient stop (D-07)
	SunsetPurple   color.Color
	SunsetCyan     color.Color
}

func Miami1984() Theme {
	return Theme{
		BgCharcoal:     lipgloss.Color("#0d0a14"),
		FgText:         lipgloss.Color("#e6e0f0"),
		AccentLavender: lipgloss.Color("#b794f6"),
		AccentCyan:     lipgloss.Color("#7dd3fc"),
		BorderMuted:    lipgloss.Color("#4a3f63"),
		SunsetPink:     lipgloss.Color("#ff7eb6"),
		SunsetPurple:   lipgloss.Color("#b794f6"),
		SunsetCyan:     lipgloss.Color("#7dd3fc"),
	}
}

// Styles = concrete lipgloss.Style values built from a Theme. Panes consume THIS, never raw hex.
type Styles struct {
	theme        Theme
	Base         lipgloss.Style
	FocusedPane  lipgloss.Style
	BlurredPane  lipgloss.Style
	HelpBar      lipgloss.Style
}

func NewStyles(t Theme) Styles {
	base := lipgloss.NewStyle().Foreground(t.FgText).Background(t.BgCharcoal)
	pane := base.Border(lipgloss.RoundedBorder())
	return Styles{
		theme:       t,
		Base:        base,
		FocusedPane: pane.BorderForeground(t.AccentLavender), // D-08
		BlurredPane: pane.BorderForeground(t.BorderMuted),    // D-08
		HelpBar:     base, // gradient applied per-rune at render time (Pattern 5)
	}
}
```
> **Wiring contract (success criterion 5 / THM-01):** `main()` builds `theme.NewStyles(theme.Miami1984())` once, passes `Styles` into `app.New(styles)`, and `AppModel` passes the relevant sub-styles to each pane constructor. Grep-test: no `.go` file under `internal/panes/` may contain a `#` hex literal or `lipgloss.Color(` call (see Validation Architecture).

## State of the Art

| Old Approach (v1) | Current Approach (v2) | When Changed | Impact |
|-------------------|------------------------|--------------|--------|
| `View() string` | `View() tea.View` (struct) | v2 GA Feb 2026 | Core interface change; all models must update. |
| `tea.WithAltScreen()` option | `view.AltScreen = true` field | v2 | Alt-screen moved to render-time View. |
| `tea.WithMouseCellMotion()` option | `view.MouseMode = tea.MouseModeCellMotion` | v2 | Mouse moved to render-time View. |
| `tea.KeyMsg` | `tea.KeyPressMsg` (+ `KeyReleaseMsg`) | v2 | Richer keyboard input; `key.Matches` now generic over `fmt.Stringer`. |
| `github.com/charmbracelet/*` import paths | `charm.land/*` vanity paths | v2 | Use vanity paths for v2 (glamour resolves on both). |
| `viewport.Model{Width,Height}` direct fields | `viewport.New(opts...)` + `SetWidth/SetHeight` | v2 | Functional-options constructor. |
| `help.View()` | `help.View(keymap)` | v2 | KeyMap passed at render. |

**Deprecated/outdated (per this research, correcting CLAUDE.md):**
- CLAUDE.md "Lip Gloss v2.0.0" → actual latest **v2.0.4**.
- CLAUDE.md "Go 1.22 works" → v2 modules require **Go 1.25** floor.
- STATE.md "Glamour import-path ambiguity" → **resolved**: both `charm.land/glamour/v2` and `github.com/charmbracelet/glamour/v2` resolve to v2.0.1; pick one.

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|-------|---------|---------------|
| A1 | Per-rune `Foreground(stops[i])` is the idiomatic way to paint the help-bar gradient (vs. a single built-in "gradient text" helper) | Pattern 5 | Low — `Blend1D` is verified; if a text-gradient helper exists I missed, the manual approach still works correctly, just slightly more verbose. |
| A2 | `golang.org/x/term.IsTerminal` (or `charmbracelet/x/term`) is the right TTY check for the non-interactive prompt guard | Pitfall 4 | Low — standard idiom; alternative is checking `os.Stdin.Stat()` mode bits. |
| A3 | Reading `/etc/os-release` ID/ID_LIKE is only a tie-breaker; PATH probing of PM binaries is the primary signal | Code Examples (detectInstaller) | Low — PATH presence is the strongest correctness signal; os-release only refines ordering. This is explicitly Claude's-discretion per D-12/D-13. |
| A4 | Exact Miami-1984 hex values (`#0d0a14`, `#b794f6`, `#7dd3fc`, sunset stops) | Code Examples (Miami1984) | Low by design — CONTEXT D-04/D-06 mark hex as "starting points, not contractual"; tune for legibility. |

## Open Questions (RESOLVED)

1. **Lip Gloss v2 canvas/compositor vs JoinHorizontal/JoinVertical for the 3-pane layout (D-01)**
   - What we know: Both exist in v2.0.4 — `JoinHorizontal/JoinVertical/Place` (string composition) and `NewLayer`/canvas (absolute positioning) `[VERIFIED: join.go, layer.go]`.
   - What's unclear: For a simple static 30/70 split, Join* is simpler and battle-tested; the canvas adds value mainly for overlapping/floating elements (dialogs in later phases).
   - Recommendation: **Use `JoinHorizontal`/`JoinVertical` for Phase 1.** Defer the canvas/compositor to phases that need overlays (e.g., Phase 5 confirm dialog, Phase 7 theme picker). This also sidesteps the documented bubblezone-vs-canvas conflict (STATE.md, Phase 6).

2. **Resize affordance keybinding for the adjustable split (D-02, Claude's discretion)**
   - Recommendation: bind e.g. `Ctrl+←`/`Ctrl+→` (or `[`/`]`) to nudge `leftPct` by ±5% within clamps (e.g. 20–60%), stored as an int field on `AppModel`. Surface in the help bar.

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|------------|------------|-----------|---------|----------|
| Go toolchain | Build | ✓ (1.22.2 local) | 1.22.2 | **Insufficient for v2** — set `go 1.25` in go.mod; Go auto-downloads go1.25.x (verified working). Or install Go 1.25. |
| ripgrep (`rg`) | UI-03 (runtime; dev convenience) | ✓ | 14.1.1 | n/a — its absence is the very thing UI-03 handles. |
| Go module proxy (proxy.golang.org) | `go get` of v2 stack | ✓ | — | Vendor or GOPROXY mirror if offline. |
| apt / cargo (package managers) | UI-03 install-command detection (dev box) | ✓ (apt, cargo) | — | brew/dnf/pacman covered by the printed command list. |

**Missing dependencies with no fallback:** none.
**Missing dependencies with fallback:**
- Go 1.25 toolchain not installed system-wide — fallback is Go's automatic toolchain download (triggered by `go 1.25` in go.mod), verified working on this machine. The planner should add an explicit "first `go get` downloads go1.25.x; ensure `GOTOOLCHAIN` is not `local`" note to the scaffold task.

## Validation Architecture

> nyquist_validation is enabled (config.json `workflow.nyquist_validation: true`). MVP/Walking-Skeleton mode is active — validation targets "the vertical slice RUNS and is correct," not exhaustive coverage.

### Test Framework
| Property | Value |
|----------|-------|
| Framework | Go stdlib `testing` (`go test`) + `github.com/charmbracelet/x/exp/teatest/v2` for model-level integration |
| Config file | none (Go convention — `*_test.go` files) — see Wave 0 |
| Quick run command | `go test ./internal/...` |
| Full suite command | `go test ./... && go vet ./... && go build ./...` |

> ⚠️ **Validation landmine (verified):** the non-`/v2` `github.com/charmbracelet/x/exp/teatest` imports **v1** Bubble Tea (`tea "github.com/charmbracelet/bubbletea"`) and will NOT compile against a v2 `View() tea.View` model. Use **`github.com/charmbracelet/x/exp/teatest/v2`** (imports `charm.land/bubbletea/v2`). `[VERIFIED: module cache import lines]` Its API: `teatest.NewTestModel(tb, m, opts...)`, `tm.Send(msg)`, `tm.WaitFinished(...)`, `tm.FinalModel(...)`, golden-file output via `teatest.WaitFor`.

### Phase Requirements → Test Map
| Req / Criterion | Behavior | Test Type | Automated Command | File Exists? |
|------|----------|-----------|-------------------|-------------|
| SC-1 / THM-01 | App renders a 3-pane layout styled by Miami-1984 | integration | `go test ./internal/app -run TestThreePaneRenders` | ❌ Wave 0 |
| SC-2 | Tab/Shift+Tab moves focus; focused pane border differs | unit | `go test ./internal/app -run TestFocusCycle` | ❌ Wave 0 |
| SC-3 | `WindowSizeMsg` reflows to 30/70 without overflow | unit | `go test ./internal/app -run TestLayoutSplit` | ❌ Wave 0 |
| SC-4 / UI-03 | Missing rg → install guidance, [y/N], exit codes | unit (exec stub) | `go test ./internal/preflight` | ❌ Wave 0 |
| SC-5 / THM-01 | No pane hardcodes a color (all via Styles) | static grep test | `go test ./internal/theme -run TestNoRawHexInPanes` | ❌ Wave 0 |

### Sampling Rate
- **Per task commit:** `go build ./... && go test ./internal/<touched-pkg>/...`
- **Per wave merge:** `go test ./... && go vet ./...`
- **Phase gate:** `go test ./... && go vet ./... && go build ./...` all green before `/gsd:verify-work`, plus a manual launch (`go run .`) to confirm the shell renders and Tab cycles focus (TUI visual = manual).

### Test-design notes
- **preflight (UI-03):** inject the `exec.LookPath`/command-runner and stdin reader as interfaces or function fields so tests can stub "rg missing", feed `y`/`n`/EOF, and assert the printed command list + exit behavior — no real installs.
- **theme/Styles:** table test that `NewStyles(Miami1984())` produces distinct focused vs blurred border colors (D-08) and that focused/blurred differ only in border (D-09, no fg/bg change).
- **No-raw-color guard (SC-5):** a Go test that walks `internal/panes/*.go` and fails if any contains a `#`-hex literal or `lipgloss.Color(` call — enforces the injection contract mechanically.
- **layout:** pure function `computeLayout(w, h, leftPct) → rects`; table-test edge cases including the minimum-size guard.

### Wave 0 Gaps
- [ ] `internal/preflight/ripgrep_test.go` — covers UI-03 (rg present/missing, y/n/EOF, exit codes) with stubbed exec
- [ ] `internal/theme/styles_test.go` — covers THM-01 / SC-5 (distinct focus borders, no-raw-hex grep guard)
- [ ] `internal/app/app_test.go` — covers SC-2 (focus cycle), SC-3 (layout split), SC-1 (renders) via `teatest/v2`
- [ ] go.mod test dep: `go get github.com/charmbracelet/x/exp/teatest/v2@latest`
- [ ] No framework install needed (stdlib `testing`).

## Security Domain

> `security_enforcement` is not present in config.json (treated as enabled). Phase 1 is a local single-user terminal tool with no network, auth, sessions, or persistence; the only security-relevant surface is the UI-03 install flow that may invoke `sudo`.

### Applicable ASVS Categories
| ASVS Category | Applies | Standard Control |
|---------------|---------|------------------|
| V2 Authentication | no | No accounts/auth in this tool. |
| V3 Session Management | no | No sessions. |
| V4 Access Control | no | Single local user. |
| V5 Input Validation | yes (light) | The `[y/N]` prompt accepts only `y`; everything else declines. Install commands are a fixed all-list, NOT user-composed — no string-built shell from untrusted input. |
| V6 Cryptography | no | None in this phase (go.sum integrity is handled by the Go toolchain). |
| V10/V12 Malicious code / Files | yes (light) | Don't auto-run installs; require explicit `y` (D-13); reject non-TTY auto-install (Pitfall 4); never pass user input into the `sh -c` install string. |

### Known Threat Patterns for {Go CLI invoking sudo / package managers}
| Pattern | STRIDE | Standard Mitigation |
|---------|--------|---------------------|
| Command injection via crafted input into the install shell | Tampering / EoP | Install command strings are hardcoded constants chosen from a fixed map; no user-supplied data is interpolated. Prefer `exec.Command(bin, args...)` over `sh -c` where feasible (the `sh -c` here wraps a constant). |
| Silent privilege escalation | EoP | Never auto-install; explicit `y` confirmation (D-13); `sudo` prompts at the real terminal so the user authenticates consciously (D-11). |
| Supply-chain (dependency integrity) | Tampering | `go.sum` checksums + `proxy.golang.org` origin verification (see Package Legitimacy Audit). Commit `go.sum`. |
| Non-interactive auto-install (CI hijack) | EoP | TTY check; non-interactive path prints list + exits non-zero, never installs (Pitfall 4). |

## Sources

### Primary (HIGH confidence — verified this session)
- `proxy.golang.org` `@latest` endpoints — exact versions + publish dates + Origin VCS repos for bubbletea/v2 (v2.0.7), lipgloss/v2 (v2.0.4), bubbles/v2 (v2.1.0), glamour/v2 (v2.0.1, both paths), chroma/v2 (v2.27.0), adrg/xdg (v0.5.3), go-toml/v2 (v2.4.0), go-udiff (v0.4.1), renameio/v2 (v2.0.2), bubblezone/v2 (v2.0.0), doublestar/v4 (v4.10.0), teatest + teatest/v2.
- Downloaded v2 source (`$GOMODCACHE`):
  - `charm.land/bubbletea/v2@v2.0.7/tea.go` — `Model` interface (`Init() Cmd`, `Update(Msg)(Model,Cmd)`, `View() View`), `View` struct (`Content`, `AltScreen`, `MouseMode`, `OnMouse`, `Cursor`...), `tea.NewView`.
  - `.../bubbletea/v2/options.go` — full ProgramOption list (no WithAltScreen/WithMouse).
  - `.../bubbletea/v2/screen.go`, `mouse.go`, `key.go` — `WindowSizeMsg{Width,Height}`, `KeyPressMsg`, `MouseMode` constants.
  - `charm.land/lipgloss/v2@v2.0.4/blending.go` (`Blend1D`, `Blend2D`), `set.go` (`Foreground`, `Border`, `BorderForeground`, `BorderForegroundBlend`), `join.go`, `layer.go`, `align.go` (`StyleRanges`/`StyleRunes`).
  - `charm.land/bubbles/v2@v2.1.0/help/help.go` (`New`, `View(KeyMap)`), `key/key.go` (`NewBinding`, `WithKeys`, `WithHelp`, generic `Matches`), `textinput/textinput.go`, `viewport/viewport.go` (`New(opts...)`, `SetWidth/SetHeight`).
  - `github.com/charmbracelet/x/exp/teatest/teatest.go` (imports v1) and `.../teatest/v2/teatest.go` (imports `charm.land/bubbletea/v2`).
- `go get` end-to-end resolution test in `/tmp/v2probe` — confirmed the full v2 stack resolves into one go.mod and that Go auto-downloads the 1.25 toolchain.
- Live environment probes — `go version` (1.22.2), `rg --version` (14.1.1), `/etc/os-release` (Pop!_OS, apt+cargo).

### Secondary (MEDIUM confidence)
- CLAUDE.md repo stack guidance (authoritative on *what* to use; version/Go-floor numbers corrected against the proxy above).

### Tertiary (LOW confidence)
- None relied upon. slopcheck `[SUS]` verdicts were investigated and dismissed as vanity-path false positives (see audit).

## Metadata

**Confidence breakdown:**
- Standard stack & versions: **HIGH** — every version + import path verified against proxy.golang.org and the full set resolved together.
- v2 API shapes (View struct, alt-screen/mouse fields, help/viewport/key APIs): **HIGH** — read directly from downloaded v2 source.
- ripgrep pre-flight / PM detection: **HIGH** for the Go patterns (stdlib, env-verified); **MEDIUM** for exact PM command strings (standard but distro-version-sensitive).
- Theme/Styles architecture: **HIGH** for the Lip Gloss API; hex values intentionally **LOW/discretionary** per D-04/D-06.
- Validation (teatest/v2 requirement): **HIGH** — incompatibility of the non-v2 teatest confirmed by reading its import line.

**Research date:** 2026-06-20
**Valid until:** ~2026-07-20 (fast-moving ecosystem — re-verify lipgloss/bubbles patch versions before scaffold if more than a few weeks elapse).
