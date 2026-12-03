package control

import (
	"errors"
	"testing"
)

func TestRedeployCallsTheCallback(t *testing.T) {
	calls := 0
	s := NewService(func() error {
		calls++
		return nil
	})

	ok, dbusErr := s.Redeploy()
	if dbusErr != nil {
		t.Fatalf("Redeploy: %v", dbusErr)
	}
	if !ok {
		t.Fatal("Redeploy returned false")
	}
	if calls != 1 {
		t.Fatalf("callback calls = %d, want 1", calls)
	}
}

func TestRedeployReportsCallbackFailure(t *testing.T) {
	s := NewService(func() error { return errors.New("deployment failed") })

	ok, dbusErr := s.Redeploy()
	if ok {
		t.Fatal("Redeploy returned true for a failed callback")
	}
	if dbusErr == nil {
		t.Fatal("Redeploy did not return a D-Bus error")
	}
}

func TestRedeployWithoutCallback(t *testing.T) {
	s := NewService(nil)

	ok, dbusErr := s.Redeploy()
	if ok || dbusErr == nil {
		t.Fatalf("Redeploy without a callback: (%v, %v)", ok, dbusErr)
	}
}
