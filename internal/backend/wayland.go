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
	"errors"
	"log"
	"os"
	"sync"
	"time"
	"unsafe"

	"github.com/omarchy/omarchy-rime-go/internal/inlinecfg"
	"github.com/omarchy/omarchy-rime-go/internal/rime"
)

// WaylandBackend implements the Wayland input-method-v2 protocol.
//
// The compositor routes the keyboard of a focused text input to the input
// method.  Keys that Rime consumes update the preedit (or commit text) of
// the focused client, every other key is replayed through a virtual
// keyboard so that the client still behaves normally.
type WaylandBackend struct {
	engine *rime.Engine
	im     *C.omarchy_rime_im

	stop     chan struct{}
	stopped  chan struct{}
	stopOnce sync.Once

	mu            sync.Mutex
	active        bool
	havePreedit   bool
	swallowed     swallowedKeys
	schemaName    string
	unavailable   bool
	pendingCommit string

	// inlineMode controls what the focused client sees as the preedit:
	// off (nothing), composition (the raw input code) or preview (the
	// converted text).  See internal/inlinecfg.
	inlineMode string
}

// The protocol callbacks are plain C functions, so the backend instance is
// kept in a package level variable.  Only one input method can be active
// per seat anyway.
var (
	waylandBackendMu sync.Mutex
	waylandBackend   *WaylandBackend
)

// debugLog writes a diagnostic message when OMARCHY_RIME_DEBUG is set.
func debugLog(format string, args ...any) {
	if !debugEnabled {
		return
	}
	log.Printf("[wl] "+format, args...)
}

var debugEnabled = os.Getenv("OMARCHY_RIME_DEBUG") != ""

func setWaylandBackend(b *WaylandBackend) {
	waylandBackendMu.Lock()
	defer waylandBackendMu.Unlock()
	waylandBackend = b
}

func getWaylandBackend() *WaylandBackend {
	waylandBackendMu.Lock()
	defer waylandBackendMu.Unlock()
	return waylandBackend
}

// NewWaylandBackend connects to the Wayland display and binds the input
// method globals.
func NewWaylandBackend(engine *rime.Engine) (*WaylandBackend, error) {
	if os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("WAYLAND_SOCKET") == "" {
		return nil, errors.New("no Wayland display available")
	}

	im := C.omarchy_im_connect()
	if im == nil {
		return nil, errors.New("failed to connect to the Wayland display")
	}

	b := &WaylandBackend{
		engine:  engine,
		im:      im,
		stop:    make(chan struct{}),
		stopped: make(chan struct{}),
	}

	setWaylandBackend(b)
	return b, nil
}

// Start runs the Wayland event loop in the background.
func (b *WaylandBackend) Start() error {
	go b.loop()
	log.Println("Wayland backend started (input-method-v2)")
	return nil
}

func (b *WaylandBackend) loop() {
	defer close(b.stopped)

	for {
		select {
		case <-b.stop:
			return
		default:
		}

		// Commits that did not originate from a key event (a candidate
		// clicked in the Quickshell bar) are queued by CommitText and sent
		// here: libwayland is not thread-safe, so only this loop may talk
		// to the compositor.
		b.sendPendingCommit()

		// Make sure every request reached the compositor.
		C.omarchy_im_flush(b.im)

		ready := C.omarchy_im_poll(b.im, 100)
		if ready < 0 {
			log.Println("Wayland: the connection to the compositor was lost")
			if !b.reconnect() {
				return
			}
		}
	}
}

// reconnect drops the broken Wayland connection and opens a new one.  It
// returns false when the backend is stopped while waiting.  libwayland is not
// thread-safe, so this runs on the event loop goroutine.
//
// Without this a single protocol error (for example the compositor dropping
// the connection) left the daemon running with its X11 backend only: Wayland
// clients silently had no input method until the service was restarted.
func (b *WaylandBackend) reconnect() bool {
	if b.im != nil {
		C.omarchy_im_disconnect(b.im)
		b.im = nil
	}

	// The per-connection state died with the connection.
	b.mu.Lock()
	b.active = false
	b.havePreedit = false
	b.swallowed.reset()
	b.unavailable = false
	b.pendingCommit = ""
	b.mu.Unlock()

	delay := 500 * time.Millisecond
	for {
		select {
		case <-b.stop:
			return false
		case <-time.After(delay):
		}

		im := C.omarchy_im_connect()
		if im != nil {
			b.im = im
			log.Println("Wayland: reconnected to the compositor")
			return true
		}

		log.Printf("Wayland: reconnecting to the compositor failed, retrying in %s", delay)
		delay *= 2
		if delay > 10*time.Second {
			delay = 10 * time.Second
		}
	}
}

