# Roadmap: tui-search

## Overview

tui-search is built strict bottom-up so every step yields a runnable terminal app. We lay a foundation that pins Bubble Tea v2, resolves XDG config paths, raises a 3-pane shell with focus switching, checks for ripgrep, and wires the Miami-1984 Theme to Styles factory BEFORE any pane can hardcode a color. We then prove the core value path — streaming `rg --json` search into a virtualized, grouped results tree with glob filters and option toggles — followed by a syntax-highlighted preview pane. Workspace persistence (add/remove folders, autosave, restore) lands before the highest-risk deliverable: the Replace Engine, shipped as one indivisible phase (diff preview, per-match toggle, confirm, atomic write, snapshot undo, TOCTOU guard). Inline editing and mouse polish layer on the proven read-and-replace flow, and theming extensions plus named workspaces close out v1 as enhancements on already-proven services.

## Phases

**Phase Numbering:**

- Integer phases (1, 2, 3): Planned milestone work
- Decimal phases (2.1, 2.2): Urgent insertions (marked with INSERTED)

Decimal phases appear between their surrounding integers in numeric order.

- [x] **Phase 1: Foundation** - Runnable 3-pane shell, Bubble Tea v2 pinned, ripgrep check, Miami-1984 Theme to Styles factory wired through all panes (completed 2026-06-20)
- [x] **Phase 2: Search Core** - Streaming ripgrep search with glob filters, option toggles, virtualized grouped results, keyboard navigation (completed 2026-06-21)
- [x] **Phase 3: Preview Pane** - Syntax-highlighted, match-centered file preview for the selected result (completed 2026-06-22)
- [x] **Phase 4: Workspace Persistence** - Add/remove folders, autosaved single workspace, query history, restore-on-launch (completed 2026-06-24)
- [ ] **Phase 5: Replace Engine** - Safe multi-file find & replace: diff preview, per-match toggle, confirm, atomic write, snapshot undo, TOCTOU guard
- [ ] **Phase 6: Inline Editing + Mouse Polish** - Edit and save the focused file in the preview pane; mouse click-to-focus and scroll
- [ ] **Phase 7: Theming Extensions + Named Workspaces** - Runtime theme switching, extra built-in themes, custom theme files, multiple named workspaces

## Phase Details

### Phase 1: Foundation

**Goal**: A runnable 3-pane TUI shell with focus switching, window resize, a friendly ripgrep-missing message, and the Miami-1984 Theme to Styles factory injected into every pane.
**Mode:** mvp
**Depends on**: Nothing (first phase)
**Requirements**: UI-03, THM-01
**Success Criteria** (what must be TRUE):

  1. User can launch the app and see a 3-pane layout (search bar, results, preview) styled with the Miami-1984 theme.
  2. User can switch focus between panes (Tab/Shift+Tab) and the focused pane shows a distinct themed border.
  3. The layout reflows correctly when the terminal window is resized.
  4. With ripgrep absent from PATH, the app shows a clear error with OS-specific install guidance instead of a blank or cryptic failure.
  5. No pane references raw colors — all styling comes from the injected Styles built from the active Theme.

**Plans**: 4 plans

Plans:
**Wave 1**

- [x] 01-01-PLAN.md — Scaffold Go module + pinned charm.land v2 stack (go 1.25), Wave 0 RED test stubs (teatest/v2)
- [x] 01-02-PLAN.md — Miami-1984 Theme + NewStyles factory + gradient help-bar helper + no-raw-hex guard (THM-01/SC-5)

**Wave 2** *(blocked on Wave 1 completion)*

- [x] 01-03-PLAN.md — Root AppModel (v2 View()/focus FSM/resize fan-out) + 3 styled pane shells + gradient help bar (SC-1/2/3/5)

**Wave 3** *(blocked on Wave 2 completion)*

- [x] 01-04-PLAN.md — Pre-TUI ripgrep gate (UI-03) + XDG config-path seam + main() wiring (SC-4)

