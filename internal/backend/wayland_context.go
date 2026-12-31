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

// toggleASCII switches between ASCII and Chinese mode.
func (b *WaylandBackend) toggleASCII() {
	_, err := b.engine.ToggleASCII()
	if err != nil {
		log.Printf("Wayland: toggling ASCII mode failed: %v", err)
	}
}
