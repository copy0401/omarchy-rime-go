package quickshell

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBuildStateNotReady(t *testing.T) {
	state := BuildState(false, false, "", Menu{}, "", true)

	if state.Text != "…" {
		t.Errorf("Text = %q, want %q", state.Text, "…")
	}
	if state.Class != "error" {
		t.Errorf("Class = %q, want %q", state.Class, "error")
	}
}

func TestBuildStateASCII(t *testing.T) {
	state := BuildState(true, true, "", Menu{}, "luna_pinyin", true)

	if state.Text != "A" {
		t.Errorf("Text = %q, want %q", state.Text, "A")
	}
	if state.Class != "ascii" {
		t.Errorf("Class = %q, want %q", state.Class, "ascii")
	}
	if state.Alt != "ASCII" {
		t.Errorf("Alt = %q, want %q", state.Alt, "ASCII")
	}
}

func TestBuildStateIdle(t *testing.T) {
	state := BuildState(true, false, "", Menu{}, "luna_pinyin", true)

	if state.Text != "中" {
		t.Errorf("Text = %q, want %q", state.Text, "中")
	}
	if state.Class != "idle" {
		t.Errorf("Class = %q, want %q", state.Class, "idle")
	}
	if state.Alt != "luna_pinyin" {
		t.Errorf("Alt = %q, want %q", state.Alt, "luna_pinyin")
	}
}

func TestBuildStateComposing(t *testing.T) {
	state := BuildState(true, false, "ni", Menu{Candidates: []string{"你好", "妳好", "逆號"}}, "luna_pinyin", true)

	if state.Text != "中 ni" {
		t.Errorf("Text = %q, want %q", state.Text, "中 ni")
	}
	if state.Class != "composing" {
		t.Errorf("Class = %q, want %q", state.Class, "composing")
	}
	if state.Alt != "你好" {
		t.Errorf("Alt = %q, want %q", state.Alt, "你好")
	}
	if state.Tooltip != "Candidates: 你好  妳好  逆號\nSchema: luna_pinyin" {
		t.Errorf("Tooltip = %q", state.Tooltip)
	}
}

func TestBuildStateComposingWithoutCandidates(t *testing.T) {
	state := BuildState(true, false, "ni", Menu{}, "luna_pinyin", true)

	if state.Alt != "" {
		t.Errorf("Alt = %q, want an empty string", state.Alt)
	}
	if state.Tooltip != "Candidates: \nSchema: luna_pinyin" {
		t.Errorf("Tooltip = %q", state.Tooltip)
	}
}

func TestJoinCandidates(t *testing.T) {
	if got := joinCandidates(nil); got != "" {
		t.Errorf("joinCandidates(nil) = %q, want an empty string", got)
	}

	got := joinCandidates([]string{"a", "b", "c"})
	if got != "a  b  c" {
		t.Errorf("joinCandidates = %q, want %q", got, "a  b  c")
	}

	// Only the first nine candidates are shown.
	many := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"}
	got = joinCandidates(many)
	if got != "1  2  3  4  5  6  7  8  9" {
		t.Errorf("joinCandidates = %q", got)
	}
}

func TestBuildStateHighlight(t *testing.T) {
	state := BuildState(true, false, "ni", Menu{Candidates: []string{"你好", "妳好"}, Highlight: 1}, "luna_pinyin", true)
	if state.Highlight != 1 {
		t.Fatalf("Highlight = %d, want 1", state.Highlight)
	}

	// A highlight outside the page falls back to the first candidate.
	state = BuildState(true, false, "ni", Menu{Candidates: []string{"你好"}, Highlight: 3}, "luna_pinyin", true)
	if state.Highlight != 0 {
		t.Fatalf("Highlight = %d, want 0", state.Highlight)
	}
}

