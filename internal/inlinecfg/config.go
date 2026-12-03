// Package inlinecfg persists the daemon-side display settings in a small
// JSON file (~/.config/omarchy-rime-go/config.json), in the same spirit as
// the bar widget's bar.json: the console and the daemon are separate
// processes, and the file is the neutral ground both can read.
package inlinecfg

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Inline display modes, mirroring ibus-rime's preedit_style:
//   - Off:          the client never receives a preedit
//   - Composition:  the client shows the raw input code (bopomofo glyphs)
//   - Preview:      the client shows the converted text preview
const (
	Off         = "off"
	Composition = "composition"
	Preview     = "preview"
)

// Config is the persisted daemon-side display configuration.
type Config struct {
	// InlineMode is one of Off, Composition or Preview.  Empty means the
	// default (Composition).
	InlineMode string `json:"inlineMode,omitempty"`
}

// Path returns the config file location under dir (defaults to
// ~/.config/omarchy-rime-go).
func Path(dir string) string {
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		dir = filepath.Join(home, ".config", "omarchy-rime-go")
	}
	return filepath.Join(dir, "config.json")
}

// Load reads the config file.  A missing file yields the zero config.
func Load(path string) Config {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}
	}
	var cfg Config
	if json.Unmarshal(data, &cfg) != nil {
		return Config{}
	}
	return cfg
}

// Save writes the config file, creating the directory as needed.
func Save(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// Normalize maps legacy and alternative spellings onto the three modes and
// defaults unknown values to Composition.
func Normalize(mode string) string {
	switch mode {
	case Off:
		return Off
	case Preview:
		return Preview
	default:
		// "true" and "" from older setups mean the plain inline preedit.
		return Composition
	}
}
