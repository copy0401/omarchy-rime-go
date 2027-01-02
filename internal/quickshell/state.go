// Package quickshell publishes the input method state for Quickshell.
//
// Omarchy's Quickshell shell has no Waybar-style custom module.  A small bar
// widget (configs/quickshell/copy0401.rime-go) reads this JSON document with a
// FileView, and the daemon's fcitx-compatible D-Bus controller feeds the
// stock keyboard indicator.  No real-time signal is involved.
package quickshell

import (
	"bytes"
	"encoding/json"
	"fmt"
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
	Highlight int `json:"highlight,omitempty"`
	// SelectLabels are the per-candidate selection labels from the engine
	// (digits, or the schema's alternative select keys), PageSize is the
	// configured candidates per page, and Page/LastPage/TotalPages describe the
	// position in the candidate list for the paging indicator.
	SelectLabels []string `json:"selectLabels,omitempty"`
	PageSize     int      `json:"pageSize,omitempty"`
	Page         int      `json:"page,omitempty"`
	LastPage     bool     `json:"lastPage,omitempty"`
	TotalPages   int      `json:"totalPages,omitempty"`
	Schema       string   `json:"schema,omitempty"`
	ASCII        bool     `json:"ascii,omitempty"`
	// Inline reports whether the typed preedit is shown inline in the focused
	// client.  When it is false the bar widget shows the preedit itself.
	Inline bool `json:"inline,omitempty"`
	// Backend names the backend handling the focused client ("wayland" or
	// "x11").  Wayland draws the caret popup natively; on X11 the widget uses
	// the caret rectangle below to place the candidate card.
	Backend string `json:"backend,omitempty"`
	// Caret carries the X11/XIM caret rectangle in root coordinates.  The
	// Wayland backend draws its own native popup and leaves these empty.
	Caret  bool `json:"caret,omitempty"`
	CaretX int  `json:"caretX,omitempty"`
	CaretY int  `json:"caretY,omitempty"`
	CaretW int  `json:"caretW,omitempty"`
	CaretH int  `json:"caretH,omitempty"`
}

// Menu carries the candidate page the widget renders.
type Menu struct {
	Candidates      []string
	Highlight       int
	SelectLabels    []string
	PageSize        int
	PageNo          int
	IsLastPage      bool
	TotalCandidates int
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

// BuildState creates a State from the current Rime context.  menu carries the
// candidate page: its Highlight is the 0-based index of the candidate the
// engine has selected on the current page.
func BuildState(ready bool, asciiMode bool, preedit string, menu Menu, schemaName string, inline bool) State {
	state := State{
		Preedit:      preedit,
		Candidates:   menu.Candidates,
		Highlight:    menu.Highlight,
		SelectLabels: menu.SelectLabels,
		PageSize:     menu.PageSize,
		Schema:       schemaName,
		ASCII:        asciiMode,
		Inline:       inline,
	}

	if menu.Highlight >= len(menu.Candidates) {
		state.Highlight = 0
	}
	if state.PageSize <= 0 {
		state.PageSize = 0
	}
	// The page number is only meaningful while there is something to page.
	if len(menu.Candidates) > 0 && state.PageSize > 0 {
		state.Page = menu.PageNo + 1
		state.LastPage = menu.IsLastPage
		// Total pages from total candidates and page size.
		if menu.TotalCandidates > 0 && menu.PageSize > 0 {
			state.TotalPages = (menu.TotalCandidates + menu.PageSize - 1) / menu.PageSize
		}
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
		state.Tooltip = "Candidates: " + joinCandidates(menu.Candidates)
		if len(menu.Candidates) > 0 {
			state.Alt = menu.Candidates[0]
		}
		if state.PageSize > 0 && !(menu.PageNo == 0 && menu.IsLastPage) {
			state.Tooltip += fmt.Sprintf("\nPage: %d", state.Page)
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
