// Package backend implements the input method backends for Wayland and X11.
package backend

/*
#cgo pkg-config: wayland-client xkbcommon
#cgo CFLAGS: -I${SRCDIR}
#include <stdlib.h>
#include "wayland_c.h"
*/
import "C"

import (
	"log"
)

// handleKey processes one key event of the grabbed keyboard.
func (b *WaylandBackend) handleKey(serial, tm, keycode, state uint32) {
	pressed := state&1 != 0

	if !pressed {
		// The release of a key that Rime consumed must not reach the
		// client, otherwise the client would see an unmatched release.
		b.mu.Lock()
		drop := b.swallowed.consumeRelease(keycode)
		b.mu.Unlock()

		if drop {
			return
		}
		C.omarchy_im_forward_key(b.im, C.uint32_t(tm), C.uint32_t(keycode), C.uint32_t(state))
		return
	}

	var mask C.uint32_t
	sym := uint32(C.omarchy_im_keysym(b.im, C.uint32_t(keycode), &mask))
	if sym == 0 {
		// No keymap yet, the event cannot be translated.
		return
	}

	debugLog("key code=%d sym=0x%x mask=0x%x\n", keycode, sym, uint32(mask))

	if IsModifierKeysym(sym) {
		C.omarchy_im_set_repeat_consumed(b.im, C.uint32_t(keycode), 0)
		b.forgetSwallowed(keycode)
		C.omarchy_im_forward_key(b.im, C.uint32_t(tm), C.uint32_t(keycode), C.uint32_t(state))
		return
	}

	// Password and PIN fields must receive the keys verbatim: composing
	// there would swallow the input until a candidate is picked, and the
	// preedit would show what is supposed to stay hidden.
	b.mu.Lock()
	sensitive := b.sensitive
	b.mu.Unlock()

	if sensitive {
		debugLog("key code=%d forwarded unchanged in a sensitive field\n", keycode)
		C.omarchy_im_set_repeat_consumed(b.im, C.uint32_t(keycode), 0)
		b.forgetSwallowed(keycode)
		C.omarchy_im_forward_key(b.im, C.uint32_t(tm), C.uint32_t(keycode), C.uint32_t(state))
		return
	}

	if IsToggleShortcut(sym, uint32(mask)) {
		C.omarchy_im_set_repeat_consumed(b.im, C.uint32_t(keycode), 0)
		b.toggleASCII()
		b.rememberSwallowed(keycode)
		return
	}

	ctx, err := b.engine.ProcessKey(sym, uint32(mask))
	if err != nil {
		log.Printf("Wayland: processing the key failed: %v", err)
		return
	}

	if ctx == nil {
		// Rime did not consume the key, hand it over to the client.
		debugLog("key not consumed, forwarding it\n")
		b.logEngineState()
		// The client repeats forwarded keys itself; do not double them.
		C.omarchy_im_set_repeat_consumed(b.im, C.uint32_t(keycode), 0)
		b.forgetSwallowed(keycode)
		C.omarchy_im_forward_key(b.im, C.uint32_t(tm), C.uint32_t(keycode), C.uint32_t(state))
		return
	}

	debugLog("key consumed, preedit=%q commit=%q\n", ctx.Composition.Preedit, ctx.Commit)
	// The compositor does not repeat keys into a keyboard grab, so holding
	// Backspace (and the arrows) has to repeat through the synthetic timer
	// in the C layer.  Arm it here.  The timer is disarmed whenever a
	// composition is committed or cleared (applyContext), so it does not
	// keep deleting freshly committed text as it used to before the repeat
	// was temporarily disabled.
	C.omarchy_im_set_repeat_consumed(b.im, C.uint32_t(keycode), 1)
	b.rememberSwallowed(keycode)
	b.applyContext(ctx)
}

// logEngineState writes the state of the Rime session to the log.  It helps
// to find out why a key was not consumed by the engine.
func (b *WaylandBackend) logEngineState() {
	status, err := b.engine.GetStatus()
	if err != nil {
		debugLog("the state of the engine is unknown: %v\n", err)
		return
	}

	debugLog("engine state: schema=%s ascii=%v disabled=%v composing=%v\n",
		status.SchemaID, status.IsASCIIMode, status.IsDisabled, status.IsComposing)
}

// rememberSwallowed remembers that the release of keycode must not be
// forwarded to the client.
func (b *WaylandBackend) rememberSwallowed(keycode uint32) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.swallowed.remember(keycode)
}

// forgetSwallowed makes sure the release of keycode is forwarded once the
// press itself was handed to the client.
func (b *WaylandBackend) forgetSwallowed(keycode uint32) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.swallowed.forget(keycode)
}
