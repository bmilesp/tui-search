// Package workspace is the on-disk persistence layer for Phase 4
// (workspace-persistence): the forward-compatible TOML schema (workspace.go),
// the single atomic Save writer + strict Load with corrupt-file .bak recovery
// (store.go), and the on-demand folder re-validation helper (revalidate.go).
//
// Every function here is PURE or seam-tested (file I/O takes a caller-supplied
// dir, never resolving config.ConfigDir itself) and carries NO Bubble Tea — so
// the app layer stays thin and the "never destroy data silently" constraint is
// honored at the I/O boundary (mirrors internal/search/args.go's purity
// contract and internal/preview/load.go's I/O-behind-a-pure-function idiom).
package workspace

// Workspace is the persisted state of one workspace: a schema version (a
// forward-migration hook so Phase 7 can evolve the file without breaking older
// readers), the absolute folder paths, the active theme, and the last search
// state to restore on launch. It round-trips through TOML (Marshal then Decode
// equals the original) and is the single source of truth Plans 02 (save
// triggers) and 03 (restore-on-launch) build on.
//
// Missing-ness of a folder is RUNTIME-ONLY (see revalidate.go) and is NEVER a
// field here — the slice stores paths verbatim and is never pruned (D-08).
type Workspace struct {
	Version    int        `toml:"version"`     // schema version, forward-migration hook for Phase 7 (PERS-01)
	Folders    []string   `toml:"folders"`     // absolute folder paths; missing-flag is runtime-only, never stored (PERS-02 / D-08)
	Theme      string     `toml:"theme"`       // active theme; fixed "miami-1984" this phase (PERS-03)
	LastSearch LastSearch `toml:"last_search"` // last search state to restore on launch (D-05/D-06)
}

// LastSearch is the single-entry last-search state — query, include/exclude
// globs, and the three toggles. It is deliberately NOT a multi-entry history
// (D-05/D-06): exactly one search is remembered. Its fields map 1:1 onto
// search.SearchOpts (Query/Includes/Excludes, Case→CaseSensitive,
// Word→WholeWord, Regex) so the Plan 03 restore wiring is mechanical.
type LastSearch struct {
	Query    string   `toml:"query"`          // last query pattern (SRCH-01 / D-05)
	Includes []string `toml:"includes"`       // last include globs (SRCH-08 / D-05)
	Excludes []string `toml:"excludes"`       // last exclude globs (SRCH-09 / D-05)
	Case     bool     `toml:"case_sensitive"` // case-sensitive toggle → SearchOpts.CaseSensitive (SRCH-03 / D-05)
	Word     bool     `toml:"whole_word"`     // whole-word toggle → SearchOpts.WholeWord (SRCH-04 / D-05)
	Regex    bool     `toml:"regex"`          // regex toggle → SearchOpts.Regex (SRCH-05 / D-05)
	Scope    string   `toml:"scope"`          // D-21: remembered per-folder scope path ("" when no folder is/was selected); an old file without the key strict-decodes to "" (forward-compat)
	Replace  string   `toml:"replace"`        // D-28: persisted replace-field text (PERS-02), stored VERBATIM (not trimmed, D-01); an old TOML written before this key existed strict-decodes the MISSING key to "" — DisallowUnknownFields rejects only UNKNOWN keys, never missing ones (forward-compat)
}

// Default returns the fresh-start Workspace used on first launch and as the
// safe fallback whenever Load cannot trust the on-disk file (missing or
// corrupt). It is Version 1, the miami-1984 theme, and EMPTY Folders — there is
// deliberately no ["."] default (D-04): an empty workspace means "no search
// scope", which the app layer enforces (no rg run) rather than silently
// searching the CWD.
func Default() Workspace {
	return Workspace{
		Version: 1,
		Theme:   "miami-1984",
		Folders: nil,
	}
}
