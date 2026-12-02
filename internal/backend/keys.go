package backend

import "github.com/omarchy/omarchy-rime-go/internal/rime"

// X11 keysyms and key helpers shared by the Wayland and X11 backends.
//
// librime expects an X11 keysym plus an X11 modifier mask.  The helpers in
// this file translate the keysyms coming from the compositor into the shape
// librime expects, and are kept free of cgo so that they can be unit
// tested.

// Common X11 keysyms.
const (
	KeysymSpace     uint32 = 0x20
	KeysymReturn    uint32 = 0xff0d
	KeysymEscape    uint32 = 0xff1b
	KeysymTab       uint32 = 0xff09
	KeysymBackspace uint32 = 0xff08

	KeysymShiftL   uint32 = 0xffe1
	KeysymShiftR   uint32 = 0xffe2
	KeysymControlL uint32 = 0xffe3
	KeysymControlR uint32 = 0xffe4
	KeysymCapsLock uint32 = 0xffe5
	KeysymAltL     uint32 = 0xffe9
	KeysymAltR     uint32 = 0xffea
	KeysymSuperL   uint32 = 0xffeb
	KeysymSuperR   uint32 = 0xffec
	KeysymMetaL    uint32 = 0xffeb
	KeysymMetaR    uint32 = 0xffed
	KeysymNumLock  uint32 = 0xff7f
)

// IsModifierKeysym reports whether the keysym only changes the modifier
// state.  Those keys never take part in a composition and are forwarded to
// the focused client untouched.
func IsModifierKeysym(sym uint32) bool {
	switch sym {
	case KeysymShiftL, KeysymShiftR,
		KeysymControlL, KeysymControlR,
		KeysymAltL, KeysymAltR,
		KeysymSuperL, KeysymSuperR,
		KeysymMetaR,
		KeysymCapsLock, KeysymNumLock:
		return true
	}
	return false
}

// NormalizeKeysym lower cases ASCII letters.
//
// Rime matches the lower case letter and looks at the Shift mask
// separately, so "A" has to be reported as "a" plus Shift.  Passing the
// upper case keysym would make Rime treat the input as raw Latin text.
func NormalizeKeysym(sym uint32) uint32 {
	if sym >= 'A' && sym <= 'Z' {
		return sym + ('a' - 'A')
	}
	return sym
}

// IsToggleShortcut reports whether the key event is the shortcut that
// switches between the Chinese and the ASCII mode.
func IsToggleShortcut(sym, mask uint32) bool {
	return sym == KeysymSpace && mask&rime.MaskControl != 0
}

// ByteOffset converts a rune index into the matching byte offset of s.
// The Wayland protocol expects byte offsets for the preedit cursor.
func ByteOffset(s string, runeIndex int) int {
	if runeIndex <= 0 {
		return 0
	}
	count := 0
	for offset := range s {
		if count == runeIndex {
			return offset
		}
		count++
	}
	return len(s)
}
