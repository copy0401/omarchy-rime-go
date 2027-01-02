// Package backend implements the input method backends for Wayland and X11.
package backend

/*
#cgo pkg-config: xcb-imdkit xcb-util xkbcommon-x11
#cgo CFLAGS: -I${SRCDIR}
#include <stdlib.h>
#include "x11_c.h"
*/
import "C"

import (
	"errors"
	"log"
	"os"
	"sync"
	"unicode/utf8"
	"unsafe"

	"github.com/omarchy/omarchy-rime-go/internal/inlinecfg"
	"github.com/omarchy/omarchy-rime-go/internal/rime"
)

// X11ServerName is the name of the XIM server.  It has to match the
// XMODIFIERS variable of the clients: XMODIFIERS=@im=omarchy-rime
const X11ServerName = "omarchy-rime"

// X11Backend implements the XIM protocol for X11 and Xwayland clients.
//
// The client sends every key event to the input method server.  Keys that
// Rime consumes update the preedit (or commit text) of the client, every
// other key is sent back to the client so that it behaves normally.
type X11Backend struct {
	engine *rime.Engine
	x11    *C.omarchy_rime_x11

	stop     chan struct{}
	stopped  chan struct{}
	stopOnce sync.Once

	mu            sync.Mutex
	active        bool
	havePreedit   bool
	swallowed     swallowedKeys
	schemaName    string
	pendingCommit string
	caret         CaretPosition

	// inlineMode controls what the focused client sees as the preedit:
	// off, composition (the raw input code) or preview.  See internal/inlinecfg.
	inlineMode string
}

// The protocol callbacks are plain C functions, so the backend instance is
// kept in a package level variable.  Only one XIM server can own the server
// name anyway.
var (
	x11BackendMu sync.Mutex
	x11Backend   *X11Backend
)

func setX11Backend(b *X11Backend) {
	x11BackendMu.Lock()
	defer x11BackendMu.Unlock()
	x11Backend = b
}

func getX11Backend() *X11Backend {
	x11BackendMu.Lock()
	defer x11BackendMu.Unlock()
	return x11Backend
}

// NewX11Backend connects to the X server and registers the XIM server.
func NewX11Backend(engine *rime.Engine) (*X11Backend, error) {
	if os.Getenv("DISPLAY") == "" {
		return nil, errors.New("no X11 display available")
	}

	name := C.CString(X11ServerName)
	defer C.free(unsafe.Pointer(name))

	x11 := C.omarchy_x11_connect(name)
	if x11 == nil {
		return nil, errors.New("failed to register the XIM server")
	}

	b := &X11Backend{
		engine:  engine,
		x11:     x11,
		stop:    make(chan struct{}),
		stopped: make(chan struct{}),
	}

	setX11Backend(b)
	return b, nil
}

// Start runs the X11 event loop in the background.
func (b *X11Backend) Start() error {
	go b.loop()
	log.Printf("X11 backend started (XIM server %q)", X11ServerName)
	return nil
}

func (b *X11Backend) loop() {
	defer close(b.stopped)

	for {
		select {
		case <-b.stop:
			return
		default:
		}

		// Commits that did not originate from a key event (a candidate
		// clicked in the Quickshell bar) are queued by CommitText and sent
		// here: the X connection is used by this loop only.
		b.sendPendingCommit()

		ready := C.omarchy_x11_poll(b.x11, 100)
		if ready < 0 {
			log.Println("X11: the connection to the X server was lost")
			return
		}
		b.cacheCaret()
	}
}

// cacheCaret copies the caret position cached in the C layer into the Go
// struct.  It runs on the X11 event loop goroutine, the only goroutine that
// touches the X connection.
func (b *X11Backend) cacheCaret() {
	if b.x11 == nil {
		return
	}
	var x, y, w, h C.int32_t
	valid := C.omarchy_x11_get_caret(b.x11, &x, &y, &w, &h) != 0
	b.mu.Lock()
	if valid {
		b.caret = CaretPosition{X: int32(x), Y: int32(y), W: int32(w), H: int32(h), Valid: true}
	} else {
		b.caret = CaretPosition{}
	}
	b.mu.Unlock()
}

// sendPendingCommit delivers a queued commit to the client that holds the XIM
// focus.  It runs on the event loop goroutine only.
func (b *X11Backend) sendPendingCommit() {
	b.mu.Lock()
	text := b.pendingCommit
	b.pendingCommit = ""
	b.mu.Unlock()

	if text == "" || b.x11 == nil {
		return
	}

	c := C.CString(text)
	C.omarchy_x11_commit(b.x11, c)
	C.free(unsafe.Pointer(c))
}