func TestBuildStateMenuDetails(t *testing.T) {
	menu := Menu{
		Candidates:   []string{"你好", "妳好", "你"},
		Highlight:    2,
		SelectLabels: []string{"a", "s", "d"},
		PageSize:     5,
		PageNo:       1,
	}
	state := BuildState(true, false, "ni", menu, "luna_pinyin", true)

	if len(state.SelectLabels) != 3 || state.SelectLabels[1] != "s" {
		t.Fatalf("SelectLabels = %v, want a s d", state.SelectLabels)
	}
	if state.PageSize != 5 {
		t.Fatalf("PageSize = %d, want 5", state.PageSize)
	}
	if state.Page != 2 {
		t.Fatalf("Page = %d, want 2", state.Page)
	}
	if state.LastPage {
		t.Fatal("LastPage = true, want false")
	}
	if !strings.Contains(state.Tooltip, "Page: 2") {
		t.Fatalf("Tooltip = %q, want a page indicator", state.Tooltip)
	}

	// A single page does not advertise paging.
	menu.PageNo = 0
	menu.IsLastPage = true
	state = BuildState(true, false, "ni", menu, "luna_pinyin", true)
	if state.Page != 1 || state.LastPage != true {
		t.Fatalf("Page/LastPage = %d/%v, want 1/true", state.Page, state.LastPage)
	}
	if strings.Contains(state.Tooltip, "Page:") {
		t.Fatalf("Tooltip = %q, want no page indicator", state.Tooltip)
	}
}

func TestWriteProducesValidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	w := NewWriter(path)

	if w.Path() != path {
		t.Errorf("Path() = %q, want %q", w.Path(), path)
	}

	state := BuildState(true, false, "ni", Menu{Candidates: []string{"你好"}}, "luna_pinyin", true)
	if err := w.Write(state); err != nil {
		t.Fatalf("Write: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	var parsed State
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("the file is not valid JSON: %v", err)
	}
	if parsed.Text != state.Text || parsed.Class != state.Class {
		t.Errorf("parsed state = %+v, want %+v", parsed, state)
	}

	// The temporary file must not be left behind.
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Error("the temporary file was not removed")
	}
}

func TestBuildStateCarriesCompositionFields(t *testing.T) {
	state := BuildState(true, false, "ni", Menu{Candidates: []string{"你好", "妳好"}}, "luna_pinyin", true)

	if state.Preedit != "ni" {
		t.Errorf("Preedit = %q, want ni", state.Preedit)
	}
	if len(state.Candidates) != 2 || state.Candidates[0] != "你好" {
		t.Errorf("Candidates = %v", state.Candidates)
	}
	if state.Schema != "luna_pinyin" {
		t.Errorf("Schema = %q", state.Schema)
	}
	if state.ASCII {
		t.Error("ASCII = true while composing")
	}
	if !state.Inline {
		t.Error("Inline = false, want true")
	}
}

// TestBuildStateInlineOff makes sure the bar widget learns that the preedit is
// not shown inline, so it renders it itself.
func TestBuildStateInlineOff(t *testing.T) {
	state := BuildState(true, false, "ni", Menu{Candidates: []string{"你好"}}, "luna_pinyin", false)

	if state.Inline {
		t.Error("Inline = true, want false when the inline preedit is disabled")
	}
}

func TestWriteSkipsUnchangedState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	w := NewWriter(path)
	state := BuildState(true, false, "ni", Menu{Candidates: []string{"你好"}}, "luna_pinyin", true)

	if err := w.Write(state); err != nil {
		t.Fatalf("Write: %v", err)
	}

	stamp := time.Unix(1000, 0)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}

	// The poll runs ten times a second; an identical document must not touch
	// the file and wake the Quickshell FileView.
	if err := w.Write(state); err != nil {
		t.Fatalf("second Write: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if !info.ModTime().Equal(stamp) {
		t.Errorf("the unchanged state rewrote the file (mtime %v)", info.ModTime())
	}
}

func TestStateBackendJSON(t *testing.T) {
	state := BuildState(true, false, "ni", Menu{Candidates: []string{"你好"}}, "luna_pinyin", true)
	state.Backend = "x11"
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if !strings.Contains(string(data), `"backend":"x11"`) {
		t.Fatalf("JSON = %s, want backend field", data)
	}
}

func TestStateCaretJSON(t *testing.T) {
	state := BuildState(true, false, "ni", Menu{Candidates: []string{"你好"}}, "luna_pinyin", true)
	state.Backend = "x11"
	state.Caret = true
	state.CaretX, state.CaretY, state.CaretW, state.CaretH = 100, 200, 1, 24
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	for _, field := range []string{`"caret":true`, `"caretX":100`, `"caretY":200`, `"caretH":24`} {
		if !strings.Contains(string(data), field) {
			t.Errorf("JSON = %s, want %s", data, field)
		}
	}
}
