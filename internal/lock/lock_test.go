package lock

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestAcquireAndRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "omarchy-rime.lock")

	l, err := Acquire(path)
	if err != nil {
		t.Fatalf("Acquire() failed: %v", err)
	}
	if l.Path() != path {
		t.Errorf("Path() = %q, want %q", l.Path(), path)
	}
	if l.Owner() != os.Getpid() {
		t.Errorf("Owner() = %d, want %d", l.Owner(), os.Getpid())
	}

	if err := l.Release(); err != nil {
		t.Fatalf("Release() failed: %v", err)
	}

	// Releasing twice must not fail.
	if err := l.Release(); err != nil {
		t.Fatalf("second Release() failed: %v", err)
	}
}

func TestSecondAcquireFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "omarchy-rime.lock")

	first, err := Acquire(path)
	if err != nil {
		t.Fatalf("Acquire() failed: %v", err)
	}
	defer first.Release()

	second, err := Acquire(path)
	if !errors.Is(err, ErrLocked) {
		t.Fatalf("Acquire() error = %v, want ErrLocked", err)
	}
	if second != nil {
		t.Fatal("Acquire() returned a lock although it failed")
	}
}

func TestAcquireAfterRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "omarchy-rime.lock")

	first, err := Acquire(path)
	if err != nil {
		t.Fatalf("Acquire() failed: %v", err)
	}
	first.Release()

	second, err := Acquire(path)
	if err != nil {
		t.Fatalf("Acquire() after Release() failed: %v", err)
	}
	second.Release()
}

func TestDefaultPathIsPerUser(t *testing.T) {
	path := DefaultPath()
	if path == "" {
		t.Fatal("DefaultPath() is empty")
	}
	if filepath.Base(path) != "omarchy-rime-"+itoa(os.Getuid())+".lock" {
		t.Errorf("DefaultPath() = %q, want a file name with the process owner", path)
	}
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}

	digits := ""
	for v > 0 {
		digits = string(rune('0'+v%10)) + digits
		v /= 10
	}
	return digits
}
