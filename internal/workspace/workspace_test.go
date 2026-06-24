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