// sendPendingCommit delivers a queued commit to the focused client.  It runs
// on the event loop goroutine only.
func (b *WaylandBackend) sendPendingCommit() {
	b.mu.Lock()
	text := b.pendingCommit
	b.pendingCommit = ""
	active := b.active
	havePreedit := b.havePreedit
	b.havePreedit = false
	b.mu.Unlock()

	if text == "" || b.im == nil || !active {
		return
	}

	if havePreedit {
		empty := C.CString("")
		C.omarchy_im_set_preedit(b.im, empty, 0, 0)
		C.free(unsafe.Pointer(empty))
	}

	c := C.CString(text)
	C.omarchy_im_commit_text(b.im, c)
	C.free(unsafe.Pointer(c))
	C.omarchy_im_flush(b.im)
}

// CommitText queues text for the client that currently has the text input
// enabled.  Used for commits that did not come from a key event, e.g. a
// candidate clicked in the Quickshell bar; the event loop sends it within
// 100 ms.  When no client holds the text input, the text is dropped.
func (b *WaylandBackend) CommitText(text string) {
	b.mu.Lock()
	b.pendingCommit = text
	b.mu.Unlock()
}

// Stop tears the Wayland connection down.
func (b *WaylandBackend) Stop() error {
	b.stopOnce.Do(func() { close(b.stop) })
	<-b.stopped

	setWaylandBackend(nil)

	if b.im != nil {
		C.omarchy_im_disconnect(b.im)
		b.im = nil
	}
	return nil
}

// SetSchemaName updates the current schema name.
func (b *WaylandBackend) SetSchemaName(name string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.schemaName = name
}

// IsActive reports whether a text input currently uses the input method.
func (b *WaylandBackend) IsActive() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.active
}

// IsAvailable reports whether this process owns the seat's input method.
// Another input method (usually a restarted fcitx5) can take the seat away;
// the backend then retries in the background until the seat is free again.
func (b *WaylandBackend) IsAvailable() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return !b.unavailable
}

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
		C.omarchy_im_forward_key(b.im, C.uint32_t(tm), C.uint32_t(keycode), C.uint32_t(state))
		return
	}

	debugLog("key consumed, preedit=%q commit=%q\n", ctx.Composition.Preedit, ctx.Commit)
	// The compositor does not repeat keys into a keyboard grab, so holding
	// Backspace (and the arrows) used to repeat through the synthetic
	// repeat timer below.  That timer kept firing around commits and
	// freshly typed input was deleted right away, so the synthetic repeat
	// is disabled for now: holding a key deletes one code per press.
	// To bring repeat back, arm the timer here with set_repeat_consumed(1).
	C.omarchy_im_set_repeat_consumed(b.im, C.uint32_t(keycode), 0)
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

// applyContext sends the preedit and the committed text of the Rime
// session to the focused client.
//
// The inline mode decides what the client sees as the preedit:
//   - off:         nothing (the bar widget is the only feedback), which
//                  skips the input-method round-trip entirely
//   - composition: the raw input code (bopomofo glyphs)
//   - preview:     the converted text preview
func (b *WaylandBackend) applyContext(ctx *rime.Context) {
	if ctx == nil {
		return
	}

	// Force inline mode from config to ensure we always use the current setting,
	// even if SetInlineMode was just called.
	mode := inlinecfg.Off
	b.mu.Lock()
	if b.inlineMode == "" {
		mode = inlinecfg.Composition
	} else {
		mode = b.inlineMode
	}
	b.mu.Unlock()

	commit, err := b.engine.TakeCommit()
	if err == nil && commit != "" {
		text := C.CString(commit)
		C.omarchy_im_commit_text(b.im, text)
		C.free(unsafe.Pointer(text))

		b.mu.Lock()
		havePreedit := b.havePreedit
		b.havePreedit = false
		b.mu.Unlock()

		if havePreedit && mode != inlinecfg.Off {
			empty := C.CString("")
			C.omarchy_im_set_preedit(b.im, empty, 0, 0)
			C.free(unsafe.Pointer(empty))
		}
		return
	}

	preedit := ctx.Composition.Preedit
	if mode == inlinecfg.Preview && ctx.Commit != "" {
		preedit = ctx.Commit
	}

	// The composition is empty: the focused client must not show any
	// leftover preedit or preview text, regardless of the mode.  Send an
	// explicit empty preedit whenever we previously showed something, or
	// whenever the mode would render text, to force a client-side refresh.
	//
	// We use the *composition* preedit to decide emptiness, not the
	// rendered preview, because in Preview mode ctx.Commit can keep a stale
	// non-empty value after Backspace empties the composition.  Using that
	// stale value here would re-render leftover text instead of clearing it.
	if ctx.Composition.Preedit == "" {
		b.mu.Lock()
		prev := b.havePreedit
		b.havePreedit = false
		b.mu.Unlock()

		if prev || mode != inlinecfg.Off {
			empty := C.CString("")
			C.omarchy_im_set_preedit(b.im, empty, 0, 0)
			C.free(unsafe.Pointer(empty))
		}
		return
	}

	// Mode is Off with a non-empty composition: the preedit lives only on
	// the bar widget, the client must not see it.  If we previously showed
	// inline text, clear it now.
	if mode == inlinecfg.Off {
		b.mu.Lock()
		prev := b.havePreedit
		b.havePreedit = false
		b.mu.Unlock()

		if prev {
			empty := C.CString("")
			C.omarchy_im_set_preedit(b.im, empty, 0, 0)
			C.free(unsafe.Pointer(empty))
		}
		return
	}

	cursor := ByteOffset(preedit, ctx.Composition.CursorPos)
	text := C.CString(preedit)
	C.omarchy_im_set_preedit(b.im, text, C.int32_t(cursor), C.int32_t(cursor))
	C.free(unsafe.Pointer(text))

	b.mu.Lock()
	b.havePreedit = true
	b.mu.Unlock()
}

