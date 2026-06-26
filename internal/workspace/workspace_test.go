package workspace

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	toml "github.com/pelletier/go-toml/v2"
)

// TestRoundTrip (PERS-01 / D-05/D-06): a fully-populated Workspace — folders,
// theme, and the single-entry LastSearch (query + both glob slices + all three
// toggles) — must survive Marshal-then-Decode unchanged. This is the schema's
// load-bearing invariant: what Save writes is exactly what Load reads back.
func TestRoundTrip(t *testing.T) {
	want := Workspace{
		Version: 1,
		Folders: []string{"/home/dev/a", "/home/dev/b"},
		Theme:   "miami-1984",
		LastSearch: LastSearch{
			Query:    "func main",
			Includes: []string{"*.go", "*.md"},
			Excludes: []string{"vendor/**"},
			Case:     true,
			Word:     false,
			Regex:    true,
		},
	}

	data, err := toml.Marshal(want)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var got Workspace
	if err := toml.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round-trip mismatch:\n got %#v\nwant %#v", got, want)
	}
}

// TestReplaceRoundTrip (D-28 / PERS-02): a LastSearch.Replace value — including
// leading/trailing whitespace, to prove it is stored VERBATIM (not trimmed, D-01) —
// must survive Marshal-then-Decode unchanged. The persisted replace-field text is the
// new restore-context the D-28 launch flow seeds back into the searchbar.
func TestReplaceRoundTrip(t *testing.T) {
	want := Workspace{
		Version: 1,
		Folders: []string{"/home/dev/a"},
		Theme:   "miami-1984",
		LastSearch: LastSearch{
			Query:    "old",
			Includes: []string{"*.go"}, // non-nil so TOML's empty-slice decode does not perturb DeepEqual
			Excludes: []string{"vendor/**"},
			Replace:  "  NEW value  ", // surrounding whitespace must survive verbatim
		},
	}

	data, err := toml.Marshal(want)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	var got Workspace
	if err := toml.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}

	if got.LastSearch.Replace != want.LastSearch.Replace {
		t.Fatalf("Replace round-trip = %q, want verbatim %q", got.LastSearch.Replace, want.LastSearch.Replace)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round-trip mismatch:\n got %#v\nwant %#v", got, want)
	}
}

// TestReplaceForwardCompat (D-28 / forward-compat): an OLDER workspace TOML written
// before the `replace` key existed must Load cleanly under DisallowUnknownFields —
// the strict decoder rejects UNKNOWN keys, never MISSING ones — and the absent key
// strict-decodes to the empty string. Mirrors the Scope forward-compat guarantee.
func TestReplaceForwardCompat(t *testing.T) {
	// A [last_search] table with NO `replace =` key (an old file).
	body := `version = 1
theme = "miami-1984"

[last_search]
query = "old"
case_sensitive = false
whole_word = false
regex = false
`
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "workspaces"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "workspaces", "default.toml"), []byte(body), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	ws, corrupt, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if corrupt {
		t.Fatalf("old file without `replace` key decoded as corrupt; want a clean forward-compat load")
	}
	if ws.LastSearch.Replace != "" {
		t.Fatalf("missing `replace` key decoded to %q, want \"\" (forward-compat default)", ws.LastSearch.Replace)
	}
}

// TestStrictDecode (T-04-01): decoding a workspace file carrying an unknown
// top-level key with DisallowUnknownFields must error (a go-toml
// StrictMissingError) rather than silently dropping the field — the strict
// guard is what lets Load treat a hand-edited/garbage file as corrupt instead
// of partial-applying it.
func TestStrictDecode(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "unknown-field.toml"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	dec := toml.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var ws Workspace
	if err := dec.Decode(&ws); err == nil {
		t.Fatalf("strict decode must reject an unknown field; got nil error")
	}
}

// TestDefault (D-04): Default() is Version 1, the miami-1984 theme, and EMPTY
// folders — there is deliberately no ["."] default.
func TestDefault(t *testing.T) {
	d := Default()
	if d.Version != 1 {
		t.Fatalf("Default Version = %d, want 1", d.Version)
	}
	if d.Theme != "miami-1984" {
		t.Fatalf("Default Theme = %q, want miami-1984", d.Theme)
	}
	if len(d.Folders) != 0 {
		t.Fatalf("Default Folders len = %d, want 0 (no \".\" default, D-04)", len(d.Folders))
	}
}