// CommitText queues text for the client that holds the XIM focus.  Used for
// commits that did not come from a key event, e.g. a candidate clicked in the
// Quickshell bar; the event loop sends it within 100 ms.
func (b *X11Backend) CommitText(text string) {
	b.mu.Lock()
	b.pendingCommit = text
	b.mu.Unlock()
}

// Stop tears the X11 connection down.
func (b *X11Backend) Stop() error {
	b.stopOnce.Do(func() { close(b.stop) })
	<-b.stopped

	setX11Backend(nil)

	if b.x11 != nil {
		C.omarchy_x11_disconnect(b.x11)
		b.x11 = nil
	}
	return nil
}

// SetSchemaName updates the current schema name.
func (b *X11Backend) SetSchemaName(name string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.schemaName = name
}

// IsActive reports whether a client currently uses the input method.
func (b *X11Backend) IsActive() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.active
}

// GetCaret returns the focused input context's caret position in X root
// coordinates.  The caret-mode candidate card on X11 is drawn by the
// Quickshell widget at this position.
func (b *X11Backend) GetCaret() CaretPosition {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.caret
}

// IsAvailable reports whether the XIM server is still connected to the
// X server.
func (b *X11Backend) IsAvailable() bool {
	select {
	case <-b.stopped:
		return false
	default:
		return true
	}
}

// handleKey processes one key event of the XIM client.
//
// Swallowed keys are tracked by keycode, not by keysym: the keysym of a
// release depends on the modifiers still held (press Shift+a and let go of
// Shift first, and the release arrives as a different keysym), which would
// leave the remembered entry unmatched and forward a release without a
// press.  The keycode is the hardware key and stable across modifiers.
func (b *X11Backend) handleKey(sym, mask, keycode uint32, pressed bool) {
	if !pressed {
		// The release of a key that Rime consumed must not reach the
		// client, otherwise the client would see an unmatched release.
		b.mu.Lock()
		drop := b.swallowed.consumeRelease(keycode)
		b.mu.Unlock()

		if drop {
			return
		}
		C.omarchy_x11_forward_key(b.x11)
		return
	}

	debugLog("X11 key code=%d sym=0x%x mask=0x%x\n", keycode, sym, mask)

	if IsModifierKeysym(sym) {
		b.forgetSwallowed(keycode)
		C.omarchy_x11_forward_key(b.x11)
		return
	}

	if IsToggleShortcut(sym, mask) {
		b.toggleASCII()
		b.rememberSwallowed(keycode)
		return
	}

	ctx, err := b.engine.ProcessKey(sym, mask)
	if err != nil {
		log.Printf("X11: processing the key failed: %v", err)
		return
	}

	if ctx == nil {
		// Rime did not consume the key, hand it over to the client.
		debugLog("X11 key not consumed, forwarding it\n")
		b.forgetSwallowed(keycode)
		C.omarchy_x11_forward_key(b.x11)
		return
	}

	debugLog("X11 key consumed, preedit=%q commit=%q\n", ctx.Composition.Preedit, ctx.Commit)
	b.rememberSwallowed(keycode)
	b.applyContext(ctx)
}

// rememberSwallowed remembers that the release of the key (by keycode) must
// not be forwarded to the client.
func (b *X11Backend) rememberSwallowed(keycode uint32) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.swallowed.remember(keycode)
}

// forgetSwallowed makes sure the release of keycode is forwarded once the
// press itself was handed to the client.
func (b *X11Backend) forgetSwallowed(keycode uint32) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.swallowed.forget(keycode)
}

