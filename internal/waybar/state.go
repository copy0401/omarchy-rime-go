// Package waybar handles the Waybar JSON state output and signaling.
package waybar

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

// SIGRTMIN is the base real-time signal number (typically 34 on Linux).
const SIGRTMIN = 34

// State represents the Waybar module state.
type State struct {
	Text    string `json:"text"`
	Alt     string `json:"alt"`
	Tooltip string `json:"tooltip"`
	Class   string `json:"class"`
}

// Writer manages the state file and Waybar notifications.
type Writer struct {
	path string
	mu   sync.Mutex
}

// NewWriter creates a new Waybar state writer.
func NewWriter(path string) *Writer {
	return &Writer{path: path}
}

// Write writes the current state to the file atomically.
func (w *Writer) Write(state State) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	// Ensure directory exists
	dir := filepath.Dir(w.path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	// Marshal to JSON
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}

	// Atomic write via temp file + rename
	tmpPath := w.path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, w.path)
}

// Notify sends SIGRTMIN+8 to Waybar processes to trigger a refresh.
func (w *Writer) Notify() error {
	return signalWaybar(SIGRTMIN + 8)
}

// WriteAndNotify writes the state and notifies Waybar in one call.
func (w *Writer) WriteAndNotify(state State) error {
	if err := w.Write(state); err != nil {
		return err
	}
	return w.Notify()
}

// BuildState creates a State from the current Rime context.
func BuildState(ready bool, asciiMode bool, preedit string, candidates []string, schemaName string) State {
	var text, class, tooltip, alt string

	if !ready {
		text = "…"
		class = "error"
		tooltip = "Rime engine is not ready"
	} else if asciiMode {
		text = "A"
		class = "ascii"
		tooltip = "ASCII mode"
		alt = "ASCII"
	} else if preedit == "" {
		text = "中"
		class = "idle"
		tooltip = "Idle"
		alt = schemaName
	} else {
		text = "中 " + preedit
		class = "composing"
		tooltip = "Candidates: " + joinCandidates(candidates)
		if len(candidates) > 0 {
			alt = candidates[0]
		}
		if schemaName != "" {
			tooltip += "\nSchema: " + schemaName
		}
	}

	return State{
		Text:    text,
		Alt:     alt,
		Tooltip: tooltip,
		Class:   class,
	}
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

// signalWaybar finds Waybar processes and sends them a signal.
func signalWaybar(sig int) error {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		// Check if directory name is a PID
		pid := 0
		_, err := fmt.Sscanf(entry.Name(), "%d", &pid)
		if err != nil || pid <= 0 {
			continue
		}

		// Read /proc/<pid>/comm
		commPath := filepath.Join("/proc", entry.Name(), "comm")
		commData, err := os.ReadFile(commPath)
		if err != nil {
			continue
		}

		comm := string(commData)
		if len(comm) > 0 && comm[len(comm)-1] == '\n' {
			comm = comm[:len(comm)-1]
		}

		if comm == "waybar" {
			proc, err := os.FindProcess(pid)
			if err != nil {
				continue
			}
			proc.Signal(syscall.Signal(sig))
		}
	}
	return nil
}

// DefaultPath returns the default state file path.
func DefaultPath() string {
	return "/dev/shm/omarchy-rime-go-bar.json"
}
