package waybar

import "testing"

func TestBuildStateNotReady(t *testing.T) {
	state := BuildState(false, false, "", nil, "")

	if state.Text != "…" {
		t.Errorf("Text = %q, want %q", state.Text, "…")
	}
	if state.Class != "error" {
		t.Errorf("Class = %q, want %q", state.Class, "error")
	}
}

func TestBuildStateASCII(t *testing.T) {
	state := BuildState(true, true, "", nil, "luna_pinyin")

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
	state := BuildState(true, false, "", nil, "luna_pinyin")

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
	state := BuildState(true, false, "ni", []string{"你好", "妳好", "逆號"}, "luna_pinyin")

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
	state := BuildState(true, false, "ni", nil, "luna_pinyin")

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
