# Phase 4: Workspace Persistence - Context

**Gathered:** 2026-06-22
**Status:** Ready for planning

<domain>
## Phase Boundary

Users can manage the folders searched and have their single, implicit workspace
autosave and restore across launches with **no explicit save action**. The
workspace stores the searched folders, the include/exclude globs, the active
theme, and the **last search state**, written to the XDG config dir as TOML and
restored on relaunch (with a safe fallback when the file is corrupt). Delivers
**WS-01** (add folder), **WS-02** (remove folder), **WS-03** (view folder list),
**PERS-01** (autosave, no save command), **PERS-02** (saved state = folders +
globs + theme + last search), **PERS-03** (restore last-used state on launch).

**In scope:**
- A keypress-invoked **modal overlay** to add / remove / view workspace folders.
- Text-input path entry **with tab-completion** for adding a folder; relative
  paths resolved to absolute on add; non-existent / non-directory paths rejected.
- Workspace TOML schema + debounced, atomic (`renameio/v2`) autosave to
  `config.ConfigDir()`; strict decode with corrupt-file fallback.
- **Last search state** persistence (query text + include/exclude globs +
  case/word/regex toggles) and restore-with-auto-run on launch.
- Restore-on-launch wiring: load workspace, feed folders into the search Paths
  seam, restore search bar fields, re-validate folders, auto-run the search.

**NOT in this phase (deferred or other phases):**
- **Multiple named workspaces / create-name-switch** — Phase 7 (WS-04, WS-05).
  This phase is the single implicit autosaved workspace the named-workspace
  manager will later build on.
- **Runtime theme switching** — Phase 7 (THM-02). The active theme is *saved*
  here (PERS-02) but is fixed to Miami-1984 until Phase 7 adds switching.
- **Replace history** — replace doesn't exist until Phase 5; the
  "search/replace history" wording of PERS-02 is narrowed (see D-09 / Deferred).
- **Real-time filesystem watching** (live folder/file sync) — deferred idea, a
  new capability (see Deferred Ideas), not workspace persistence.
- **Multi-entry search history / recall picker** — deferred idea (see D-09).

</domain>

<decisions>
## Implementation Decisions

### Folder Management UI (WS-01 / WS-02 / WS-03)
- **D-01:** Folders are managed in a **keypress-invoked modal overlay** (centered
  over the 3-pane layout, Esc to close), NOT a persistent left-column section and
  NOT by repurposing the results pane. This keeps the existing layout untouched
  and matches the dialog pattern Phase 5 (confirm) and Phase 7 (named-workspace)
  will reuse. The modal lists current folders and hosts add + remove.
- **D-02:** Adding a folder uses a **text input where the user types/pastes a
  path, WITH path tab-completion** (tab-completion is in scope this phase, not
  deferred). No filesystem directory-browser component this phase. Relative paths
  resolve to absolute on add.
- **D-03:** Add is **validated**: if the typed path does not exist or is not a
  directory, show an inline error in the modal and do **not** add it. (Tab-
  completion already steers toward real paths.) Note this validation is for the
  *add* action; the *restore* path uses a softer "flag missing" rule — see D-07.
- **D-04:** When the **folder list is empty** (first launch, or after removing all
  folders), searches run against **nothing** — the results pane shows an "Add a
  folder to search" prompt and queries no-op until a folder exists. This
  **changes the current default**: today `app.go` seeds `paths = ["."]` (CWD).
  Phase 4 replaces the implicit-CWD default with an empty workspace + prompt. CWD
  is no longer an implicit search root.

### Last Search Persistence (replaces the "search history" requirement scope)
- **D-05:** There is **NO multi-entry search history feature** (no ring buffer, no
  recall list, no history picker) in this version. What the user wants instead is
  **last-search persistence**: the most recent search state survives navigation
  and app close. Multi-entry history is deferred (D-09 / Deferred Ideas).
- **D-06:** The persisted "last search state" = **query text + include/exclude
  globs + case/word/regex toggles**. The search input is **never cleared** when
  focus moves into the folders modal, the preview, or (future) editing — the
  search stays put in-session. On relaunch the full last-search state is restored
  into the search bar.

