# Phase 5: Replace Engine - Context

**Gathered:** 2026-06-25
**Status:** Ready for planning

<domain>
## Phase Boundary

Safe multi-file find & replace, entirely driven from the existing search results.
The user types a replacement (a new field under the search bar), sees a live,
debounced diff rendered **inline in the results list** (VS Code style), toggles
individual matches or whole files in/out of the batch, triggers a single
replace-all action that **must be confirmed**, and the engine writes the selected
replacements atomically while preserving encoding and line endings. The original
bytes are snapshotted before the write so the **last batch can be undone**. The
apply path is conflict-aware (TOCTOU) and never overwrites a file that changed on
disk since the search. Delivers **RPL-01** (single-file replace), **RPL-02**
(multi-file replace), **RPL-03** (diff preview of all pending replacements),
**RPL-04** (toggle individual matches/files), **RPL-05** (mandatory confirm),
**RPL-06** (undo last applied batch), **RPL-07** (atomic write + encoding/EOL
preservation).

**In scope:**
- A **replace input field under the search bar** (VS Code style), toggled open
  with a key; extends the existing `searchbar` pane.
- **Live, debounced diff** recompute as the replacement is typed (~250ms, mirrors
  the existing search/save debounce).
- **Inline per-line diff in the results list**: full line with unchanged code in a
  muted/dimmed color, the matched span rendered as found-text immediately followed
  by replacement-text with **no separating space** (highlight colors — old=red,
  new=green — distinguish them). Files are **collapsible** (show/hide their lines),
  **expanded by default**.
- **Match- and file-level exclude** from the batch, a separate affordance from
  collapse/expand; excluded lines stay visible but struck/dimmed.
- **Regex capture-group substitution** (`$1`, `${name}`) when the regex toggle is
  on; literal replacement otherwise.
- A single **replace-all key → mandatory confirm dialog** (reusing the Phase 4
  modal pattern) before any write.
- **Atomic write** per file (`renameio/v2`), preserving each file's encoding and
  line endings; **in-memory snapshot undo** of the last batch.
- **TOCTOU guard**: detect files changed since search, skip them, apply the rest,
  report what was skipped.
- The right-hand **preview pane shows the selected file in context** with the
  replacement highlighted (reuses Phase 3 preview).

**NOT in this phase (deferred or other phases):**
- **Preserve-case replace** (match the case pattern of each occurrence) — **RPL-08**,
  explicitly v2.
- **Durable on-disk undo journal** that survives app restarts — **RPL-09**,
  explicitly v2. This phase's undo is in-memory and session-scoped (lost on quit).
- **Inline editing** of the previewed file — Phase 6 (PRV-03).
- **Mouse** click/scroll — Phase 6 (UI-02).
- **Multi-level undo / redo** — only the single last batch is undoable (RPL-06).

</domain>

<decisions>
## Implementation Decisions

### Replace Input & Trigger (RPL-01 / RPL-02 / RPL-05)
- **D-01:** The replacement string lives in a **replace input field rendered under
  the existing search bar** (VS Code style). It extends the
  `internal/panes/searchbar.go` pane rather than introducing a separate prompt.
  Rationale: the tool is explicitly modeled on VS Code's search panel, and the
  searchbar pane already owns query/glob/toggle state.
  **AMENDED (checkpoint feedback, 2026-06-25):** the replace row is a **collapsible
  row revealed by clicking it, pressing Tab, or `Ctrl+H`** — NOT a bare `r`
  keypress. The original bare-`r` toggle collided with typing the letter `r` into
  the focused search field. Superseded by the focus-routing model in D-15.
  **AMENDED AGAIN (verification feedback, 2026-06-26):** the replace row is **always
  visible** — there is **NO toggle** at all (no `Ctrl+H`, no Tab-reveal, no
  click-to-reveal open/close). It renders permanently directly under the search
  query and is always part of the sub-focus cycle (search → replace → include →
  exclude → toggles). An empty replace field shows plain search results per D-18.
  Removes the `replaceOpen` state and the skip-when-closed FSM logic.
- **D-02:** The **diff preview recomputes live as the user types** the replacement,
  **debounced** (~250ms — Claude's discretion, mirror the existing keystroke/search
  and autosave debounce). No explicit "preview" keypress required.
