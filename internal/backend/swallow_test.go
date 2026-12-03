package backend

import "testing"

func TestSwallowedKeysTrackMultiplePresses(t *testing.T) {
	var keys swallowedKeys

	keys.remember(30) // Ctrl+Space, for example
	keys.remember(14) // Backspace pressed while Space is still held
	keys.remember(14) // auto-repeat must not need multiple releases

	if !keys.consumeRelease(30) {
		t.Fatal("the release of the first swallowed key was not consumed")
	}
	if !keys.consumeRelease(14) {
		t.Fatal("the release of the second swallowed key was not consumed")
	}
	if keys.consumeRelease(14) {
		t.Fatal("one press must not swallow two releases")
	}
	if keys.consumeRelease(31) {
		t.Fatal("the release of a key that was never swallowed must be forwarded")
	}
}

func TestSwallowedKeysResetOnFocusLoss(t *testing.T) {
	var keys swallowedKeys
	keys.remember(30)
	keys.remember(14)
	keys.reset()

	if keys.consumeRelease(30) || keys.consumeRelease(14) {
		t.Fatal("a release after a focus change must not use stale presses")
	}
}

func TestSwallowedKeysZeroValue(t *testing.T) {
	var keys swallowedKeys
	if keys.consumeRelease(30) {
		t.Fatal("an empty tracker must not swallow a release")
	}
	keys.reset() // Resetting an unused tracker is valid.
}