### Phase 2: Search Core

**Goal**: Users can run a query across all workspace folders and watch results stream in incrementally, filtered by globs and shaped by case/word/regex toggles, navigable by keyboard.
**Mode:** mvp
**Depends on**: Phase 1
**Requirements**: SRCH-01, SRCH-02, SRCH-03, SRCH-04, SRCH-05, SRCH-06, SRCH-07, SRCH-08, SRCH-09, UI-01
**Success Criteria** (what must be TRUE):

  1. User can enter a query, press Enter, and see matching results grouped by file appear incrementally while the UI stays responsive (spinner animates).
  2. User can toggle case-sensitive, whole-word, and regex modes and see results change accordingly.
  3. User can enter space-delimited include globs and exclude globs (file and folder names) and results respect them VS Code style.
  4. User sees live match and file counts, and a truncation banner appears on broad queries that exceed the result cap without OOM or freeze.
  5. User can navigate the results list entirely by keyboard and select a specific match.

**Plans**: 3 plans
**UI hint**: yes

Plans:
**Wave 1**

- [x] 02-01-PLAN.md — search engine: pure `rg --json` argv builder (flag/glob mapping), typed NDJSON decode (text+base64), epoch-streaming service via []string argv, byte→rune match highlight, new theme.Styles roles

**Wave 2** *(blocked on Wave 1)*

- [x] 02-02-PLAN.md — MVP slice: Enter→stream→virtualized grouped results, epoch/cancel + spinner, live counts, 2000 cap + truncation banner, keyboard nav/expand/select, Paths seam

**Wave 3** *(blocked on Wave 2)*

- [x] 02-03-PLAN.md — search controls: sub-focus FSM, case/word/regex toggle bar, space-delimited include/exclude glob fields, toggles/globs threaded into BuildArgs with re-run on change

### Phase 3: Preview Pane

**Goal**: Selecting a result shows a syntax-highlighted preview of the file, scrolled to and centered on the matched line with surrounding context.
**Mode:** mvp
**Depends on**: Phase 2
**Requirements**: PRV-01, PRV-02
**Success Criteria** (what must be TRUE):

  1. User can select a result and see the file rendered with syntax highlighting that follows the active theme.
  2. The preview centers on the matched line with surrounding context lines visible.
  3. The matched text is highlighted distinctly so it remains legible over any syntax color.
  4. Opening a large or minified file does not freeze the UI (highlighting is viewport-only and runs in a command).

**Plans**: 3 plans
**UI hint**: yes

Plans:
**Wave 1**

- [x] 03-00-PLAN.md — Wave 0 RED baseline: add chroma/v2 (legitimacy-gated), internal/preview contract stubs, failing tests for SC-1..SC-4 + edge cases

**Wave 2** *(blocked on Wave 1)*

- [x] 03-01-PLAN.md — First runnable slice: load via tea.Cmd (binary/large degrade), gutter + center-on-match scroll, selection->load seam (PRV-02 / SC-4)

**Wave 3** *(blocked on Wave 2)*

- [x] 03-02-PLAN.md — Theme-derived Chroma whole-file highlight + custom SGR-injecting match painter (keeps token fg under accent bg), dim/bright intensities (PRV-01 / SC-1 / SC-3)

### Phase 4: Workspace Persistence

**Goal**: Users can manage the folders searched and have their workspace (folders, globs, theme, history) autosave and restore across launches without an explicit save action.
**Mode:** mvp
**Depends on**: Phase 2
**Requirements**: WS-01, WS-02, WS-03, PERS-01, PERS-02, PERS-03
**Success Criteria** (what must be TRUE):

  1. User can add a folder to the workspace, remove a folder, and view the current list of folders.
  2. Workspace state autosaves after changes without the user invoking a save command.
  3. Saved state includes folders, include/exclude globs, active theme, and recent search/replace history.
  4. On relaunch the app restores the last-used workspace state, and a corrupt config file falls back to defaults instead of crashing.

