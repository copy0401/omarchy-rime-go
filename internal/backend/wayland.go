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
			rc := C.omarchy_im_poll(b.im, 100)
			if rc < 0 {
				// Connection lost, attempt to reconnect.
				if !b.reconnect() {
					return
				}
			}

			// Send any pending commit text.
			b.sendPendingCommit()
		}
	}
}

// reconnect attempts to re-establish the Wayland connection.
func (b *WaylandBackend) reconnect() bool {
	b.mu.Lock()
	b.unavailable = true
	b.mu.Unlock()

	// Wait a bit before retrying.
	time.Sleep(500 * time.Millisecond)

	C.omarchy_im_disconnect(b.im)
	im := C.omarchy_im_connect()
	if im == nil {
		return false
	}

	b.mu.Lock()
	b.im = im
	b.unavailable = false
	b.havePreedit = false
	b.swallowed.reset()
	b.pendingCommit = ""
	b.mu.Unlock()

	return true
}

// sendPendingCommit sends any pending commit text to the client.
func (b *WaylandBackend) sendPendingCommit() {
	b.mu.Lock()
	text := b.pendingCommit
	b.pendingCommit = ""
	b.mu.Unlock()

	if text != "" {
		C.omarchy_im_commit_text(b.im, C.CString(text))
	}
}

// CommitText queues text to be committed to the client on the next loop iteration.
func (b *WaylandBackend) CommitText(text string) {
	b.mu.Lock()
	b.pendingCommit = text
	b.mu.Unlock()
}

// Stop disconnects from the Wayland display and stops the event loop.
func (b *WaylandBackend) Stop() error {
	close(b.stop)
	<-b.stopped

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

// SetInlineMode selects what the focused client sees as the preedit:
// off (nothing), composition (the raw input code) or preview (the
// converted text).
func (b *WaylandBackend) SetInlineMode(mode string) {
	b.mu.Lock()
	b.inlineMode = mode
	b.mu.Unlock()
}

// SetInline enables or disables inline preedit display.
func (b *WaylandBackend) SetInline(enabled bool) {
	b.mu.Lock()
	if enabled {
		b.inlineMode = inlinecfg.Preview
	} else {
		b.inlineMode = inlinecfg.Off
	}
	b.mu.Unlock()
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
