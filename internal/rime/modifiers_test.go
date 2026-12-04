package rime

import "testing"

// The masks the backends report must match librime's RimeModifier layout
// (librime key_table.h) for Shift, Lock, Control and Alt, and must be
// translated for Super (librime uses kSuperMask 1<<26 instead of the X11
// Mod4 bit 1<<6).  These tests pin the layout: if the constants ever
// change, modifier combos like Ctrl+C or Super+V would silently break.
func TestMaskLayoutMatchesLibrime(t *testing.T) {
	cases := []struct {
		name  string
		mask  uint32
		value uint32
	}{
		{"Shift", MaskShift, 1 << 0},
		{"Lock", MaskLock, 1 << 1},
		{"Control", MaskControl, 1 << 2},
		{"Alt/Mod1", MaskMod1, 1 << 3},
		{"Mod4", MaskMod4, 1 << 6},
		{"Super", MaskSuper, 1 << 26},
		{"Release", MaskRelease, 1 << 30},
	}
	for _, c := range cases {
		if c.mask != c.value {
			t.Errorf("%s mask = %#x, want %#x (librime key_table.h)", c.name, c.mask, c.value)
		}
	}
}

func TestTranslateXMask(t *testing.T) {
	// Mod4 becomes librime's Super bit; everything else is untouched.
	if got := translateXMask(MaskMod4); got != MaskSuper {
		t.Errorf("translateXMask(Mod4) = %#x, want the Super bit %#x", got, MaskSuper)
	}
	if got := translateXMask(MaskMod4 | MaskControl); got != MaskSuper|MaskControl {
		t.Errorf("translateXMask(Mod4|Control) = %#x, want Super|Control", got)
	}
	if got := translateXMask(MaskControl | MaskMod1); got != MaskControl|MaskMod1 {
		t.Errorf("translateXMask(Control|Alt) = %#x, want it unchanged", got)
	}
	if got := translateXMask(0); got != 0 {
		t.Errorf("translateXMask(0) = %#x, want 0", got)
	}
}

// Modifier combos the engine must NOT consume: the backends forward them
// to the focused client, so client shortcuts keep working while typing
// Chinese.  This runs against the real librime engine.
func TestProcessKeyModifierCombosForwarded(t *testing.T) {
	engine := newTestEngine(t)

	cases := []struct {
		label string
		key   uint32
		mask  uint32
	}{
		{"Ctrl+C", 'c', MaskControl},
		{"Alt+Left", 0xff51, MaskMod1}, // Left
		{"Ctrl+BackSpace", 0xff08, MaskControl},
		{"Super+C", 'c', MaskMod4},
		{"Super+Tab", 0xff09, MaskMod4},
		{"Ctrl+Alt+X", 'x', MaskControl | MaskMod1},
	}
	for _, c := range cases {
		if _, err := engine.ClearComposition(); err != nil {
			t.Fatalf("ClearComposition: %v", err)
		}
		ctx, err := engine.ProcessKey(c.key, c.mask)
		if err != nil {
			t.Fatalf("ProcessKey(%s): %v", c.label, err)
		}
		engine.TakeCommit() // drain any commit so the next case starts clean
		if ctx != nil {
			t.Errorf("%s was consumed by the engine; it must be forwarded to the client", c.label)
		}
	}
}

// Shift plus a letter opens the recognizer's uppercase pattern (Rime
// composes the latin text instead of committing it right away): the Shift
// mask has to reach the engine for this to happen.
func TestProcessKeyShiftEntersUppercasePattern(t *testing.T) {
	engine := newTestEngine(t)

	ctx, err := engine.ProcessKey('a', MaskShift)
	if err != nil {
		t.Fatalf("ProcessKey(Shift+a): %v", err)
	}
	if ctx == nil {
		t.Fatal("Shift+a was not consumed; the Shift mask did not reach the engine")
	}

	// Cleanup so the shared user directory is left alone.
	engine.ClearComposition()
	engine.TakeCommit()
}
