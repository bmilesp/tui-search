# Phase 4: Workspace Persistence - Discussion Log

> **Audit trail only.** Do not use as input to planning, research, or execution agents.
> Decisions are captured in CONTEXT.md — this log preserves the alternatives considered.

**Date:** 2026-06-22
**Phase:** 4-workspace-persistence
**Areas discussed:** Add/remove folder flow, Query history recall, Restore on launch, Autosave triggers

---

## Add/remove folder flow

### How to add a folder

| Option | Description | Selected |
|--------|-------------|----------|
| Type a path in a text input | Small input (modal/inline) to type/paste a folder path; simplest, scriptable, keyboard-first | ✓ (+ tab-completion) |
| Built-in directory browser | Navigable tree/list filesystem picker; friendlier but a new component | |
| Both: type with browser fallback | Text input primary + key to open browser | |

**User's choice:** "do 1 but add tab-completion"
**Notes:** Tab-completion pulled into scope this phase (not deferred). Relative paths resolve to absolute on add. → D-02.

### Where the folder list lives / how invoked

| Option | Description | Selected |
|--------|-------------|----------|
| Modal/overlay on a keypress | Centered overlay with folder list + add/remove; Esc closes; layout untouched; matches future dialogs | ✓ |
| Dedicated section in left column | Always-visible folders list stacked in left column; permanent vertical space | |
| Reuse results pane area | Toggle results pane to show folder manager | |

**User's choice:** Modal/overlay on a keypress
**Notes:** Establishes the reusable dialog pattern for Phase 5 (confirm) and Phase 7 (named workspaces). → D-01.

### Add-path validation

| Option | Description | Selected |
|--------|-------------|----------|
| Reject non-existent / non-dir paths | Inline error in modal, don't add | ✓ |
| Add anything, mark invalid ones | Accept but flag unresolved (greyed/warning) | |
| Add anything, no checks | Trust user; rg returns nothing for bad path | |

**User's choice:** Reject non-existent / non-dir paths
**Notes:** Applies to the add action; restore uses a softer "flag missing" rule (see Restore area). → D-03.

### Empty-folder-list search behavior

| Option | Description | Selected |
|--------|-------------|----------|
| Fall back to current dir (CWD) | Empty list → search launch dir (today's `["."]` default) | |
| Search nothing, prompt to add | Empty list → "Add a folder to search", queries no-op | ✓ |
| Seed CWD as a real folder on first launch | First launch pre-populates CWD as a removable entry | |

**User's choice:** Search nothing, prompt to add
**Notes:** Changes the existing implicit-CWD default — fresh launch starts with no folders. → D-04.

---

## Query history recall

### How past searches resurface

| Option | Description | Selected |
|--------|-------------|----------|
| Shell-style ↑/↓ in query field | Cycle previous queries like a shell prompt; conflicts with ↑/↓ sub-focus | |
| History picker modal | Key opens overlay list of recent queries | (initially chosen, then superseded) |
| Persist only, no recall UI | Record history to file, no in-app recall | |

**User's choice:** Initially "History picker modal", then on the follow-up the user decided to **not include search history at all** in this version ("Not sure if it'll be useful enough"). After a scope-impact check (PERS-02 / SC-3 reference history), the user clarified the real intent: **"just make sure the search is preserved in the search input when navigating away (folders/files/editing) or if the app closes — it'll load the last search."**
**Notes:** Resolved as **last-search persistence**, NOT a history feature. Persist query + globs + toggles; input never cleared on navigation; restored on relaunch. Multi-entry history deferred. → D-05, D-06.

### Entry scope (query-only vs full search) — not finalized

| Option | Description | Selected |
|--------|-------------|----------|
| Full search: query + globs + toggles | Snapshot whole search state | (moot — history cut) |
| Query text only | Store just the query string | (moot — history cut) |

**User's choice:** Superseded — the user cut the history feature entirely before this was answered. Last-search persistence stores the full search state (query + globs + toggles) per D-06.

---

## Restore on launch

### Auto-run vs populate-only

| Option | Description | Selected |
|--------|-------------|----------|
| Populate only — don't auto-run | Restore fields, wait for Enter | |
| Auto-run the restored search | Restore fields AND execute immediately | ✓ |

**User's choice:** Auto-run the restored search
**Notes:** Only fires when folders exist and query is non-empty. → D-07.

### Missing folders on restore

| Option | Description | Selected |
|--------|-------------|----------|
| Keep, flag as missing in folders modal | Restore all, mark unresolvable ones, search skips them | ✓ |
| Silently drop missing folders | Prune non-resolving folders and re-save | |
| Keep silently, no flag | Restore as-is, bad ones return nothing | |

**User's choice:** The user asked whether the folder list could update **in real time with the filesystem** (deleted folders vanish from the menu, files updating live). Real-time watching was redirected as a deferred idea (new capability). Within phase scope, the user chose **"Re-check on launch + when modal opens, flag missing"**.
**Notes:** On-demand re-validation, not a watcher; missing flagged not pruned (protects unmounted drives). → D-08. Live FS watching → Deferred.

### Corrupt-config handling

| Option | Description | Selected |
|--------|-------------|----------|
| Notify + preserve the bad file | Fall back to empty workspace, status notice, rename corrupt → `.bak` | ✓ |
| Notify, overwrite on next save | Notice but corrupt content lost on next save | |
| Silent fallback | Quietly load defaults, no message | |

**User's choice:** Notify + preserve the bad file
**Notes:** Aligns with "never destroy data silently". Formally narrows PERS-02 / SC-3 "history" to "last search state". → D-09.

---

## Autosave triggers

### In-progress text: live vs on-submit

| Option | Description | Selected |
|--------|-------------|----------|
| Save as-typed (debounced) | Persist query/glob fields continuously, debounced; survives crash mid-edit | ✓ |
| Save only on submit (Enter) | Persist only when a search runs; un-submitted typing lost on quit | |

**User's choice:** Save as-typed (debounced)
**Notes:** Best fulfills "preserve the search even if the app closes." → D-10.

### Discrete actions: immediate vs debounced

| Option | Description | Selected |
|--------|-------------|----------|
| Immediate for discrete, debounce for typing | Folder add/remove, toggles, theme write immediately; only typing debounced | ✓ |
| Everything through one debounce | Single debounced path; instant-quit could lose a folder add | |

**User's choice:** Immediate for discrete, debounce for typing
**Notes:** Two code paths into one atomic-save function. → D-11.

---

## Claude's Discretion

- TOML workspace schema shape/field names (forward-compatible for Phase 7 named workspaces).
- Debounce interval (~250ms suggested) and atomic-write plumbing (`renameio/v2`).
- Tab-completion mechanics for the add-folder input.
- Single workspace filename/location under `config.ConfigDir()` (e.g. a `default` workspace file).
- Modal styling, open/remove key bindings, "missing folder" visual treatment (themed, no raw colors).
- Active-theme serialization (fixed Miami-1984 this phase).

## Deferred Ideas

- **Real-time filesystem watching** (live folder/file sync) — new capability, own phase.
- **Multi-entry search history + recall UI** (ring buffer + picker / ↑↓ recall) — cut this version, may revisit.
- **Built-in directory browser** for add-folder — tab-completion covers the need for now.
- **Auto-prune missing folders** — rejected (loses unmounted drives); possible opt-in cleanup later.
- (Named workspaces WS-04/WS-05 are explicitly Phase 7, not a deferred idea.)
