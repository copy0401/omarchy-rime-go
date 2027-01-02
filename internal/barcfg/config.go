// Package barcfg reads the settings file shared by the Rime console and the
// daemon (~/.config/omarchy-rime-go/bar.json).  The console writes it so the
// Quickshell bar widget can follow its choices; the daemon reads the same file
// to know the candidate window mode and the font of the candidates.
package barcfg

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Candidate window modes, matching the console's dropdown and the bar widget.
const (
	ModeBar      = "bar"
	ModeDocked   = "docked"
	ModeTop      = "top"
	ModeFloating = "floating"
	ModeCaret    = "caret"
	ModeNone     = "none"
)

// Config mirrors the JSON fields the console writes to bar.json.
type Config struct {
	CandidateWindow string `json:"candidateWindow,omitempty"`
	FontFamily      string `json:"fontFamily,omitempty"`
	FontSize        int    `json:"fontSize,omitempty"`
}

// Path returns the default bar.json location.
func Path() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "omarchy-rime-go", "bar.json")
}

// Load reads path.  A missing or invalid file yields the zero config (bar mode).
func Load(path string) Config {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}
	}
	var cfg Config
	if json.Unmarshal(data, &cfg) != nil {
		return Config{}
	}
	cfg.CandidateWindow = NormalizeMode(cfg.CandidateWindow)
	if cfg.FontSize < 0 {
		cfg.FontSize = 0
	}
	return cfg
}

// NormalizeMode maps empty and unknown values to "bar", the original
// behaviour, and keeps every mode the console can select.
func NormalizeMode(mode string) string {
	switch mode {
	case ModeBar, ModeDocked, ModeTop, ModeFloating, ModeCaret, ModeNone:
		return mode
	default:
		return ModeBar
	}
}
