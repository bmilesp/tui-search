// Package config resolves where tui-search keeps its on-disk state (workspaces,
// themes, top-level config). In Phase 1 it establishes the PATH ONLY — no reads,
// writes, or persistence happen here; that lands in Phase 4. Centralizing the
// resolution now gives later phases a single, XDG-correct seam to build on.
package config

import (
	"path/filepath"

	"github.com/adrg/xdg"
)

// appDir is the per-application subdirectory under the user's XDG config home.
const appDir = "tui-search"

// ConfigDir returns the absolute path to the tui-search config directory,
// resolved via adrg/xdg so XDG_CONFIG_HOME and macOS conventions are honored.
//
// PATH ONLY (Phase 1): this does not create the directory or touch the
// filesystem — Phase 4 persistence will use this path to read/write workspaces
// and themes. xdg.ConfigHome is already an absolute, platform-correct base.
func ConfigDir() string {
	return filepath.Join(xdg.ConfigHome, appDir)
}
