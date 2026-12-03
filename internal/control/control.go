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
	redeploy func(from string) error
}

// NewService creates the control object.  redeploy is called on the D-Bus
// dispatch goroutine, so it should be safe to call while input is being
// processed.  from is the directory whose configuration the daemon should
// adopt before it deploys ("" keeps the daemon directory as it is).
func NewService(redeploy func(from string) error) *Service {
	return &Service{redeploy: redeploy}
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