- **D-03:** A single **replace-all key** gathers all currently-toggled-in matches
  and opens the **mandatory confirm dialog** (RPL-05) before any write. One clear
  commit point — not per-file apply. The confirm dialog reuses the Phase 4 modal
  overlay pattern (see canonical refs).

### Regex & Replacement Semantics (RPL-01 / RPL-07)
- **D-04:** When the **regex toggle is on**, the replacement supports
  **capture-group substitution** (`$1`, `${name}`). When regex is off, the
  replacement is a **literal string** (a literal `$` stays a `$`). Capture-group
  refs are a core VS Code replace capability and high-value for refactors.
- **D-05:** ripgrep (Rust regex) accepts patterns Go's RE2 cannot compile (e.g.
  lookahead, backreferences). When the search pattern uses such a feature,
  **replace is blocked with a clear message** ("this pattern isn't supported for
  replace") while **search still works**. Never silently produce a match set that
  differs from what was previewed. Honors "never destroy data silently."
- **D-06:** Match spans **and** the expanded replacement are **computed once in Go
  against the file bytes**, and that **same computed result is used for both the
  diff preview and the on-disk write** — guaranteeing **preview == apply** (the
  core safety property). The D-05 engine-mismatch guard keeps the Go-recomputed
  match set consistent with what search found. Do NOT mix ripgrep-reported offsets
  with Go-expanded replacements.

### Diff Rendering & Match Toggle (RPL-03 / RPL-04)
- **D-07:** The diff lives **inline in the results list**, not in a separate diff
  surface. Under each file, every matching line is shown: the **full line with
  unchanged code in a muted/dimmed color**, and the matched span rendered as
  **found-text immediately followed by replacement-text with NO space between
  them**; the highlight colors (old=red, new=green, themed) distinguish them.
- **D-08:** Each file group is **collapsible** (show/hide its per-line diffs);
  files are **expanded by default** so the full impact is visible at once.
- **D-09:** **Exclude is a separate affordance from collapse.** The user can
  exclude an **individual match** or a **whole file** (all its matches) from the
  batch; collapse/expand is purely visual. Excluded lines remain **visible but
  struck/dimmed**. Default state: **all matches included (opt-out)** — you searched
  for them, toggle out the exceptions.
- **D-10:** During replace mode the **right-hand preview pane shows the selected
  file in context**, centered on the match with the replacement highlighted
  (reuses the Phase 3 preview/viewport + center-on-match). The results list gives
  the inline summary; the pane gives the full-file picture.

### Apply Safety & Undo (RPL-05 / RPL-06 / RPL-07)
- **D-11:** **TOCTOU guard** — capture each file's identity (content hash and/or
  mtime+size) at search/match time; at apply time, re-check. If a file **changed
  on disk** since the search, **skip only that file** (never overwrite unexpected
  content), apply the rest, and **clearly report which files were skipped**.
  Non-destructive per the project constraint.
- **D-12:** **Undo store = in-memory snapshot.** Before the batch writes, snapshot
  each target file's **original bytes** in memory (map `path → original bytes`);
  undo restores them via the same atomic write path. Session-scoped — lost on quit,
  which is acceptable because the durable cross-restart journal is **RPL-09 (v2)**.
- **D-13:** **Undo window** — single level (the last applied batch, RPL-06). It
  stays available through navigation and new searches, is **replaced when the next
  batch is applied**, and is cleared on quit.
- **D-14:** **Binary / non-UTF8 files** in the match set are **skipped with a
  notice** and excluded from the batch automatically (avoids corruption). For the
  text files that ARE replaced, **encoding and line endings are preserved**
  (RPL-07): detect per-file EOL (LF/CRLF) and encoding and round-trip them.

