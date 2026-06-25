# Requirements: tui-search

**Defined:** 2026-06-19
**Core Value:** Fast, accurate text/code search across multiple folders with safe multi-file find & replace — entirely in the terminal.

## v1 Requirements

Requirements for initial release. Each maps to roadmap phases.

### Workspace

- [x] **WS-01**: User can add a folder to the active workspace
- [x] **WS-02**: User can remove a folder from the active workspace
- [x] **WS-03**: User can view the list of folders in the current workspace
- [ ] **WS-04**: User can create and name multiple workspaces
- [ ] **WS-05**: User can switch between saved workspaces

### Search

- [ ] **SRCH-01**: User can enter a query and see matching results across all workspace folders
- [ ] **SRCH-02**: Results stream incrementally as ripgrep finds them while the UI stays responsive
- [ ] **SRCH-03**: User can toggle case-sensitive matching
- [ ] **SRCH-04**: User can toggle whole-word matching
- [ ] **SRCH-05**: User can toggle regular-expression mode
- [ ] **SRCH-06**: User sees match and file counts for the current search
- [ ] **SRCH-07**: User can navigate the results list and jump to a specific match
- [ ] **SRCH-08**: User can filter results with space-delimited include globs
- [ ] **SRCH-09**: User can filter results with space-delimited exclude globs (file and folder names)

### Preview

- [x] **PRV-01**: User can view a syntax-highlighted preview of the selected file/match
- [x] **PRV-02**: Preview centers on the matched line with surrounding context
- [ ] **PRV-03**: User can inline-edit the focused file in the preview pane and save changes

### Replace

- [x] **RPL-01**: User can find & replace within a single file
- [x] **RPL-02**: User can find & replace across multiple files
- [x] **RPL-03**: User sees a diff preview of all pending replacements before applying
- [ ] **RPL-04**: User can toggle individual matches/files in or out of the replace batch
- [ ] **RPL-05**: User must confirm before any replacement is written to disk
- [ ] **RPL-06**: User can undo the last applied replace batch, restoring original file contents
- [ ] **RPL-07**: Replacements are written atomically and preserve file encoding and line endings

### Theming

- [x] **THM-01**: App ships with a Miami-1984 default theme
- [ ] **THM-02**: App ships with additional built-in switchable themes
- [ ] **THM-03**: User can switch themes at runtime and the whole UI restyles
- [ ] **THM-04**: User can add custom themes via theme files (TOML/JSON) in the config directory

### Persistence

- [x] **PERS-01**: Workspace state auto-saves without an explicit save action
- [x] **PERS-02**: Saved state includes folders, include/exclude globs, active theme, and recent search/replace history
- [x] **PERS-03**: On launch the app restores the last-used workspace state

### Interaction

- [ ] **UI-01**: User can drive the entire app via the keyboard
- [ ] **UI-02**: User can use the mouse to focus panes, scroll, and select results
- [x] **UI-03**: App detects missing ripgrep and shows a clear error with install guidance

## v2 Requirements

Deferred to future release. Tracked but not in current roadmap.

### Replace

- **RPL-08**: Preserve-case replace (match the case pattern of each replaced occurrence)
- **RPL-09**: Undo history persists across app restarts (durable on-disk undo journal)

### Search

- **SRCH-10**: Search-as-you-type live results (debounced) in addition to explicit-Enter search

## Out of Scope

Explicitly excluded. Documented to prevent scope creep.

| Feature | Reason |
|---------|--------|
| Remote / SSH / cloud filesystem search | Local filesystem only for v1 |
| Persistent search index / database | ripgrep is fast enough; no index needed |
| Full IDE features (LSP, debugging, refactoring) | Search-first tool, not an editor |
| Git operations beyond honoring .gitignore | Not a git client |
| Collaborative / multi-user editing | Single-user terminal tool |
| Windows support | Linux/macOS first; atomic-rename and chmod caveats deferred |

## Traceability

Which phases cover which requirements. Populated during roadmap creation.

| Requirement | Phase | Status |
|-------------|-------|--------|
| THM-01 | Phase 1 | Complete |
| UI-03 | Phase 1 | Complete |
| SRCH-01 | Phase 2 | Pending |
| SRCH-02 | Phase 2 | Pending |
| SRCH-03 | Phase 2 | Pending |
| SRCH-04 | Phase 2 | Pending |
| SRCH-05 | Phase 2 | Pending |
| SRCH-06 | Phase 2 | Pending |
| SRCH-07 | Phase 2 | Pending |
| SRCH-08 | Phase 2 | Pending |
| SRCH-09 | Phase 2 | Pending |
| UI-01 | Phase 2 | Pending |
| PRV-01 | Phase 3 | Complete |
| PRV-02 | Phase 3 | Complete |
| WS-01 | Phase 4 | Complete |
| WS-02 | Phase 4 | Complete |
| WS-03 | Phase 4 | Complete |
| PERS-01 | Phase 4 | Complete |
| PERS-02 | Phase 4 | Complete |
| PERS-03 | Phase 4 | Complete |
| RPL-01 | Phase 5 | Complete |
| RPL-02 | Phase 5 | Complete |
| RPL-03 | Phase 5 | Complete |
| RPL-04 | Phase 5 | Pending |
| RPL-05 | Phase 5 | Pending |
| RPL-06 | Phase 5 | Pending |
| RPL-07 | Phase 5 | Pending |
| PRV-03 | Phase 6 | Pending |
| UI-02 | Phase 6 | Pending |
| THM-02 | Phase 7 | Pending |
| THM-03 | Phase 7 | Pending |
| THM-04 | Phase 7 | Pending |
| WS-04 | Phase 7 | Pending |
| WS-05 | Phase 7 | Pending |

**Coverage:**
- v1 requirements: 34 total
- Mapped to phases: 34 (100%)
- Unmapped: 0

---
*Requirements defined: 2026-06-19*
*Last updated: 2026-06-19 after roadmap creation*
