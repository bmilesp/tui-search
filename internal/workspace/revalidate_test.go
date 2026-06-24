package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

// TestReValidateMissing (D-08): ReValidate over an existing dir, a nonexistent
// path, and a path that is a FILE (not a dir) returns 3 FolderStates in input
// order; the existing dir is Missing==false, both the nonexistent path and the
// file are Missing==true. The output length equals the input length — nothing
// is pruned.
func TestReValidateMissing(t *testing.T) {
	dir := t.TempDir()

	// A real file (exists but is not a directory) → must be flagged Missing.
	file := filepath.Join(dir, "afile.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	in := []string{dir, "/nonexistent/path/xyz", file}
	got := ReValidate(in)

	if len(got) != len(in) {
		t.Fatalf("ReValidate must not prune: got len %d, want %d", len(got), len(in))
	}

	// Same order, paths preserved verbatim.
	for i := range in {
		if got[i].Path != in[i] {
			t.Fatalf("entry %d path = %q, want %q (order/verbatim)", i, got[i].Path, in[i])
		}
	}

	if got[0].Missing {
		t.Fatalf("entry 0 (existing dir) must be Missing==false")
	}
	if !got[1].Missing {
		t.Fatalf("entry 1 (nonexistent) must be Missing==true")
	}
	if !got[2].Missing {
		t.Fatalf("entry 2 (file, not dir) must be Missing==true")
	}
}
