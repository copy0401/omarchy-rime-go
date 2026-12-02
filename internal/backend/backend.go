// Package backend provides the input method backends for Wayland and X11.
package backend

// Backend interface for input method backends.
type Backend interface {
	Start() error
	Stop() error
	SetSchemaName(name string)
}
