package control

import (
	"errors"
	"testing"
)

func TestRedeployCallsTheCallback(t *testing.T) {
	calls := 0
	var gotFrom string
	s := NewService(func(from string) error {
		calls++
		gotFrom = from
		return nil
	})

	ok, dbusErr := s.Redeploy("/tmp/console-rime")
	if dbusErr != nil {
		t.Fatalf("Redeploy: %v", dbusErr)
	}
	if !ok {
		t.Fatal("Redeploy returned false")
	}
	if calls != 1 {
		t.Fatalf("callback calls = %d, want 1", calls)
	}
	if gotFrom != "/tmp/console-rime" {
		t.Fatalf("callback from = %q, want /tmp/console-rime", gotFrom)
	}
}

func TestRedeployWithoutSource(t *testing.T) {
	var gotFrom string
	s := NewService(func(from string) error {
		gotFrom = from
		return nil
	})

	if _, dbusErr := s.Redeploy(""); dbusErr != nil {
		t.Fatalf("Redeploy: %v", dbusErr)
	}
	if gotFrom != "" {
		t.Fatalf("callback from = %q, want empty", gotFrom)
	}
}

func TestRedeployReportsCallbackFailure(t *testing.T) {
	s := NewService(func(from string) error { return errors.New("deployment failed") })

	ok, dbusErr := s.Redeploy("")
	if ok {
		t.Fatal("Redeploy returned true for a failed callback")
	}
	if dbusErr == nil {
		t.Fatal("Redeploy did not return a D-Bus error")
	}
}

func TestRedeployWithoutCallback(t *testing.T) {
	s := NewService(nil)

	ok, dbusErr := s.Redeploy("")
	if ok || dbusErr == nil {
		t.Fatalf("Redeploy without a callback: (%v, %v)", ok, dbusErr)
	}
}