### Restore on Launch (PERS-03 / SC-4)
- **D-07:** On launch, after restoring the last search, the app **auto-runs** the
  restored search so the user lands back in their results. (Only fires when there
  are folders AND a non-empty query; an empty/fresh workspace just shows the "add
  a folder" prompt — no rg process spawned.)
- **D-08:** Saved folders are **re-validated** (stat-check) at **two moments**:
  on launch, and each time the folders modal opens. Folders that no longer resolve
  to a directory are **flagged as "missing"** in the modal (greyed / warning),
  **not auto-pruned** — so a temporarily-unmounted drive isn't permanently lost.
  The user removes missing folders manually; search simply skips them. (True
  live/continuous watching is deferred — see Deferred Ideas.)
- **D-09:** A **corrupt / unparseable** workspace file falls back to a **default
  empty workspace** AND **notifies the user** (e.g. a status-line message), while
  **preserving the corrupt file** by renaming it to a `.bak` rather than
  overwriting it. This honors the project's "never destroy data silently"
  constraint and lets the user recover. It also formally narrows PERS-02 /
  Success-Criteria-#3's "recent search/replace history" to **"last search
  state"** — see Deferred Ideas for the deferred multi-entry history.

### Autosave Triggers (PERS-01)
- **D-10:** In-progress query/glob text is **saved as-typed, debounced** (short
  idle window, Claude's discretion — e.g. ~250ms), so an un-submitted, half-typed
  query survives a crash or quit. (Best fulfills D-06 "preserve the search even if
  the app closes.")
- **D-11:** **Discrete, deliberate actions write immediately** (atomic), NOT
  debounced: folder add/remove, case/word/regex toggle flips, and (future) theme
  change. Continuous typing (D-10) is the only debounced path. Both paths funnel
  through a **single atomic-write save function**. Rationale: a folder you add is
  guaranteed persisted even if you quit a split-second later.

### Claude's Discretion
- TOML workspace schema shape and field names (per CLAUDE.md `go-toml/v2`);
  forward-compatible enough that Phase 7's named-workspace manager can build on it.
- Exact debounce interval (D-10) and the atomic-write plumbing (`renameio/v2`),
  per CLAUDE.md.
- Tab-completion mechanics for the add-folder input (D-02) — completion source,
  cycling vs inline, etc.
- The single workspace's filename / location under `config.ConfigDir()`
  (CLAUDE.md suggests `workspaces/*.toml`); since this is the implicit single
  workspace, naming is Claude's discretion (e.g. a `default` workspace file).
- Modal styling, key bindings to open the folders modal and to remove a
  selected folder, "missing folder" visual treatment — all themed via the
  injected `Styles` (no raw colors — Phase 1 SC-5).
- How the active theme name is serialized (it's fixed to Miami-1984 this phase;
  Phase 7 makes it switchable).

</decisions>

<canonical_refs>
## Canonical References

**Downstream agents MUST read these before planning or implementing.**

### Project planning
- `.planning/ROADMAP.md` §"Phase 4: Workspace Persistence" — goal, the 4 success
  criteria, and the two plan stubs (04-01 workspace/config services: TOML schema,
  debounced atomic writes to XDG dir, schema validation + fallback; 04-02 folder
  management UI + restore-on-launch wiring). NOTE: stub 04-02's "query/replace
  history ring buffer" is superseded by D-05/D-09 — implement **last-search
  persistence**, not a ring buffer.
- `.planning/REQUIREMENTS.md` — **WS-01/02/03** (add/remove/view folders),
  **PERS-01** (autosave, no save command), **PERS-02** (saved state =
  folders+globs+theme+search state), **PERS-03** (restore on launch). PERS-02's
  "history" element is narrowed to last-search state per D-05/D-09.
- `.planning/PROJECT.md` §"Constraints" — "Multi-file replace must never destroy
  data silently" generalizes to the corrupt-config handling (D-09); §"Context" —
  workspaces auto-saved in the global config dir.

### Stack & implementation guidance
- `CLAUDE.md` (repo root) — authoritative persistence stack:
  `pelletier/go-toml/v2` for the workspace TOML (strict decode → clear errors /
  fallback), `google/renameio/v2` for atomic writes, `adrg/xdg` for the config
  dir, debounced autosave pattern, `tea.Cmd` I/O discipline. Read before
  implementing the config service. See §"Config dir & persistence" and §"What NOT
  to Use" (no `ioutil.WriteFile`, no `BurntSushi/toml`).

### Existing code this phase extends
- `internal/config/paths.go` — `config.ConfigDir()` is the **path-only** XDG seam
  Phase 1 left for Phase 4 to fill (its own doc-comment says so). Workspace
  read/write builds here.
- `internal/app/app.go` — `paths []string` search-roots seam (currently defaults
  to `["."]`, `app.go:68`/`98-99`; D-04 replaces the CWD default with the
  workspace folder list). `New(s, paths)` constructor (`app.go:89`). Search bar
  state is read for argv at `app.go:412-414` (`Includes()` / `Excludes()` /
  `m.paths`). Restore wiring feeds the workspace into these.
- `main.go:33-41` — the launch wiring that resolves `config.ConfigDir()`, builds
  Styles, and seeds the Paths seam (today CWD; comment explicitly says "Phase 4
  populates the list from the workspace folders"). Workspace load happens here.
- `internal/panes/searchbar.go` — owns `Query()`, `Includes()`, `Excludes()`, the
  sub-focus FSM, and the case/word/regex toggles; this is the last-search state to
  persist (D-06) and restore.
- `internal/search/args.go` — `Options.Paths` (`args.go:30`,`65`) consumes the
  workspace folders as search roots; empty folders → no paths → no search (D-04).
- `internal/theme/theme.go` / `styles.go` — `Miami1984()` is the active theme to
  serialize (fixed this phase); modal/missing-folder styling added via the
  injected `Styles` (no raw colors).

No external ADRs or design specs exist — requirements and UX are fully captured
in the decisions above.

</canonical_refs>

<code_context>
## Existing Code Insights

### Reusable Assets
- **`config.ConfigDir()`** (`internal/config/paths.go`) — the XDG-correct base
  path, deliberately built path-only in Phase 1 for this phase to read/write under.
- **`app.go` Paths seam** — `paths []string` already threads folders into the rg
  argv builder; Phase 4 sources it from the workspace instead of CWD (D-04). The
  whole search pipeline already consumes a folder list, so wiring is a swap of the
  source, not a new path.
- **Search bar state accessors** (`searchbar.Query/Includes/Excludes` + toggles) —
  already the single source of search state; this *is* the last-search state to
  save/restore (D-06).
- **Dialog/overlay precedent** — none exists yet, but the folders modal (D-01) is
  the **first** dialog; build it as the reusable overlay pattern Phase 5 (confirm)
  and Phase 7 (named-workspace) will follow.

### Established Patterns
- **`tea.Cmd` I/O discipline** (Phases 2-3) — workspace file reads/writes and the
  debounced save must run in a `tea.Cmd`, never in `Update`, to keep the UI
  responsive.
- **Debounce / epoch guard** (Phase 2 search streaming) — the autosave debounce
  (D-10) can mirror the existing keystroke-debounce approach used to re-run search.
- **No raw colors in panes** (Phase 1 SC-5) — folders modal + missing-folder flag
  styled via injected `Styles` only.
- **Atomic, never-destroy-silently** (project constraint) — `renameio/v2` for the
  save (D-11) and `.bak` preservation on corrupt load (D-09).

### Integration Points
- **Launch wiring** (`main.go`) — load workspace → resolve folders → seed Paths →
  restore search bar → auto-run (D-07). The `config.ConfigDir()` resolution is
  already here.
- **Folder-change → save seam** — folder add/remove (in the new modal) updates the
  workspace and triggers an immediate atomic save (D-11) and re-seeds `m.paths`.
- **Search-state → save seam** — query/glob/toggle edits in `searchbar` trigger a
  debounced (typing) or immediate (toggles) save (D-10/D-11).
- **Empty-folders branch** — `args.BuildArgs` with no `Paths` must short-circuit to
  the "add a folder" prompt rather than invoking rg over an implicit root (D-04).

</code_context>

<specifics>
## Specific Ideas

- The user's core want for "history" is narrow and concrete: **"make sure the
  search is preserved in the search input when navigating away (folders / files /
  editing) or if the app closes — on relaunch it loads (and runs) the last
  search."** That is last-search persistence + auto-run (D-05/D-06/D-07), NOT a
  history feature.
- The user is open to a multi-entry history "if it proves useful enough" — left
  deferred deliberately, not rejected.
- The user asked whether the folder list could "update in real time with the
  filesystem" (deleted folders vanish from the menu, etc.). Within this phase that
  becomes **on-demand re-validation with a missing flag** (D-08); continuous live
  watching is captured as a deferred idea.
- Corrupt-config handling should keep the bad file (`.bak`) and tell the user —
  the user explicitly chose "notify + preserve" over silent fallback (D-09).

</specifics>

<deferred>
## Deferred Ideas

- **Real-time filesystem watching** — live sync so a folder deleted/moved on disk
  immediately updates the folder menu (and files updating live in results/preview).
  A genuinely new capability: needs an fsnotify-style watcher, recursive watches,
  debouncing, and it bleeds into the results/preview panes — its own phase, not
  workspace persistence. Captured, not pursued. (This phase ships on-demand
  re-validation per D-08 instead.)
- **Multi-entry search history + recall UI** — a ring buffer of recent queries
  with a picker modal (and/or shell-style ↑/↓ recall). Discussed and intentionally
  cut from this version (D-05); the user may want it later "if useful enough."
  When built, it supersedes the narrowed "last search state" scope.
- **Built-in directory browser for add-folder** — a navigable filesystem picker as
  an alternative/complement to typed-path-with-tab-completion (D-02). Not pursued;
  tab-completion covers the immediate need.
- **Auto-prune missing folders** — automatically removing folders that fail
  re-validation. Rejected for D-08 (would lose temporarily-unmounted drives);
  could return as an opt-in "clean up missing folders" action.

(Multiple **named** workspaces — WS-04/WS-05 — are not "deferred ideas"; they are
explicitly **Phase 7**, built on this phase's single-workspace persistence layer.)

</deferred>

---

*Phase: 4-workspace-persistence*
*Context gathered: 2026-06-22*
