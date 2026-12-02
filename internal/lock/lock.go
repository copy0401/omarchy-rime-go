// Package lock provides a single instance lock for the input method daemon.
//
// Only one input method may use the Rime user directory at a time: librime
// keeps a lock on the user database, a second instance would fail with
// "Resource temporarily unavailable" and would fight with the first one over
// the Wayland seat.
//
// The lock is an advisory lock on a file, so it is released automatically
// when the process dies, no matter if it exits cleanly or is killed.
package lock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// ErrLocked is returned when another process already holds the lock.
var ErrLocked = errors.New("another instance is already running")

// Lock is an advisory file lock.
type Lock struct {
	file *os.File
	path string
}

// DefaultPath returns the default location of the lock file of the current
// user.  The runtime directory of the session is preferred, the temporary
// directory is the fallback for sessions without one.
func DefaultPath() string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}

	return filepath.Join(dir, fmt.Sprintf("omarchy-rime-%d.lock", os.Getuid()))
}

// Acquire takes an exclusive lock on the given file.  It returns ErrLocked
// when another process holds the lock already.
func Acquire(path string) (*Lock, error) {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}

	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, ErrLocked
		}
		return nil, err
	}

	// Show the owner of the lock, it helps when a stale daemon blocks a
	// new one.
	if err := file.Truncate(0); err == nil {
		if _, err := file.Seek(0, 0); err == nil {
			fmt.Fprintf(file, "%d\n", os.Getpid())
		}
	}

	return &Lock{file: file, path: path}, nil
}

// Path returns the path of the lock file.
func (l *Lock) Path() string {
	if l == nil {
		return ""
	}
	return l.path
}

// Owner returns the process id written into the lock file, or zero when it
// cannot be read.
func (l *Lock) Owner() int {
	if l == nil || l.file == nil {
		return 0
	}

	data, err := os.ReadFile(l.path)
	if err != nil {
		return 0
	}

	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return 0
	}
	return pid
}

// Release gives the lock back.  It is safe to call it more than once.
func (l *Lock) Release() error {
	if l == nil || l.file == nil {
		return nil
	}

	syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	err := l.file.Close()
	l.file = nil
	return err
}
