package theme

import (
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Wave 0 RED tests for THM-01 / SC-5.
//
// TestNewStylesDistinctBorders FAILS until plan 02 implements Miami1984() +
// NewStyles() (today the zero-value theme makes both borders identical and the
// styles carry no border at all).
//
// TestNoRawHexInPanes is a static guard: it FAILS if any internal/panes/*.go
// file hardcodes a color. The panes dir is created in plan 03; an absent or
// empty panes dir is treated as a pass.

// colorRGBA normalizes a color.Color to comparable RGBA components. nil → all-zero.
func colorRGBA(c color.Color) (r, g, b, a uint32) {
	if c == nil {
		return 0, 0, 0, 0
	}
	return c.RGBA()
}

func sameColor(a, b color.Color) bool {
	r1, g1, b1, a1 := colorRGBA(a)
	r2, g2, b2, a2 := colorRGBA(b)
	return r1 == r2 && g1 == g2 && b1 == b2 && a1 == a2
}

func TestNewStylesDistinctBorders(t *testing.T) {
	s := NewStyles(Miami1984())

	focused := s.FocusedPane.GetBorderTopForeground()
	blurred := s.BlurredPane.GetBorderTopForeground()

	// D-08: focused vs blurred panes MUST differ in border color.
	if sameColor(focused, blurred) {
		t.Fatalf("focused and blurred border colors must differ (D-08); both = %v", focused)
	}

	// D-09: focused vs blurred differ ONLY in border color — content fg/bg identical.
	if !sameColor(s.FocusedPane.GetForeground(), s.BlurredPane.GetForeground()) {
		t.Fatalf("focused/blurred foreground must be identical (D-09, no content dimming)")
	}
	if !sameColor(s.FocusedPane.GetBackground(), s.BlurredPane.GetBackground()) {
		t.Fatalf("focused/blurred background must be identical (D-09, no content dimming)")
	}
}

func TestNoRawHexInPanes(t *testing.T) {
	// Resolve internal/panes relative to this test file (internal/theme).
	panesDir := filepath.Join("..", "panes")

	entries, err := os.ReadDir(panesDir)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skipf("internal/panes not created yet (plan 03) — SC-5 guard passes vacuously")
		}
		t.Fatalf("reading %s: %v", panesDir, err)
	}

	hexLiteral := regexp.MustCompile(`#[0-9a-fA-F]{3,8}`)
	var violations []string

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		path := filepath.Join(panesDir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading %s: %v", path, err)
		}
		src := string(data)
		if hexLiteral.MatchString(src) {
			violations = append(violations, path+" contains a #-hex color literal")
		}
		if strings.Contains(src, "lipgloss.Color(") {
			violations = append(violations, path+" calls lipgloss.Color( directly")
		}
	}

	if len(violations) > 0 {
		t.Fatalf("SC-5 violation — panes must consume injected Styles, not raw color:\n  %s",
			strings.Join(violations, "\n  "))
	}
}
