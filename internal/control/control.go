// Package control carries the small private D-Bus interface the Rime console
// uses to tell the daemon that the user data was deployed again.
//
// The console embeds its own librime to preview the composition, and its
// "redeploy" button runs the deployment in the console process.  A running
// omarchy-rime daemon has already loaded the old configuration into memory, so
// it has to run the deployment itself before a new or removed schema shows up
// in the Quickshell bar and in the input method.  The console calls Redeploy
// (through the daemon's --redeploy flag) to make that happen.
package control

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/godbus/dbus/v5"
)

const (
	// BusName is the private name of the daemon's control interface.
	BusName = "org.omarchy.Rime"
	// ObjectPath is the control object.
	ObjectPath = "/org/omarchy/Rime"
	// Interface is the control interface name.
	Interface = "org.omarchy.Rime"
)

// ErrNameTaken reports that another omarchy-rime daemon already exports the
// control interface.  That is not an error for the running daemon: the
// instance lock already keeps a second daemon from starting.
var ErrNameTaken = errors.New("the omarchy-rime D-Bus name is already taken")

// Service implements org.omarchy.Rime.
type Service struct {
	redeploy        func(from string) error
	selectCandidate func(index int) error
	page            func(back bool) error
	inlineMode      func() (string, error)
	setInlineMode   func(mode string) error
	toggleASCII     func() (bool, error)
}

// Handlers wire the control object to the running daemon.  Every field is
// optional; a missing handler answers with a D-Bus error.
type Handlers struct {
	// Redeploy re-runs the deployment; from is the directory whose
	// configuration the daemon should adopt first ("" keeps its own).
	Redeploy func(from string) error
	// SelectCandidate commits the candidate at index (0-based) on the
	// current page, e.g. because the user clicked it in the bar.
	SelectCandidate func(index int) error
	// ChangePage turns the candidate page (backward = PageUp).
	ChangePage func(back bool) error
	// InlineMode reports the current inline display mode
	// (off / composition / preview).
	InlineMode func() (string, error)
	// SetInlineMode switches the inline display mode and persists it.
	SetInlineMode func(mode string) error
	// ToggleASCII switches between the Chinese and the ASCII mode and
	// reports whether ASCII is now active (e.g. for the bar button).
	ToggleASCII func() (bool, error)
}

// NewService creates the control object.  The handlers are called on the D-Bus
// dispatch goroutine, so they should be safe to call while input is being
// processed.
func NewService(handlers Handlers) *Service {
	return &Service{redeploy: handlers.Redeploy, selectCandidate: handlers.SelectCandidate, page: handlers.ChangePage,
		inlineMode: handlers.InlineMode, setInlineMode: handlers.SetInlineMode, toggleASCII: handlers.ToggleASCII}
}

// Redeploy runs the deployment again and reports whether it succeeded.
func (s *Service) Redeploy(from string) (bool, *dbus.Error) {
	if s.redeploy == nil {
		return false, dbus.MakeFailedError(errors.New("redeploy is not configured"))
	}
	if err := s.redeploy(from); err != nil {
		return false, dbus.MakeFailedError(err)
	}
	return true, nil
}

// SelectCandidate commits the candidate the bar widget was clicked on.
func (s *Service) SelectCandidate(index int) (bool, *dbus.Error) {
	if s.selectCandidate == nil {
		return false, dbus.MakeFailedError(errors.New("candidate selection is not configured"))
	}
	if err := s.selectCandidate(index); err != nil {
		return false, dbus.MakeFailedError(err)
	}
	return true, nil
}

// ChangePage turns the candidate page (back = PageUp).
func (s *Service) ChangePage(back bool) (bool, *dbus.Error) {
	if s.page == nil {
		return false, dbus.MakeFailedError(errors.New("paging is not configured"))
	}
	if err := s.page(back); err != nil {
		return false, dbus.MakeFailedError(err)
	}
	return true, nil
}

// GetInlineMode reports what the focused client sees as the preedit.
func (s *Service) GetInlineMode() (string, *dbus.Error) {
	if s.inlineMode == nil {
		return "", dbus.MakeFailedError(errors.New("inline mode is not configured"))
	}
	mode, err := s.inlineMode()
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return mode, nil
}

// SetInlineMode switches the inline display mode and persists it.
func (s *Service) SetInlineMode(mode string) (bool, *dbus.Error) {
	if s.setInlineMode == nil {
		return false, dbus.MakeFailedError(errors.New("inline mode is not configured"))
	}
	if err := s.setInlineMode(mode); err != nil {
		return false, dbus.MakeFailedError(err)
	}
	return true, nil
}

// ToggleASCII switches between the Chinese and the ASCII mode, e.g. when the
// bar's middle/English button is clicked.
func (s *Service) ToggleASCII() (bool, *dbus.Error) {
	if s.toggleASCII == nil {
		return false, dbus.MakeFailedError(errors.New("ascii toggling is not configured"))
	}
	ascii, err := s.toggleASCII()
	if err != nil {
		return false, dbus.MakeFailedError(err)
	}
	return ascii, nil
}