### Input Routing, Mouse & Results Rendering (folded in via checkpoint feedback 2026-06-25)
> Added after the 05-03 human-verify checkpoint surfaced a keybinding collision and
> UX gaps. User decision: fold into Phase 5 now (not a follow-up phase). Locked via
> AskUserQuestion: "Focus-based + click/Tab" input model.
- **D-15:** **Focus-based input routing.** A focused text input (search query OR
  replace field) **captures all printable keys** — typing `r`, `x`, `u`, `[`, `]`
  inserts those characters and NEVER triggers an action hotkey. Bare-letter action
  hotkeys (`x`/`X` exclude, `u` undo, collapse, `[`/`]` widen context) fire **only
  when a non-input pane (results/preview) holds focus**. Focus moves via **Tab**
  (cycle) or **mouse click**. This fixes the bare-`r` collision (D-01) and is the
  governing routing rule for every single-key binding in the phase.
- **D-16:** **Mouse support.** **Clicking a pane focuses it** (search bar, results,
  preview); clicking the (always-visible, per amended D-01) replace row focuses it.
  **BOTH the results pane AND the preview pane scroll with the mouse wheel** (AMENDED
  2026-06-26 — preview wheel scroll added) in addition to arrow keys. Uses Bubble Tea
  v2 native mouse events (per CLAUDE.md; bubblezone only if native hit-testing is
  insufficient).
  **AMENDED (verification feedback 2026-06-28):** **clicking a row in the results pane
  SELECTS that row** — it moves the results cursor to the clicked file-group/match line
  (mapping the click's Y within the pane to the visible-row index + scroll offset),
  in addition to focusing the results pane. Selecting a match row drives the preview
  (the existing selectAndLoad seam) just as keyboard navigation does. Fixed in plan **05-13**.
- **D-17:** **Single-line results rows.** Each result/diff row renders on **one
  line**: a **line number**, then the context, with **overflow truncated by an
  ellipsis (…) — no wrapping**. This applies to both plain search rows and the
  inline `[old][new]` replace-diff rows (D-07), which must compose with the
  single-line+ellipsis treatment rather than wrapping.
  **AMENDED (verification feedback, 2026-06-25):** the context width is **fixed at
  75% of the results pane width** (i.e. **25% narrower than the pane** — the user's
  intended "25%" meant 25% *less than* pane width, not 25% *of* it) — it is **NOT
  user-adjustable**. The match-centered
  window still keeps the matched span visible. `[` / `]` are **NOT** bound to context
  width; they **revert to pane-split resize** (the original Phase 2 binding) — undo
  the temporary `shift+left`/`shift+right` rebind from plan 05-05. (Safe per D-15:
  `[`/`]` are split-resize hotkeys that only fire when a non-input pane is focused.)
- **D-18 (verification feedback, 2026-06-25):** **Empty replacement shows plain
  search results.** When the replace row is open but the replacement field is
  **empty**, the results list shows the **existing search matches as normal rows**
  (no diff) — an empty replacement is NOT treated as "replace with empty string /
  delete the match." The inline `[old][new]` diff appears only once a non-empty
  replacement is typed. Opening replace over an existing query must therefore render
  the current matches immediately.
- **D-19 (verification feedback, 2026-06-25):** **File path/name header rows get a
  lighter themed background** to separate file groups from their per-line rows.
  Derived from the active theme (no raw hex, SC-5).

### Folders Modal & Per-Folder Search (folded in via verification feedback 2026-06-26)
> User decision (AskUserQuestion): "Fold both into Phase 5 now." Two items surfaced
> while testing — a folders-modal focus bug and a new per-folder search-scope feature.
- **D-20:** **Folders-modal focus model (delete-key collision fix).** The Phase 4
  folders modal (`internal/panes/foldersmodal.go`) currently keeps the path text
  input focused, so the **`d` delete hotkey types `d` into the input** instead of
  deleting the selected folder — the same focus-routing bug class as the bare-`r`
  issue (D-15). Fix: give the modal a **list-vs-input focus distinction**. While the
  **folder LIST** holds focus, `d` (and/or `delete`/`x`) **removes the selected
  folder**; while the **path input** holds focus, those keys type literally. **Tab**
  (and arrows for list nav) move focus between the input and the list. Applies the
  D-15 rule inside the modal.
  **REDESIGNED (verification feedback 2026-06-28):** the folders modal becomes a single
  **selectable list**: one row per workspace folder PLUS a final **"+ add new folder"**
  line item. Arrows/Tab move the selection through the rows (including the add row); the
  add row activates the path text input to add a folder. On a folder row, **`del`
  removes it AFTER a confirmation prompt** (Y/N or a small confirm — overrides Phase 4
  D-11's "no confirmation" for this modal, since deletes are now explicit). Mouse:
  clicking a row selects it. Re-planned in plan **05-13**. (This supersedes the
  separate always-focused add input from the prior D-20 fix.)
  **AMENDED (verification feedback 2026-06-28):** inside the folders modal, **`Tab`
  is NOT used for list navigation** — the **arrow keys** move the selection through
  the rows. On the "+ add new folder" row, **`Tab` accepts the directory autocomplete
  suggestion** (the textinput's built-in completion), so it must reach the add input,
  not move the selection. Remove Tab from the modal's row-cycling. Fixed in plan **05-13**.
- **D-21:** **Per-project-folder search scope.** Add a **folder selector in the
  search pane** so the user can **search one workspace folder at a time** (isolating
  searches per project folder) — with an **"All folders"** option to keep the
  current multi-folder behavior. The selection **scopes the ripgrep search path(s)**
  (`search.BuildArgs`/the search invocation) to just the chosen folder. The selector
  is a sub-focusable control in the searchbar pane and obeys the D-15 focus rule
  (it only reacts to its selection keys when focused, never while a text field is
  focused). Default scope is **All folders** (no behavior change until the user picks
  one). Planned as plan **05-06**.
  **AMENDED (verification feedback 2026-06-26):** the **"All folders" option is
  REMOVED** — the scope is **always exactly ONE workspace folder**. The selector
  **remembers the last-selected folder** and **persists it** (workspace config) so it
  is restored on reopen. Default on first use = the first workspace folder. Cycling
  moves only among the actual folders (no "All"). Re-planned in plan **05-10**.

### Replace Trigger & Diff Persistence (folded in via verification feedback 2026-06-26)
> Surfaced during undo verification. The replace diff was being wiped by a search
> re-run, and there was no clear find-&-replace trigger from the search pane.
- **D-22:** **The inline replace diff persists across a search re-run.** Pressing
  Enter in the search field re-runs the search; while the **replace field has text**,
  the results must **re-derive and keep showing the `[old][new]` diff** once the new
  results arrive — NOT reset to plain highlighted matches. (An empty replace field
  still shows plain results per D-18.) Implementation: after a search completes, if
  `Replacement() != ""`, re-trigger the derive so the diff re-renders.
- **D-23:** **`Ctrl+R` triggers find & replace** (opens the Confirm Replace modal,
  RPL-05/D-03) and works **regardless of focus** (a Ctrl-combo is safe even while a
  text field is focused, per D-15). Chosen over `Ctrl+Enter` because most terminals
  cannot distinguish `Ctrl+Enter` from `Enter`. **Enter in the search field still
  just runs the search** (unchanged). Planned as plan **05-07**.
  **AMENDED (verification feedback 2026-06-26):** `Ctrl+R` is now the SOLE replace-all
  trigger. The results-pane **Enter** no longer opens the confirm modal — instead
  **Enter on a results row opens that file in the preview pane** (select-to-preview).
  This removes the confusing "Enter in the results triggers replace" behavior.
  **DEFECT FIX (verification feedback 2026-06-26):** the focus-independent Ctrl-combos
  (`Ctrl+R` replace, `Ctrl+Z` undo) MUST be matched in the app key router **BEFORE**
  the keystroke is forwarded to the focused text input — otherwise the searchbar
  textinput consumes `Ctrl+R` as an edit (observed: it deleted/edited the query
  instead of opening the confirm modal). Fixed in plan **05-09**.

### Apply/Undo View Loop (folded in via verification feedback 2026-06-26)
> Make the apply → inspect → undo loop intuitive. Planned as plan **05-08**.
- **D-24:** **After a successful apply, the search is re-pointed at the replaced
  text for verification.** On a successful apply: set the **query field ← the applied
  replacement text**, set the **replace field ← empty**, and **re-run the search**. The
  results then show the NEW (replaced) text in context as plain matches — letting the
  user immediately confirm where the replacements landed. (SUPERSEDED HISTORY: this was
  briefly "clear diff → plain rows," then "collapse to affected file paths"; the
  query-swap + re-run is the final 2026-06-26 behavior — re-planned in plan **05-10**,
  which removes the `stateApplied` file-paths-only view.) The undo batch stays armed
  (D-25/D-26).
- **D-25:** **Undo re-triggers the search** so the diff lines reappear. After undo
  restores the original bytes, re-running the search re-finds the matches and the
  D-22 re-derive renders the `[old][new]` diff again — the user is back to the
  pre-apply "pending replace" view. **AMENDED (2026-06-26):** because D-24 now swaps
  the query to the replacement text and clears the replace field on apply, **undo must
  also restore the PRE-APPLY query and replacement fields** (query ← the original
  search term, replace ← the replacement) before re-running — otherwise the re-run
  would search for the new text against reverted bytes and find nothing. So the apply
  handler snapshots the pre-apply query+replacement alongside the byte snapshot, and
  undo restores all three (bytes + query + replacement) then re-runs.
- **D-26:** **`Ctrl+Z` undoes the last replace, focus-independent (any pane).**
  Chosen (revised 2026-06-26) over Ctrl+U for cross-app muscle-memory — `Ctrl+Z` is
  the universal undo for non-terminal users. It is safe HERE because Bubble Tea runs
  the terminal in raw mode (ISIG off), so `Ctrl+Z` is delivered as a key event, not a
  SIGTSTP signal — the app must bind it to undo and **never return `tea.Suspend`**, so
  it does NOT background the process. A Ctrl-combo is safe even while a text field is
  focused (D-15). **AMENDED (verification feedback 2026-06-26):** `Ctrl+Z` is the
  **SOLE** undo key — the bare **`u`** binding is **REMOVED** (it was redundant and ate
  a literal `u` only when results-focused). Update the help bar to drop the `u undo`
  hint and show only `ctrl+z undo`. Re-planned in plan **05-12**.

### Replace Preview & Focus Model (folded in via verification feedback 2026-06-26)
> Planned as plan **05-12**.
- **D-30:** **The preview pane shows the REPLACED text while a replacement is active.**
  Extends D-10: when the replace field is non-empty and a derive exists, the right
  preview pane renders the selected file **with the replacement applied in-memory**
  (the would-be result, NOT the original bytes), and the **replaced spans are
  highlighted like a found-pattern match** (reuse the match-highlight style). This lets
  the user preview exactly what each file becomes before applying. When the replace
  field is empty, the preview shows the original file with the normal match highlight
  (current D-10 behavior). The preview is derived in-memory only — nothing is written.
- **D-31:** **Two-axis keyboard focus.** **`Tab` (and `Shift`-less) cycles FORWARD
  through the SEARCH INPUTS** (the searchbar sub-focus: query → replace → include →
  exclude → toggles/scope) — it no longer changes pane focus. **`Shift+Tab` cycles
  focus between the three PANES** (search bar → results → preview → search bar).
  (`Alt+Tab` was rejected — the desktop environment intercepts it.) Both `Tab` and
  `Shift+Tab` MUST appear in the bottom help bar (`tab fields · shift+tab panes`).

### Live Search (folded in via verification feedback 2026-06-26)
> Planned as plan **05-09** (with the D-23 Ctrl+R routing fix).
- **D-27:** **Live debounced search.** Typing in the **query field** (and changing the
  **include/exclude** globs or the **case/word/regex** toggles) **auto-runs the search
  after a ~250ms debounce** — the user no longer has to press Enter. **Enter still
  forces an immediate search.** Reuses the existing search epoch/streaming + stale-drop
  infrastructure (mirror the replace `scheduleDerive` debounce); each new debounced run
  cancels the in-flight one. With a non-empty replace field the diff re-derives over the
  new results via D-22 (`reDeriveAfterRun`). Empty query → clears results (no run).

### Quit Persistence & Hotkey Cleanup (folded in via verification feedback 2026-06-26)
> Planned as plan **05-11**.
- **D-28:** **Quit-safe persistence + restore-and-auto-run.** **AMENDED (verification
  feedback 2026-06-29):** quit is **`Ctrl+C` ONLY** — the bare **`q` quit binding is
  REMOVED** (so `q` types literally in inputs and is free elsewhere), and the help bar
  shows **`ctrl+c quit`** (not `q quit`). On **quit (`Ctrl+C`)** the app
  **flushes a final synchronous save** of the persisted workspace state
  so nothing is lost to the ~250ms autosave debounce. Persisted set: **folder scope
  (D-21), query, and the replace-field text.** On **launch**, these are restored AND
  the app **auto-runs the search** so results repopulate — and, when the restored
  replace text is non-empty, the `[old][new]` diff re-derives (D-22). Results and the
  undo store are NOT persisted (results regenerate via the auto-run; undo snapshots
  stay in-memory/session per D-12/D-13). This extends the replace FIELD text to persist
  (the earlier RESEARCH A4 "don't persist replacement" applied to the undo/history, not
  this restore-context convenience).
- **D-29:** **Add-folders opens via `Ctrl+F`** (focus-independent, matched via the
  `isCtrlChord` helper so terminals that put the base letter in the event `Text` still
  route it — same fix as D-23's Ctrl+R/Ctrl+Z) **instead of the bare `f`**. AND the
  **bottom help bar is brought fully up to date** to reflect the final keymap:
  `Ctrl+F` add folders, `Ctrl+R` replace all, `Ctrl+Z` undo, Enter = run search (query)
  / open preview (results), `[`/`]` resize split, `space` cycle scope/toggles, Tab
  focus, etc. Remove stale/ambiguous hints (e.g. the old `f`, the "enter search" hint
  that no longer covers results-Enter=preview).

### Case-Sensitivity & Open-in-System-App (folded in via verification feedback 2026-06-28)
> Planned as plan **05-13**.
- **D-32:** **Replace forces case-sensitive matching; search-only may be
  case-insensitive.** When the **replace field is EMPTY** (search-only) the case toggle
  is free — default **case-insensitive** (`-i`), user may toggle to sensitive. The
  moment a **non-empty replacement** is typed, matching is **forced case-sensitive**
  (`-s`) so the replace targets exact case and never does a lossy case-folding replace.
  The UI reflects this: while replacing, the case toggle shows as **locked / auto
  case-sensitive** (and reverts to user control when the replacement is cleared).
  Implementation: `BuildArgs`/the search invocation forces `-s` when `Replacement() !=
  ""`, regardless of the toggle; re-run the search on the empty↔non-empty replace
  transition so the match set reflects the case mode.
- **D-33:** **`Ctrl+O` opens the selected file in the default system app.** Opens the
  currently-selected results row's file via the OS opener (`xdg-open` on Linux, `open`
  on macOS, `start` on Windows) as a detached process — focus-independent (Ctrl-combo,
  isCtrlChord-robust per D-23). It does not block the TUI and never modifies the file.
  Add `ctrl+o open` to the help bar.

### Claude's Discretion (folded-in scope)
- Exact Tab focus-cycle order and the focused-pane visual indicator (themed border/
  accent, no raw hex — SC-5).
- Default context-window width and the `[`/`]` step size (D-17).
- Whether mouse-wheel scroll step is 1 or 3 lines (D-16).
- How the single-line ellipsis interacts with the matched-span highlight when the
  match itself is beyond the truncation point (keep the match visible — prefer
  centering the window on the match).

### Claude's Discretion
- Exact debounce interval for live diff (D-02) and the atomic-write plumbing
  (`renameio/v2`), per CLAUDE.md.
- Keybindings: open/close the replace field, the replace-all trigger, exclude
  match/file, collapse/expand file — all themed via injected `Styles` (no raw
  colors, Phase 1 SC-5).
- Exact theme roles for the old (red-ish) / new (green-ish) highlight colors and
  the muted-context color — derived from the active Miami-1984 theme, must follow
  the theme (never hardcoded).
- TOCTOU identity mechanism (content hash vs mtime+size vs both) (D-11).
- Confirm-dialog content/wording (summary of N replacements across M files, skipped
  files, etc.) — reuse the Phase 4 modal overlay.
- Status/notice surface for skipped files (TOCTOU, binary) — reuse the existing
  `statusMsg`/status-line surface from Phase 4.
- How the diff is computed structurally (`aymanbagabas/go-udiff` is available per
  CLAUDE.md; the inline per-line render — D-07 — may not need full unified-diff
  output since match spans are already known from D-06; planner/researcher decide
  whether go-udiff is used for the render or only the match-span splice is needed).

</decisions>

<canonical_refs>
## Canonical References

**Downstream agents MUST read these before planning or implementing.**

### Project planning
- `.planning/ROADMAP.md` §"Phase 5: Replace Engine" — goal: "Safe multi-file find &
  replace: diff preview, per-match toggle, confirm, atomic write, snapshot undo,
  TOCTOU guard."
- `.planning/REQUIREMENTS.md` §"Replace" — **RPL-01** (single-file replace),
  **RPL-02** (multi-file), **RPL-03** (diff preview of all pending), **RPL-04**
  (toggle matches/files), **RPL-05** (mandatory confirm), **RPL-06** (undo last
  batch), **RPL-07** (atomic + encoding/EOL preserved). Deferred: **RPL-08**
  (preserve-case, v2), **RPL-09** (durable on-disk undo journal, v2).
- `.planning/PROJECT.md` §"Constraints" — "Multi-file replace must never destroy
  data silently — preview, confirm, and undo are mandatory, not optional." This is
  the governing constraint for D-05/D-06/D-11/D-12/D-14.

### Stack & implementation guidance
- `CLAUDE.md` (repo root) — authoritative replace stack and pitfalls:
  - §"Find & replace (preview + confirm + undo)" — get matches via `rg --json`,
    compute the replacement per-file **in memory**, render the diff, write via
    `renameio/v2` (atomic), snapshot original bytes before the batch for undo,
    restore on undo. One batch of undo per spec.
  - §"Diff = `aymanbagabas/go-udiff`" — maintained gopls Myers diff; render the
    diff with Lip Gloss (green add / red remove).
  - §"Undo = your own backup-snapshot strategy" — `path → original bytes` map (D-12)
    or temp backups; `google/renameio/v2` for atomic writes.
  - §"What NOT to Use" — no `ioutil.WriteFile`/direct overwrite (atomicity), no
    `sergi/go-diff` for unified diffs, parse `rg --json` not text output.
  - §"Invoking and streaming ripgrep" — `submatches` byte offsets are how matches
    are located (relevant to the D-06 Go recompute consistency check).

### Existing code this phase extends
- `internal/panes/searchbar.go` — owns `Query()`, `Includes()`, `Excludes()`, the
  case/word/regex toggles, and the sub-focus FSM. D-01's replace field is added
  here; D-04/D-05 read the regex toggle.
- `internal/panes/results.go` — the grouped-by-file results list. D-07/D-08/D-09's
  inline diff render, collapse/expand, and match/file exclude live here.
- `internal/search/args.go` + the `rg --json` stream — the match source. `submatches`
  offsets feed the D-06 Go recompute/consistency check; the existing match set is
  what the diff/replace operates on.
- `internal/preview/` + the Phase 3 preview pane — `selectAndLoad` open seam,
  viewport, center-on-match, themed match highlighting. D-10 reuses these to show
  the selected file with the replacement in context. See
  `.planning/phases/03-preview-pane/03-CONTEXT.md` (D-03/D-04 match highlighting,
  D-08 binary→plaintext fallback — relevant to D-14).
- `internal/app/app.go` — root model: focus FSM, the modal-overlay capture pattern
  (`modalOpen`/`handleModalKey`), debounced save (`tea.Tick`), `statusMsg` surface.
  The replace-mode state, the replace-all → confirm dialog (D-03), the apply
  `tea.Cmd`, and the undo command are wired here. The Phase 4 **folders modal is
  the reusable dialog precedent** the confirm dialog (RPL-05) reuses (see
  `.planning/phases/04-workspace-persistence/04-CONTEXT.md` D-01).
- `internal/theme/theme.go` / `styles.go` — `Miami1984()` + injected `Styles`; the
  old/new/muted diff colors and excluded-line styling are added as themed roles
  here (no raw colors — Phase 1 SC-5).

No external ADRs or design specs exist — requirements and UX are fully captured in
the decisions above and the canonical refs.

</canonical_refs>

<code_context>
## Existing Code Insights

### Reusable Assets
- **`searchbar` pane** — already owns the query/glob/toggle state and a sub-focus
  FSM; the replace field (D-01) and regex-mode read (D-04) extend it rather than
  add a parallel input owner.
- **`results` pane (grouped-by-file)** — the existing grouped list is exactly the
  surface the inline diff (D-07), collapse (D-08), and exclude (D-09) attach to.
- **Phase 3 preview pane** — `selectAndLoad`, viewport, center-on-match, themed
  match highlight; D-10 shows the selected file with the replacement in context
  through the same seam.
- **Phase 4 folders modal** — the deliberately-reusable centered-overlay dialog
  pattern (`modalOpen`/`handleModalKey`, `lipgloss.Place`); the RPL-05 confirm
  dialog reuses it.
- **`renameio/v2`** — already a direct dependency (added in Phase 4 for workspace
  saves); the atomic-write path is established (`internal/workspace/store.go`) and
  can inform the replace writer.

### Established Patterns
- **`tea.Cmd` I/O discipline** (Phases 2-4) — file reads, the apply writes, and the
  debounced diff recompute (D-02) must run in `tea.Cmd`s, never in `Update`.
- **Debounce / epoch guard** (Phase 2 search streaming, Phase 4 autosave) — the
  live-diff debounce (D-02) mirrors the existing keystroke debounce; an epoch guard
  drops stale diff recomputes when the replacement keeps changing.
- **Atomic, never-destroy-silently** (project constraint) — `renameio/v2` writes
  (D-?/RPL-07), in-memory snapshot undo (D-12), TOCTOU skip (D-11), `.bak`-style
  preservation precedent from Phase 4 (D-09 there).
- **No raw colors in panes** (Phase 1 SC-5) — all diff/exclude styling via injected
  `Styles`.

### Integration Points
- **Replace field → diff recompute** — typing in the replace field (D-01) fires a
  debounced `tea.Cmd` (D-02) that recomputes match spans + replacement in Go (D-06)
  and updates the results-list inline diff (D-07).
- **Replace-all key → confirm → apply** — gathers toggled-in matches (D-09), opens
  the confirm modal (D-03/RPL-05), then runs the apply `tea.Cmd`: snapshot original
  bytes (D-12), TOCTOU re-check + skip (D-11), atomic per-file write preserving
  EOL/encoding (D-14/RPL-07), report skipped files via `statusMsg`.
- **Undo** — a command that restores the in-memory snapshot (D-12) through the
  atomic write path; available until the next apply or quit (D-13).
- **Binary/non-UTF8 filtering** — files that aren't safely text are excluded from
  the batch with a notice (D-14), reusing the Phase 3 binary-detection precedent.

</code_context>

<specifics>
## Specific Ideas

- The user is explicit that the diff should match **VS Code's in-results model**:
  the results list itself becomes the diff surface — under each file name, each
  matching line is listed with the change shown inline on that line, and each file
  is collapsible to show/hide its line diffs.
- On the inline line render specifically: show the **surrounding line context in a
  muted color**, and place the **old and new text directly adjacent with no space**
  between them — the user judged that the two highlight colors distinguish old vs
  new clearly enough, and a gap would be more confusing than helpful.
- The user wants the common case ("replace everything I found") to be frictionless:
  all matches included by default, toggle out the exceptions (D-09).

</specifics>

<deferred>
## Deferred Ideas

- **Preserve-case replace (RPL-08)** — matching the case pattern of each replaced
  occurrence. Explicitly v2 per REQUIREMENTS.md.
- **Durable on-disk undo journal (RPL-09)** — undo that survives app restarts.
  Explicitly v2; this phase ships in-memory session-scoped undo (D-12). The
  temp-backup-files storage option discussed is the natural stepping stone if/when
  RPL-09 is built.
- **Multi-level undo / redo** — only the single last batch is undoable this phase
  (RPL-06 / D-13). A multi-entry undo stack was not requested.
- **Per-file or re-confirm-on-conflict apply** — the discussed alternatives to the
  chosen TOCTOU "skip-and-report" (D-11) and single replace-all commit (D-03). Not
  pursued for v1; could return if users want finer-grained apply control.

None of these are scope for Phase 5.

</deferred>

---

*Phase: 5-replace-engine*
*Context gathered: 2026-06-25*
