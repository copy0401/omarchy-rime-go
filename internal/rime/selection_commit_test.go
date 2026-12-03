package rime

import "testing"

// With bopomofo's alternative_select_keys (A-J), pressing the select key
// empties the candidate list and leaves the chosen text in the
// composition.  The engine must commit it immediately: leaving it for the
// next keystroke makes the selection look like an extra code stuck to the
// composition (the next bopomofo letter appeared as "人啊ㄖ").
func TestSelectKeyCommitsImmediately(t *testing.T) {
	engine := newTestEngine(t)
	if err := engine.SelectSchema("bopomofo_tw"); err != nil {
		t.Fatalf("SelectSchema: %v", err)
	}

	// Compose ㄖㄚ: b = ㄅ... wait, in the default bopomofo layout b is ㄅ
	// and 8 is ㄚ; the first candidate is "人啊" for this key sequence.
	for _, k := range []uint32{'b', '8'} {
		if _, err := engine.ProcessKey(k, 0); err != nil {
			t.Fatalf("ProcessKey(%q): %v", k, err)
		}
	}

	ctx, err := engine.ProcessKey('A', MaskShift)
	if err != nil {
		t.Fatalf("ProcessKey(Shift+A): %v", err)
	}
	if ctx == nil {
		t.Fatal("the select key was not consumed")
	}

	commit, err := engine.TakeCommit()
	if err != nil {
		t.Fatalf("TakeCommit: %v", err)
	}
	if commit == "" {
		t.Fatal("the selection was not committed immediately")
	}

	ctx, err = engine.GetContext()
	if err != nil {
		t.Fatalf("GetContext: %v", err)
	}
	if ctx.Composition.Preedit != "" || len(ctx.Menu.Candidates) != 0 {
		t.Errorf("composition not empty after the selection: preedit=%q cands=%d",
			ctx.Composition.Preedit, len(ctx.Menu.Candidates))
	}

	// The next key starts a fresh composition, without the selection glued
	// in front of it.
	if _, err := engine.ProcessKey('b', 0); err != nil {
		t.Fatalf("ProcessKey(b): %v", err)
	}
	ctx, err = engine.GetContext()
	if err != nil {
		t.Fatalf("GetContext: %v", err)
	}
	if ctx.Composition.Preedit != "ㄖ" {
		t.Errorf("preedit = %q, want the fresh composition %q", ctx.Composition.Preedit, "ㄖ")
	}
}

// Plain typing must not be committed early: while the candidate list is
// still up, every consumed key just updates the composition.
func TestPlainTypingNotCommittedEarly(t *testing.T) {
	engine := newTestEngine(t)

	for _, k := range []uint32{'b', '8'} {
		ctx, err := engine.ProcessKey(k, 0)
		if err != nil {
			t.Fatalf("ProcessKey(%q): %v", k, err)
		}
		if ctx == nil || len(ctx.Menu.Candidates) == 0 {
			t.Fatalf("key %q: candidates vanished mid-composition", k)
		}
		if commit, _ := engine.TakeCommit(); commit != "" {
			t.Fatalf("key %q committed early: %q", k, commit)
		}
	}
}