// Serve exports the control object and requests busName.  It returns
// ErrNameTaken when another process owns the name.  The name is released when
// ctx is cancelled.
func (s *Service) Serve(ctx context.Context, busName string) error {
	conn, err := dbus.SessionBus()
	if err != nil {
		return fmt.Errorf("connect to the session bus: %w", err)
	}

	reply, err := conn.RequestName(busName, dbus.NameFlagDoNotQueue)
	if err != nil {
		conn.Close()
		return fmt.Errorf("request %s: %w", busName, err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		conn.Close()
		return ErrNameTaken
	}

	if err := conn.Export(s, ObjectPath, Interface); err != nil {
		_, _ = conn.ReleaseName(busName)
		conn.Close()
		return fmt.Errorf("export %s: %w", Interface, err)
	}

	go func() {
		<-ctx.Done()
		_, _ = conn.ReleaseName(busName)
		conn.Close()
	}()

	return nil
}

// Redeploy asks the running daemon to redeploy its Rime data, adopting the
// configuration of from when that is not empty.
func Redeploy(ctx context.Context, from string) error {
	conn, err := dbus.SessionBus()
	if err != nil {
		return fmt.Errorf("connect to the session bus: %w", err)
	}
	defer conn.Close()

	call := conn.Object(BusName, dbus.ObjectPath(ObjectPath)).
		CallWithContext(ctx, Interface+".Redeploy", 0, from)
	if call.Err != nil {
		return fmt.Errorf("call Redeploy: %w", call.Err)
	}

	var ok bool
	if err := call.Store(&ok); err != nil {
		return fmt.Errorf("decode Redeploy reply: %w", err)
	}
	if !ok {
		return errors.New("the daemon reported a failed redeploy")
	}

	log.Printf("%s accepted the redeploy", BusName)
	return nil
}

// ToggleASCII asks the running daemon to switch between the Chinese and the
// ASCII mode, e.g. for a click on the bar's middle/English button.
func ToggleASCII(ctx context.Context) (bool, error) {
	conn, err := dbus.SessionBus()
	if err != nil {
		return false, fmt.Errorf("connect to the session bus: %w", err)
	}
	defer conn.Close()

	call := conn.Object(BusName, dbus.ObjectPath(ObjectPath)).
		CallWithContext(ctx, Interface+".ToggleASCII", 0)
	if call.Err != nil {
		return false, fmt.Errorf("call ToggleASCII: %w", call.Err)
	}

	var ascii bool
	if err := call.Store(&ascii); err != nil {
		return false, fmt.Errorf("decode ToggleASCII reply: %w", err)
	}
	return ascii, nil
}

// SetInlineMode asks the running daemon to switch the inline display mode
// (inlinecfg.Off / Composition / Preview) and persist the choice.
func SetInlineMode(ctx context.Context, mode string) error {
	conn, err := dbus.SessionBus()
	if err != nil {
		return fmt.Errorf("connect to the session bus: %w", err)
	}
	defer conn.Close()

	call := conn.Object(BusName, dbus.ObjectPath(ObjectPath)).
		CallWithContext(ctx, Interface+".SetInlineMode", 0, mode)
	if call.Err != nil {
		return fmt.Errorf("call SetInlineMode: %w", call.Err)
	}

	var ok bool
	if err := call.Store(&ok); err != nil {
		return fmt.Errorf("decode SetInlineMode reply: %w", err)
	}
	if !ok {
		return errors.New("the daemon reported a failed inline mode switch")
	}
	return nil
}

// InlineMode asks the running daemon for the current inline display mode.
func InlineMode(ctx context.Context) (string, error) {
	conn, err := dbus.SessionBus()
	if err != nil {
		return "", fmt.Errorf("connect to the session bus: %w", err)
	}
	defer conn.Close()

	call := conn.Object(BusName, dbus.ObjectPath(ObjectPath)).
		CallWithContext(ctx, Interface+".GetInlineMode", 0)
	if call.Err != nil {
		return "", fmt.Errorf("call GetInlineMode: %w", call.Err)
	}

	var mode string
	if err := call.Store(&mode); err != nil {
		return "", fmt.Errorf("decode GetInlineMode reply: %w", err)
	}
	return mode, nil
}

// SelectCandidate asks the running daemon to commit the candidate at index
// (0-based) on the current page, e.g. for a click in the bar widget.
func SelectCandidate(ctx context.Context, index int) error {
	conn, err := dbus.SessionBus()
	if err != nil {
		return fmt.Errorf("connect to the session bus: %w", err)
	}
	defer conn.Close()

	call := conn.Object(BusName, dbus.ObjectPath(ObjectPath)).
		CallWithContext(ctx, Interface+".SelectCandidate", 0, index)
	if call.Err != nil {
		return fmt.Errorf("call SelectCandidate: %w", call.Err)
	}

	var ok bool
	if err := call.Store(&ok); err != nil {
		return fmt.Errorf("decode SelectCandidate reply: %w", err)
	}
	if !ok {
		return fmt.Errorf("the daemon failed to select candidate %d", index)
	}
	return nil
}

// ChangePage asks the running daemon to turn the candidate page (back =
// PageUp), e.g. for the mouse wheel over the bar widget.
func ChangePage(ctx context.Context, back bool) error {
	conn, err := dbus.SessionBus()
	if err != nil {
		return fmt.Errorf("connect to the session bus: %w", err)
	}
	defer conn.Close()

	call := conn.Object(BusName, dbus.ObjectPath(ObjectPath)).
		CallWithContext(ctx, Interface+".ChangePage", 0, back)
	if call.Err != nil {
		return fmt.Errorf("call ChangePage: %w", call.Err)
	}

	var ok bool
	if err := call.Store(&ok); err != nil {
		return fmt.Errorf("decode ChangePage reply: %w", err)
	}
	if !ok {
		return errors.New("the daemon failed to change the page")
	}
	return nil
}
