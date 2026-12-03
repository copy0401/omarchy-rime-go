// Package quickshell publishes the input method state for Quickshell.
//
// Omarchy's Quickshell shell has no Waybar-style custom module.  A small bar
// widget (configs/quickshell/omarchy.rime) reads this JSON document with a
// FileView, and the daemon's fcitx-compatible D-Bus controller feeds the
// stock keyboard indicator.  No real-time signal is involved.
package quickshell

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// State is the JSON document that the Quickshell widget reads.
//
// Text, Alt, Tooltip and Class keep the shape the old Waybar module used, so
// an existing consumer keeps working.  The extra fields let the widget render
// the composition and candidates without parsing the tooltip.
type State struct {
	Text       string   `json:"text"`
	Alt        string   `json:"alt"`
	Tooltip    string   `json:"tooltip"`
	Class      string   `json:"class"`
	Preedit    string   `json:"preedit,omitempty"`
	Candidates []string `json:"candidates,omitempty"`
	// Highlight is the 0-based index of the candidate the engine has
	// selected (space would commit it); the widget marks it in the bar.
	Highlight int    `json:"highlight,omitempty"`
	Schema    string `json:"schema,omitempty"`
	ASCII     bool   `json:"ascii,omitempty"`
}

// Writer manages the state file.
type Writer struct {
	path string

	mu   sync.Mutex
	last []byte
}

// NewWriter creates a new state writer.
func NewWriter(path string) *Writer {
	return &Writer{path: path}
}

// Path returns the path of the state file.
func (w *Writer) Path() string {
	return w.path
}

// Write writes the current state to the file atomically.  Quickshell watches
// the file and reloads it on every change; an unchanged document is skipped so
// that the 100 ms status poll does not wake the shell ten times a second.
func (w *Writer) Write(state State) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	if bytes.Equal(data, w.last) {
		return nil
	}

	dir := filepath.Dir(w.path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	// Atomic write via a temporary file and rename, so that Quickshell never
	// reads a half written document.
	tmpPath := w.path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, w.path); err != nil {
		return err
	}

	w.last = data
	return nil
}

// BuildState creates a State from the current Rime context.  highlight is the
// 0-based index of the candidate the engine has selected on the current page.
func BuildState(ready bool, asciiMode bool, preedit string, candidates []string, highlight int, schemaName string) State {
	state := State{
		Preedit:    preedit,
		Candidates: candidates,
		Highlight:  highlight,
		Schema:     schemaName,
		ASCII:      asciiMode,
	}

	if highlight >= len(candidates) {
		state.Highlight = 0
	}

	switch {
	case !ready:
		state.Text = "…"
		state.Class = "error"
		state.Tooltip = "Rime engine is not ready"
	case asciiMode:
		state.Text = "A"
		state.Class = "ascii"
		state.Tooltip = "ASCII mode"
		state.Alt = "ASCII"
	case preedit == "":
		state.Text = "中"
		state.Class = "idle"
		state.Tooltip = "Idle"
		state.Alt = schemaName
	default:
		state.Text = "中 " + preedit
		state.Class = "composing"
		state.Tooltip = "Candidates: " + joinCandidates(candidates)
		if len(candidates) > 0 {
			state.Alt = candidates[0]
		}
		if schemaName != "" {
			state.Tooltip += "\nSchema: " + schemaName
		}
	}

	return state
}

func joinCandidates(candidates []string) string {
	if len(candidates) == 0 {
		return ""
	}
	result := candidates[0]
	for i := 1; i < len(candidates) && i < 9; i++ {
		result += "  " + candidates[i]
	}
	return result
}

// DefaultPath returns the default state file path.
func DefaultPath() string {
	return "/dev/shm/omarchy-rime-go-bar.json"
}