**Plans**: 3 plans
**UI hint**: yes

Plans:
**Wave 1**

- [x] 04-01-PLAN.md — workspace persistence package: TOML schema + atomic Save + strict Load with .bak corrupt recovery + folder re-validation (Wave 0 RED tests)

**Wave 2** *(blocked on Wave 1)*

- [x] 04-02-PLAN.md — folders modal overlay (add/remove/list, tab-completion, validation, missing flags) + debounced/immediate save triggers + empty-folders short-circuit (no implicit CWD)

**Wave 3** *(blocked on Wave 2)*

- [x] 04-03-PLAN.md — restore-on-launch wiring: main.go workspace.Load → app.New(ws,dir,corrupt) seeding paths + searchbar restore + auto-run gate + corrupt notice

### Phase 5: Replace Engine

**Goal**: Users can safely find & replace within one file or across many — previewing a diff, toggling individual matches, confirming, applying atomically, and undoing the last batch — with zero silent data loss.
**Mode:** mvp
**Depends on**: Phase 3
**Requirements**: RPL-01, RPL-02, RPL-03, RPL-04, RPL-05, RPL-06, RPL-07
**Success Criteria** (what must be TRUE):

  1. User can run find & replace within a single file and across multiple files and see a diff preview of all pending replacements with match and file counts.
  2. User can toggle individual matches or whole files in or out of the replace batch before applying.
  3. No replacement is written until the user explicitly confirms, and the applied bytes match the preview exactly (preview==apply equivalence).
  4. Replacements are written atomically and preserve file encoding, line endings, and permissions; a file changed on disk since preview is detected and skipped with a warning (TOCTOU guard).
  5. User can undo the last applied replace batch and the original file contents (exact bytes) are restored.

**Plans**: 11 plans
**UI hint**: yes

Plans:
**Wave 1**

- [x] 05-01-PLAN.md — pure replace engine (DeriveEdits per-line + Expand, D-05 compile-gate, preview==apply edits, sha256 identity, typed contract) + DiffOld/DiffNew theme anchors; Wave-0 RED tests

**Wave 2** *(blocked on 05-01)*

- [x] 05-02-PLAN.md — first runnable slice: replace field under search bar (D-01), debounced epoch-guarded derive (D-02), inline [old][new] diff in results (D-07/D-08), preview reuse (D-10) — no disk writes

**Wave 3** *(blocked on 05-01, 05-02)*

- [x] 05-03-PLAN.md — apply engine: atomic write + EOL/perms preserve (RPL-07/D-14), sha256 TOCTOU skip (D-11), per-match/file exclude (RPL-04/D-09), mandatory Confirm Replace modal (RPL-05/D-03)

**Wave 4** *(blocked on 05-01, 05-03)*

- [ ] 05-04-PLAN.md — undo: in-memory snapshot before write (D-12), `u` atomic exact-bytes restore, single-level/session-scoped/clear-on-quit (RPL-06/D-13)

**Wave 5** *(folded-in checkpoint feedback, blocked on 05-02, 05-03)*

- [x] 05-05-PLAN.md — focus-based key routing (D-15, the stolen-`r` fix), always-visible replace row (D-01 final), native mouse click-focus + wheel scroll (D-16), single-line line-numbered results with 75% context window (D-17), + D-18/D-19 verification fixes

**Wave 6** *(folded-in verification feedback, blocked on 05-05)*

- [x] 05-06-PLAN.md — folders-modal list-vs-input delete focus (D-20), per-folder search-scope selector feeding BuildArgs (D-21)

**Wave 7** *(folded-in verification feedback, blocked on 05-03, 05-05)*

- [ ] 05-07-PLAN.md — replace diff persists across a search re-run via auto re-derive (D-22), Ctrl+R opens the Confirm Replace modal regardless of focus with an empty-replacement guard (D-23)

**Wave 8** *(folded-in verification feedback, blocked on 05-03, 05-04)*

