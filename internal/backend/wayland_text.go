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
	b.mu.Lock()
	inlineMode := b.inlineMode
	b.mu.Unlock()

	// Commit text first (if any).
	if ctx.Commit != "" {
		C.omarchy_im_commit_text(b.im, C.CString(ctx.Commit))
	}

	// Update preedit state.
	hasPreedit := ctx.Composition.Preedit != ""
	b.mu.Lock()
	b.havePreedit = hasPreedit
	b.composing = hasPreedit
	b.mu.Unlock()

	// Send preedit according to inline mode.
	var preedit string
	switch inlineMode {
	case inlinecfg.Composition:
		preedit = ctx.Composition.Preedit
	case inlinecfg.Preview:
		// Use the preedit text for preview mode (the converted text
		// is not separately available in the current rime.Context).
		preedit = ctx.Composition.Preedit
	default: // inlinecfg.Off
		preedit = ""
	}

	if preedit != "" {
		// The cursor position is at the end of the preedit for simplicity.
		// A more sophisticated implementation would track the actual cursor.
		C.omarchy_im_set_preedit(b.im, C.CString(preedit), C.int32_t(len(preedit)), C.int32_t(len(preedit)))
	} else if hasPreedit {
		// Clear preedit if inline mode is off but we have a composition.
		C.omarchy_im_set_preedit(b.im, C.CString(""), 0, 0)
	}

	// If a commit happened or the composition was cleared, disarm the repeat timer
	// so that held keys (like Backspace) don't keep repeating into fresh text.
	if ctx.Commit != "" || !hasPreedit {
		C.omarchy_im_disarm_repeat(b.im)
	}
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
	defer b.mu.Unlock()
	b.surrounding = text
}

// onContentType is called when the compositor sends the content type (hint/purpose).
func (b *WaylandBackend) onContentType(hint, purpose uint32) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.contentHint = hint
	b.contentPurpose = purpose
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
