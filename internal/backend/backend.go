// Package backend provides the input method backends for Wayland and X11.
package backend

// CaretPosition holds the text input rectangle (caret position) in
// screen-global coordinates.
type CaretPosition struct {
	X, Y, W, H int32
	Valid      bool
}

// Backend interface for input method backends.
type Backend interface {
	Start() error
	Stop() error
	SetSchemaName(name string)
	GetCaret() CaretPosition
}
