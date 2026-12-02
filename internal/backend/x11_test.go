package backend

import "testing"

func TestCharacterOffset(t *testing.T) {
	const text = "你好世界"

	if got := characterOffset(text, 0); got != 0 {
		t.Errorf("characterOffset(0) = %d, want 0", got)
	}
	if got := characterOffset(text, 3); got != 1 {
		t.Errorf("characterOffset(3) = %d, want 1", got)
	}
	if got := characterOffset(text, 6); got != 2 {
		t.Errorf("characterOffset(6) = %d, want 2", got)
	}
	if got := characterOffset(text, len(text)); got != 4 {
		t.Errorf("characterOffset(%d) = %d, want 4", len(text), got)
	}
	if got := characterOffset(text, 99); got != 4 {
		t.Errorf("characterOffset(99) = %d, want 4", got)
	}
	if got := characterOffset(text, -1); got != 0 {
		t.Errorf("characterOffset(-1) = %d, want 0", got)
	}
}

func TestCharacterOffsetAscii(t *testing.T) {
	const text = "ni hao"

	if got := characterOffset(text, 2); got != 2 {
		t.Errorf("characterOffset(2) = %d, want 2", got)
	}
	if got := characterOffset(text, 5); got != 5 {
		t.Errorf("characterOffset(5) = %d, want 5", got)
	}
}
