// Package backend implements the input method backends for Wayland and X11.
package backend

/*
#cgo pkg-config: wayland-client wayland-cursor xkbcommon cairo pangocairo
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

const (
	// Content hints and purposes from the text-input protocol.
	// Redefining them here to avoid a dependency on the generated headers.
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

	// popup holds the native caret candidate card state.  Only the event
	// loop goroutine touches it after creation.
	popup popupRuntime
}

// NewWaylandBackend creates a new Wayland backend with the given engine.
// Returns an error if no Wayland display is available.
func NewWaylandBackend(engine *rime.Engine) (*WaylandBackend, error) {
	if os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("WAYLAND_SOCKET") == "" {
		return nil, errors.New("no Wayland display available")
	}
	return &WaylandBackend{
		engine:     engine,
		inlineMode: inlinecfg.Preview,
	}, nil
}

// Start connects to the Wayland display and begins the event loop.
func (b *WaylandBackend) Start() error {
	b.stop = make(chan struct{})
	b.stopped = make(chan struct{})

	im := C.omarchy_im_connect()
	if im == nil {
		return errors.New("failed to connect to Wayland display")
	}
	b.im = im

	setWaylandBackend(b)
	log.Println("Wayland backend started (input-method-v2)")

	go b.loop()
	return nil
}

// loop runs the Wayland event loop.
func (b *WaylandBackend) loop() {
	defer close(b.stopped)

	for {
		select {
		case <-b.stop:
			return
		default:
		}

		// Reload bar.json and the theme when they changed, then bring the
		// native caret candidate card up to date with the engine.
		b.refreshPopupConfig()
		b.syncPopupFromEngine()

		// Commits that did not originate from a key event (a candidate
		// clicked in the Quickshell bar or the native popup) are queued by
		// CommitText and sent here: libwayland is not thread-safe, so only
		// this loop may talk to the compositor.
		b.sendPendingCommit()

		// Make sure every request reached the compositor.  Requests queued
		// while dispatching events (grab_keyboard in im_done, preedit and
		// commit requests, popup surface creation) stay in the libwayland
		// output buffer until a flush sends them.
		C.omarchy_im_flush(b.im)

		rc := C.omarchy_im_poll(b.im, 100)
		if rc < 0 {
			// Connection lost, attempt to reconnect.
			if !b.reconnect() {
				return
			}
			continue
		}

		// Keys and popup clicks were handled while dispatching events.
		// Refresh the candidate card right away instead of waiting for the
		// next loop iteration.
		b.syncPopupFromEngine()
	}
}

// reconnect drops the broken Wayland connection and opens a new one.  It
// returns false when the backend is stopped while waiting.  libwayland is not
// thread-safe, so this runs on the event loop goroutine.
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

// CommitText queues text to be committed to the client on the next loop iteration.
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
	b.schemaName = name
	b.mu.Unlock()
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

// GetCaret returns the current caret position from the popup surface.
// The coordinates are in surface-local coordinates.
func (b *WaylandBackend) GetCaret() CaretPosition {
	b.mu.Lock()
	defer b.mu.Unlock()
	var x, y, w, h C.int32_t
	ok := C.omarchy_im_get_caret(b.im, &x, &y, &w, &h)
	if ok == 0 {
		return CaretPosition{}
	}
	return CaretPosition{
		X:     int32(x),
		Y:     int32(y),
		W:     int32(w),
		H:     int32(h),
		Valid: true,
	}
}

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

// debugEnabled controls whether debug logging is active.
var debugEnabled = os.Getenv("OMARCHY_RIME_DEBUG") != ""

// debugLog writes a diagnostic message when OMARCHY_RIME_DEBUG is set.
func debugLog(format string, args ...any) {
	if !debugEnabled {
		return
	}
	log.Printf("[wl] "+format, args...)
}