// applyContext sends the preedit and the committed text of the Rime
// session to the focused client.
//
// When the inline preedit is disabled the client only ever receives committed
// text.  The typed preedit is rendered on the bar widget instead, so the
// client round-trip (and its latency) is skipped for every keystroke.
func (b *X11Backend) applyContext(ctx *rime.Context) {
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
		C.omarchy_x11_commit(b.x11, text)
		C.free(unsafe.Pointer(text))

		b.mu.Lock()
		havePreedit := b.havePreedit
		b.havePreedit = false
		b.mu.Unlock()

		if havePreedit && mode != inlinecfg.Off {
			empty := C.CString("")
			C.omarchy_x11_set_preedit(b.x11, empty, 0)
			C.free(unsafe.Pointer(empty))
		}
		return
	}

	preedit := ctx.Composition.Preedit
	if mode == inlinecfg.Preview && ctx.Commit != "" {
		preedit = ctx.Commit
	}

	// The composition is empty: the focused client must not show any leftover
	// preedit or preview text, regardless of the mode.  Send an explicit empty
	// preedit whenever we previously showed something, or whenever the mode
	// would render text, to force a client-side refresh.
	//
	// We use the *composition* preedit to decide emptiness, not the rendered
	// preview, because in Preview mode ctx.Commit can keep a stale non-empty
	// value after Backspace empties the composition.
	if ctx.Composition.Preedit == "" {
		b.mu.Lock()
		prev := b.havePreedit
		b.havePreedit = false
		b.mu.Unlock()

		if prev || mode != inlinecfg.Off {
			empty := C.CString("")
			C.omarchy_x11_set_preedit(b.x11, empty, 0)
			C.free(unsafe.Pointer(empty))
		}
		return
	}

	// Mode is Off with a non-empty composition: the preedit lives only on the
	// bar widget, the client must not see it.  If we previously showed inline
	// text, clear it now.
	if mode == inlinecfg.Off {
		b.mu.Lock()
		prev := b.havePreedit
		b.havePreedit = false
		b.mu.Unlock()

		if prev {
			empty := C.CString("")
			C.omarchy_x11_set_preedit(b.x11, empty, 0)
			C.free(unsafe.Pointer(empty))
		}
		return
	}

	text := C.CString(preedit)
	C.omarchy_x11_set_preedit(b.x11, text, C.uint32_t(characterOffset(preedit, ctx.Composition.CursorPos)))
	C.free(unsafe.Pointer(text))

	b.mu.Lock()
	b.havePreedit = true
	b.mu.Unlock()
}

// SetInlineMode selects what the focused client sees as the preedit
// (inlinecfg.Off, Composition or Preview).
func (b *X11Backend) SetInlineMode(mode string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.inlineMode = inlinecfg.Normalize(mode)
}

// SetInline enables or disables the inline preedit in the focused client.
// Kept for the --no-inline flag; SetInlineMode is the general form.
func (b *X11Backend) SetInline(enabled bool) {
	if enabled {
		b.SetInlineMode(inlinecfg.Composition)
	} else {
		b.SetInlineMode(inlinecfg.Off)
	}
}

// characterOffset converts a byte offset in a UTF-8 string into the number
// of characters before it.  The XIM protocol counts the position of the
// cursor in characters, Rime counts it in bytes.
func characterOffset(text string, byteOffset int) int {
	if byteOffset <= 0 {
		return 0
	}
	if byteOffset > len(text) {
		byteOffset = len(text)
	}

	count := 0
	for i := 0; i < byteOffset; {
		_, size := utf8.DecodeRuneInString(text[i:])
		if size == 0 {
			break
		}
		i += size
		count++
	}
	return count
}

// toggleASCII switches between the Chinese and the ASCII mode.
func (b *X11Backend) toggleASCII() {
	ascii, err := b.engine.ToggleASCII()
	if err != nil {
		log.Printf("X11: switching the ASCII mode failed: %v", err)
		return
	}

	if ascii {
		log.Println("X11: ASCII mode")
		// Clear the composition when entering ASCII mode.  Clearing the
		// composition empties the inline preedit, and applyContext forces a
		// client-side refresh so no leftover inline text remains.  The inline
		// mode itself is left untouched so switching back to Chinese restores
		// the previous behavior.
		ctx, err := b.engine.ClearComposition()
		if err != nil {
			log.Printf("X11: clearing composition failed: %v", err)
		}
		b.applyContext(ctx)
	} else {
		log.Println("X11: Chinese mode")
	}
}

// ---------------------------------------------------------------------
// Protocol callbacks (called from the C side)
// ---------------------------------------------------------------------

//export omarchyGoX11Key
func omarchyGoX11Key(keysym, mask, keycode C.uint32_t, pressed C.int) {
	b := getX11Backend()
	if b == nil || b.x11 == nil {
		return
	}
	b.handleKey(uint32(keysym), uint32(mask), uint32(keycode), pressed != 0)
}

//export omarchyGoX11Focus
func omarchyGoX11Focus(focused C.int) {
	b := getX11Backend()
	if b == nil {
		return
	}

	b.mu.Lock()
	b.active = focused != 0
	havePreedit := b.havePreedit
	if focused == 0 {
		b.havePreedit = false
		b.swallowed.reset()
	}
	b.mu.Unlock()

	if focused == 0 && havePreedit && b.x11 != nil {
		empty := C.CString("")
		C.omarchy_x11_set_preedit(b.x11, empty, 0)
		C.free(unsafe.Pointer(empty))
	}

	if focused != 0 {
		log.Println("X11: the input method was activated")
	} else {
		log.Println("X11: the input method was deactivated")
	}
}
