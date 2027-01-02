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
	"log"
	"sync"
	"unsafe"
)

var (
	waylandBackendMu sync.Mutex
	waylandBackend   *WaylandBackend
)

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
func omarchyGoDone() {
	b := getWaylandBackend()
	if b == nil {
		return
	}
	// The done event applies pending state changes (surrounding text,
	// content type, change cause).  The C side already applied them.
}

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
		log.Printf("Wayland: the input method became unavailable, retrying")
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
func omarchyGoModifiers(depressed, latched, locked, group C.uint32_t) {
	b := getWaylandBackend()
	if b == nil {
		return
	}
	// Modifier state is tracked in C for the virtual keyboard.
}

//export omarchyGoError
func omarchyGoError(msg *C.char) {
	log.Printf("Wayland error: %s", C.GoString(msg))
}

//export omarchyGoPopupSelect
func omarchyGoPopupSelect(index C.int32_t) {
	b := getWaylandBackend()
	if b == nil {
		return
	}
	b.handlePopupSelect(int(index))
}

//export omarchyGoPopupPage
func omarchyGoPopupPage(back C.int32_t) {
	b := getWaylandBackend()
	if b == nil {
		return
	}
	b.handlePopupPage(back != 0)
}