// inlineMode reports what the focused client sees as the preedit.
//
// SetInlineMode selects what the focused client sees as the preedit
// (inlinecfg.Off, Composition or Preview).
func (b *WaylandBackend) SetInlineMode(mode string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.inlineMode = inlinecfg.Normalize(mode)
}

// SetInline enables or disables the inline preedit in the focused client.
// Kept for the --no-inline flag; SetInlineMode is the general form.
func (b *WaylandBackend) SetInline(enabled bool) {
	if enabled {
		b.SetInlineMode(inlinecfg.Composition)
	} else {
		b.SetInlineMode(inlinecfg.Off)
	}
}

// toggleASCII switches between the Chinese and the ASCII mode.
func (b *WaylandBackend) toggleASCII() {
	ascii, err := b.engine.ToggleASCII()
	if err != nil {
		log.Printf("Wayland: switching the ASCII mode failed: %v", err)
		return
	}

	if ascii {
		log.Println("Wayland: ASCII mode")
		// Clear the composition when entering ASCII mode.  Clearing the
		// composition empties the inline preedit, and applyContext forces a
		// client-side refresh so no leftover inline text remains.  The inline
		// mode itself is left untouched so switching back to Chinese restores
		// the previous behavior.
		ctx, err := b.engine.ClearComposition()
		if err != nil {
			log.Printf("Wayland: clearing composition failed: %v", err)
		}
		b.applyContext(ctx)
	} else {
		log.Println("Wayland: Chinese mode")
	}
}

// ---------------------------------------------------------------------
// Protocol callbacks (called from the C side)
// ---------------------------------------------------------------------

//export omarchyGoActivate
func omarchyGoActivate() {
	b := getWaylandBackend()
	if b == nil {
		return
	}

	b.mu.Lock()
	b.active = true
	wasUnavailable := b.unavailable
	b.unavailable = false
	b.mu.Unlock()

	if wasUnavailable {
		log.Println("Wayland: the input method is available again")
	}
	log.Println("Wayland: the input method was activated")
}

//export omarchyGoDeactivate
func omarchyGoDeactivate() {
	b := getWaylandBackend()
	if b == nil {
		return
	}
	b.mu.Lock()
	b.active = false
	havePreedit := b.havePreedit
	b.havePreedit = false
	b.swallowed.reset()
	b.mu.Unlock()

	if havePreedit && b.im != nil {
		empty := C.CString("")
		C.omarchy_im_set_preedit(b.im, empty, 0, 0)
		C.free(unsafe.Pointer(empty))
	}
	log.Println("Wayland: the input method was deactivated")
}

//export omarchyGoDone
func omarchyGoDone() {}

//export omarchyGoUnavailable
func omarchyGoUnavailable() {
	b := getWaylandBackend()
	if b == nil {
		return
	}

	b.mu.Lock()
	b.active = false
	havePreedit := b.havePreedit
	b.havePreedit = false
	b.swallowed.reset()
	wasUnavailable := b.unavailable
	b.unavailable = true
	b.mu.Unlock()

	if havePreedit && b.im != nil {
		empty := C.CString("")
		C.omarchy_im_set_preedit(b.im, empty, 0, 0)
		C.free(unsafe.Pointer(empty))
	}

	// The compositor refuses a second input method, the backend retries
	// with a growing delay.  Only the change of the state is logged, the
	// retries would fill the log otherwise.
	if !wasUnavailable {
		log.Println("Wayland: the input method became unavailable, retrying")
	}
}

//export omarchyGoKey
func omarchyGoKey(serial, tm, key, state C.uint32_t) {
	b := getWaylandBackend()
	if b == nil || b.im == nil {
		return
	}
	b.handleKey(uint32(serial), uint32(tm), uint32(key), uint32(state))
}

//export omarchyGoModifiers
func omarchyGoModifiers(depressed, latched, locked, group C.uint32_t) {}

//export omarchyGoError
func omarchyGoError(message *C.char) {
	if message == nil {
		return
	}
	log.Printf("Wayland: %s", C.GoString(message))
}
