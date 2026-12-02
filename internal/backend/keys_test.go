package backend

import "testing"

func TestIsModifierKeysym(t *testing.T) {
	modifiers := []uint32{
		KeysymShiftL, KeysymShiftR,
		KeysymControlL, KeysymControlR,
		KeysymAltL, KeysymAltR,
		KeysymSuperL, KeysymSuperR,
		KeysymMetaR,
		KeysymCapsLock, KeysymNumLock,
	}
	for _, sym := range modifiers {
		if !IsModifierKeysym(sym) {
			t.Errorf("keysym 0x%x should be a modifier key", sym)
		}
	}

	regular := []uint32{0x20, 'a', 'Z', KeysymReturn, KeysymEscape, KeysymTab, KeysymBackspace}
	for _, sym := range regular {
		if IsModifierKeysym(sym) {
			t.Errorf("keysym 0x%x should not be a modifier key", sym)
		}
	}
}

func TestNormalizeKeysym(t *testing.T) {
	cases := map[uint32]uint32{
		'A':          'a',
		'Z':          'z',
		'a':          'a',
		'1':          '1',
		0x21:         0x21, // exclam
		KeysymReturn: KeysymReturn,
	}

	for in, want := range cases {
		if got := NormalizeKeysym(in); got != want {
			t.Errorf("NormalizeKeysym(0x%x) = 0x%x, want 0x%x", in, got, want)
		}
	}
}

func TestIsToggleShortcut(t *testing.T) {
	if !IsToggleShortcut(KeysymSpace, 1<<2) {
		t.Error("Ctrl+Space should toggle the ASCII mode")
	}
	if IsToggleShortcut(KeysymSpace, 0) {
		t.Error("Space alone must not toggle the ASCII mode")
	}
	if IsToggleShortcut('a', 1<<2) {
		t.Error("Ctrl+a must not toggle the ASCII mode")
	}
}

func TestByteOffset(t *testing.T) {
	const text = "你好世界"

	if got := ByteOffset(text, 0); got != 0 {
		t.Errorf("ByteOffset(0) = %d, want 0", got)
	}
	if got := ByteOffset(text, 1); got != 3 {
		t.Errorf("ByteOffset(1) = %d, want 3", got)
	}
	if got := ByteOffset(text, 2); got != 6 {
		t.Errorf("ByteOffset(2) = %d, want 6", got)
	}
	if got := ByteOffset(text, 4); got != 12 {
		t.Errorf("ByteOffset(4) = %d, want 12", got)
	}
	if got := ByteOffset(text, 99); got != len(text) {
		t.Errorf("ByteOffset(99) = %d, want %d", got, len(text))
	}
	if got := ByteOffset(text, -1); got != 0 {
		t.Errorf("ByteOffset(-1) = %d, want 0", got)
	}
}
