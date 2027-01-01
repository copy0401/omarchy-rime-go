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
