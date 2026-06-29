// Package search is the tested data engine for Phase 2 (search-core). It turns
// search inputs into ripgrep argv (args.go), streams `rg --json` NDJSON over a
// channel with epoch-tagged cancellation (stream.go), decodes the five NDJSON
// message types incl. the base64 bytes variant (message.go), and converts rg
// byte offsets into a painted match span (highlight.go). All flag mapping,
// decode, and offset math live here — pure or seam-tested — so the app layer
// stays thin (RESEARCH §"Architectural Responsibility Map").
package search

// Result-handling constants. ResultCap encodes the P2-D03 hard cap: the results
// model appends matches until it holds ResultCap rows, then sets truncated=true,
// cancels the rg process, and renders the truncation banner (P2-D12). This is the
// OOM/freeze guard (SC-4); it is enforced downstream in the Wave 2 app slice and
// named here so the engine and the model agree on one source of truth.
const ResultCap = 2000

// SearchOpts is the pure input to BuildArgs: the query plus the three UI toggles
// (case-sensitive, whole-word, regex), the space-split include/exclude globs, and
// the search roots. It is the single source of truth for what a search run is and
// serves SRCH-01 (query across workspace folders), SRCH-03 (case toggle),
// SRCH-04 (whole-word toggle), SRCH-05 (regex toggle), SRCH-08 (include globs),
// and SRCH-09 (exclude globs). Tested by TestBuildArgs/TestToggleFlags/TestGlobs.
type SearchOpts struct {
	Query         string   // the literal or regex pattern (SRCH-01)
	CaseSensitive bool     // false → -i (ignore-case), true → -s (SRCH-03)
	WholeWord     bool     // true → -w (SRCH-04)
	Regex         bool     // false → -F (fixed-strings), true → default regex (SRCH-05)
	Includes      []string // each → -g <pat> (SRCH-08)
	Excludes      []string // each → -g !<pat> (SRCH-09)
	Paths         []string // search roots (SRCH-01; Phase 4 supplies workspace folders)

	// ReplaceActive forces case-sensitive matching during a replace (D-32): whenever a
	// non-empty replacement is active, BuildArgs emits -s REGARDLESS of CaseSensitive so a
	// replace never lossily case-folds (a case-insensitive match would replace text whose
	// case differs from the search term). The app sets this from Replacement() != "".
	ReplaceActive bool
}

// BuildArgs maps SearchOpts to the exact ripgrep argv. It is PURE: no Bubble Tea,
// no global state, returns a fresh slice every call, fully table-testable —
// mirroring internal/app/layout.go's computeLayout discipline (TestBuildArgs).
//
// Order (RESEARCH §Q5, verified against rg --help):
//
//	--json [-i|-s] [-w] [-F] -g <inc>... -g !<exc>... -- <query> <paths...>
//
// The "--" separator guarantees a leading-dash query/path is treated literally,
// never parsed as a flag (CLAUDE.md). Flag mapping lives ONLY here so stream.go
// stays a thin process runner.
func BuildArgs(o SearchOpts) []string {
	a := make([]string, 0, 6+2*len(o.Includes)+2*len(o.Excludes)+len(o.Paths))
	a = append(a, "--json")
	// D-32: a replace forces case-sensitive matching — emit -s when EITHER the user
	// toggle is on OR a replacement is active, so a replace never case-folds. The flag
	// slot/order is unchanged (the -s/-i slot stays first after --json).
	if o.CaseSensitive || o.ReplaceActive {
		a = append(a, "-s") // case-sensitive (SRCH-03 / forced by replace, D-32)
	} else {
		a = append(a, "-i") // ignore-case (SRCH-03)
	}
	if o.WholeWord {
		a = append(a, "-w") // whole-word (SRCH-04)
	}
	if !o.Regex {
		a = append(a, "-F") // fixed-strings when regex OFF (SRCH-05)
	}
	for _, g := range o.Includes {
		a = append(a, "-g", g) // include glob (SRCH-08)
	}
	for _, g := range o.Excludes {
		a = append(a, "-g", "!"+g) // exclude glob (SRCH-09)
	}
	a = append(a, "--", o.Query) // -- guards a leading-dash query (CLAUDE.md)
	a = append(a, o.Paths...)    // workspace folders / CWD seam (SRCH-01)
	return a
}
