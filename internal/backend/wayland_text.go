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
	"unsafe"

	"github.com/omarchy/omarchy-rime-go/internal/inlinecfg"
	"github.com/omarchy/omarchy-rime-go/internal/rime"
)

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
		// away.  Disarm before sending the commit so no further synthetic
		// press slips through.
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

	// The composition is empty: the focused client must not show any leftover
	// preedit or preview text, regardless of the mode.  Send an explicit empty
	// preedit whenever we previously showed something, or whenever the mode
	// would render text, to force a client-side refresh.
	//
	// We use the *composition* preedit to decide emptiness, not the rendered
	// preview, because in Preview mode ctx.Commit can keep a stale non-empty
	// value after Backspace empties the composition.  Using that stale value
	// here would re-render leftover text instead of clearing it.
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

// onSurroundingText is called when the compositor sends the surrounding text.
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
