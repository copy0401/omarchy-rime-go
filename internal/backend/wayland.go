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

	// sensitive is true while the focused client asked the input method not
	// to compose (password and PIN fields).  Keys are forwarded verbatim to
	// the client and no preedit or committed text is sent.
	sensitive bool

	// composing mirrors whether Rime currently has a composition.  It is
	// used to clear the composition when the client reports an external
	// change of its surrounding text.
	composing bool

	// surrounding mirrors the surrounding_text the client last reported and
	// contentHint/contentPurpose the last content_type.  They are diagnostic
	// today; the values are needed if delete_surrounding_text gets used for
	// real editing support.
	surrounding    string
	contentHint    uint32
	contentPurpose uint32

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

// Content type values the input method receives from zwp_input_method_v2.
// The input-method protocol reuses the zwp_text_input_v3 enums without
// redefining them, so the values are spelled out here.
const (
	contentHintHiddenText  = 0x40
	contentPurposePassword = 8
	contentPurposePin      = 9

	changeCauseInputMethod = 0
	changeCauseOther       = 1
)

// SensitiveContent reports whether the focused field must not see composed
// text: password and PIN fields, and fields that hide what is typed.
//
// This mirrors fcitx5, which disables the input method when CapabilityFlag
// Password is set (the hidden_text hint or the password/pin purpose).  The
// sensitive_data hint alone is deliberately not enough: it also covers fields
// whose text stays visible.
func SensitiveContent(hint, purpose uint32) bool {
	if purpose == contentPurposePassword || purpose == contentPurposePin {
		return true
	}
	return hint&contentHintHiddenText != 0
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
	b.sensitive = false
	b.composing = false
	b.surrounding = ""
	b.contentHint = 0
	b.contentPurpose = 0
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

// GetCaret returns the current caret position.  Wayland input-method-v2
// does not expose the caret rectangle, so return an invalid position.
func (b *WaylandBackend) GetCaret() CaretPosition {
	return CaretPosition{}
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

// applyContext sends the preedit and the committed text of the Rime
// session to the focused client.
//
// The inline mode decides what the client sees as the preedit:
//   - off:         nothing (the bar widget is the only feedback), which
//     skips the input-method round-trip entirely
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
	b.composing = ctx.Composition.Preedit != ""
	sensitive := b.sensitive
	if b.inlineMode == "" {
		mode = inlinecfg.Composition
	} else {
		mode = b.inlineMode
	}
	b.mu.Unlock()

	// A password field must never display composed text, not even a preview.
	if sensitive {
		mode = inlinecfg.Off
	}

	commit, err := b.engine.TakeCommit()
	if err == nil && commit != "" {
		// A composition was committed: stop the synthetic repeat of the key
		// being held.  Without this the timer kept firing the held key (e.g.
		// Backspace) into the freshly committed text and deleted it right
		// away — the bug that first disabled repeat.  Disarm before sending
		// the commit so no further synthetic press slips through.
		if b.im != nil {
			C.omarchy_im_disarm_repeat(b.im)
		}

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
		// The composition is gone; stop the synthetic repeat so the held key
		// does not keep re-entering input or deleting the field.
		if b.im != nil {
			C.omarchy_im_disarm_repeat(b.im)
		}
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

// onSurroundingText stores the surrounding text reported by the focused
// client.  Rime does not edit the text around the cursor today, so the value
// is only used for diagnostics; it is kept up to date because
// delete_surrounding_text would need it.
func (b *WaylandBackend) onSurroundingText(text string, cursor, anchor uint32) {
	b.mu.Lock()
	b.surrounding = text
	b.mu.Unlock()
	debugLog("surrounding text: %d bytes, cursor=%d anchor=%d\n", len(text), cursor, anchor)
}

// onContentType enables or disables composing for the focused field.
func (b *WaylandBackend) onContentType(hint, purpose uint32) {
	sensitive := SensitiveContent(hint, purpose)

	b.mu.Lock()
	changed := b.sensitive != sensitive
	b.sensitive = sensitive
	b.contentHint = hint
	b.contentPurpose = purpose
	b.mu.Unlock()

	if !changed {
		return
	}

	if sensitive {
		log.Printf("Wayland: password field, composing disabled (hint=0x%x purpose=%d)", hint, purpose)
		// Drop whatever was being composed: it must not be committed into
		// this field and the preedit must disappear from it.
		b.clearComposition()
	} else {
		debugLog("content type: composing enabled (hint=0x%x purpose=%d)\n", hint, purpose)
	}
}

// onTextChangeCause clears the composition when the client reports that
// something other than the input method changed the text around the cursor.
// The protocol asks the input method to drop its preedit in that case; GTK
// also reports it when the text input is enabled or reset.
func (b *WaylandBackend) onTextChangeCause(cause uint32) {
	if cause != changeCauseOther {
		return
	}
	b.clearComposition()
}

// clearComposition discards the current composition without committing it.
func (b *WaylandBackend) clearComposition() {
	b.mu.Lock()
	composing := b.composing
	b.mu.Unlock()
	if !composing {
		return
	}

	ctx, err := b.engine.ClearComposition()
	if err != nil {
		log.Printf("Wayland: clearing the composition failed: %v", err)
		return
	}
	debugLog("composition cleared\n")
	b.applyContext(ctx)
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
	// The content type and surrounding text belong to the text input that
	// just got the focus.  The compositor only resends them when they
	// changed, so start from the defaults.
	b.sensitive = false
	b.surrounding = ""
	b.contentHint = 0
	b.contentPurpose = 0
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

//export omarchyGoSurroundingText
func omarchyGoSurroundingText(text *C.char, cursor, anchor C.uint32_t) {
	b := getWaylandBackend()
	if b == nil {
		return
	}
	b.onSurroundingText(C.GoString(text), uint32(cursor), uint32(anchor))
}

//export omarchyGoContentType
func omarchyGoContentType(hint, purpose C.uint32_t) {
	b := getWaylandBackend()
	if b == nil {
		return
	}
	b.onContentType(uint32(hint), uint32(purpose))
}

//export omarchyGoTextChangeCause
func omarchyGoTextChangeCause(cause C.uint32_t) {
	b := getWaylandBackend()
	if b == nil {
		return
	}
	b.onTextChangeCause(uint32(cause))
}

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