- [ ] 05-08-PLAN.md — apply/undo view loop: clear the inline diff on a successful apply while keeping the undo batch armed (D-24), undo re-runs the search so the diff reappears (D-25)

**Wave 9** *(folded-in verification feedback, blocked on 05-07, 05-08)*

- [ ] 05-09-PLAN.md — Ctrl+R/Ctrl+Z matched before the focused textinput so the chord is never eaten as an edit (D-23 defect fix), live debounced search on query/glob/toggle change (D-27)

**Wave 10** *(folded-in verification feedback, blocked on 05-06, 05-08)*

- [ ] 05-10-PLAN.md — scope selector always exactly one persisted folder (D-21 amended), Ctrl+R sole replace-all trigger + results-Enter opens preview, apply re-points the query at the replaced text (D-24 final)

**Wave 11** *(folded-in verification feedback, blocked on 05-10)*

- [ ] 05-11-PLAN.md — quit-safe persistence: flush-on-quit + persist/restore the replace text and auto-run the search on launch (D-28), Ctrl+F add-folders via isCtrlChord + refreshed help bar (D-29)

### Phase 6: Inline Editing + Mouse Polish

**Goal**: Users can edit the focused file directly in the preview pane and save it safely, and can use the mouse to focus panes and scroll.
**Mode:** mvp
**Depends on**: Phase 5
**Requirements**: PRV-03, UI-02
**Success Criteria** (what must be TRUE):

  1. User can enter edit mode in the preview pane, modify the focused file, and save changes via an atomic write.
  2. After an inline edit, stale match/replace offsets are invalidated so a subsequent replace cannot corrupt the file.
  3. User can click a pane to focus it and scroll the results list and preview with the mouse wheel.
  4. Mouse focus and scroll work across the primary target terminals and the text-selection tradeoff is documented.

**Plans**: TBD
**UI hint**: yes

Plans:

- [ ] 06-01: Preview edit mode (Bubbles textarea) -> atomic write-back -> match cache invalidation
- [ ] 06-02: Bubble Tea v2 mouse handling — click-to-focus + scroll, cross-terminal verification

### Phase 7: Theming Extensions + Named Workspaces

**Goal**: Users can switch themes at runtime (built-in and custom), and create, name, and switch between multiple saved workspaces.
**Mode:** mvp
**Depends on**: Phase 4
**Requirements**: THM-02, THM-03, THM-04, WS-04, WS-05
**Success Criteria** (what must be TRUE):

  1. User can switch between multiple built-in themes at runtime and the whole UI restyles immediately (caches invalidated).
  2. User can drop a custom theme file (TOML/JSON) in the config directory and select it; a malformed theme falls back to default instead of crashing.
  3. User can create and name a new workspace and switch between saved workspaces, each restoring its own folders, globs, theme, and history.

**Plans**: TBD
**UI hint**: yes

Plans:

- [ ] 07-01: Runtime theme switching + theme picker dialog + additional built-in themes + cache invalidation
- [ ] 07-02: Custom theme file loader (TOML/JSON) with schema validation and safe fallback
- [ ] 07-03: Named workspace manager — create/name/switch dialog on the proven persistence layer

## Progress

**Execution Order:**
Phases execute in numeric order: 1 → 2 → 3 → 4 → 5 → 6 → 7

| Phase | Plans Complete | Status | Completed |
|-------|----------------|--------|-----------|
| 1. Foundation | 4/4 | Complete   | 2026-06-20 |
| 2. Search Core | 3/3 | Complete   | 2026-06-21 |
| 3. Preview Pane | 3/3 | Complete   | 2026-06-22 |
| 4. Workspace Persistence | 3/3 | Complete   | 2026-06-24 |
| 5. Replace Engine | 5/6 | In Progress|  |
| 6. Inline Editing + Mouse Polish | 0/2 | Not started | - |
| 7. Theming Extensions + Named Workspaces | 0/3 | Not started | - |
