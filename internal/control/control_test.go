package control

import (
	"errors"
	"testing"
)

func TestRedeployCallsTheCallback(t *testing.T) {
	calls := 0
	var gotFrom string
	s := NewService(Handlers{Redeploy: func(from string) error {
		calls++
		gotFrom = from
		return nil
	}})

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
	s := NewService(Handlers{Redeploy: func(from string) error {
		gotFrom = from
		return nil
	}})

	if _, dbusErr := s.Redeploy(""); dbusErr != nil {
		t.Fatalf("Redeploy: %v", dbusErr)
	}
	if gotFrom != "" {
		t.Fatalf("callback from = %q, want empty", gotFrom)
	}
}

func TestRedeployReportsCallbackFailure(t *testing.T) {
	s := NewService(Handlers{Redeploy: func(from string) error { return errors.New("deployment failed") }})

	ok, dbusErr := s.Redeploy("")
	if ok {
		t.Fatal("Redeploy returned true for a failed callback")
	}
	if dbusErr == nil {
		t.Fatal("Redeploy did not return a D-Bus error")
	}
}

func TestRedeployWithoutCallback(t *testing.T) {
	s := NewService(Handlers{})

	ok, dbusErr := s.Redeploy("")
	if ok || dbusErr == nil {
		t.Fatalf("Redeploy without a callback: (%v, %v)", ok, dbusErr)
	}
}

func TestSelectCandidateCallsTheCallback(t *testing.T) {
	got := -1
	s := NewService(Handlers{SelectCandidate: func(index int) error {
		got = index
		return nil
	}})

	ok, dbusErr := s.SelectCandidate(2)
	if dbusErr != nil {
		t.Fatalf("SelectCandidate: %v", dbusErr)
	}
	if !ok || got != 2 {
		t.Fatalf("SelectCandidate: (ok=%v, index=%d)", ok, got)
	}
}

func TestChangePageCallsTheCallback(t *testing.T) {
	got := false
	s := NewService(Handlers{ChangePage: func(back bool) error {
		got = back
		return nil
	}})

	ok, dbusErr := s.ChangePage(true)
	if dbusErr != nil {
		t.Fatalf("ChangePage: %v", dbusErr)
	}
	if !ok || !got {
		t.Fatalf("ChangePage: (ok=%v, back=%v)", ok, got)
	}
}

func TestToggleASCIICallsTheCallback(t *testing.T) {
	s := NewService(Handlers{ToggleASCII: func() (bool, error) {
		return true, nil
	}})

	ascii, dbusErr := s.ToggleASCII()
	if dbusErr != nil {
		t.Fatalf("ToggleASCII: %v", dbusErr)
	}
	if !ascii {
		t.Fatal("ToggleASCII returned false, want true")
	}
}

func TestToggleASCIIReportsCallbackFailure(t *testing.T) {
	s := NewService(Handlers{ToggleASCII: func() (bool, error) {
		return false, errors.New("toggle failed")
	}})

	ascii, dbusErr := s.ToggleASCII()
	if ascii {
		t.Fatal("ToggleASCII returned true for a failed callback")
	}
	if dbusErr == nil {
		t.Fatal("ToggleASCII did not return a D-Bus error")
	}
}

func TestToggleASCIIWithoutCallback(t *testing.T) {
	s := NewService(Handlers{})

	if ascii, dbusErr := s.ToggleASCII(); ascii || dbusErr == nil {
		t.Fatalf("ToggleASCII without a callback: (%v, %v)", ascii, dbusErr)
	}
}

func TestMissingHandlersAnswerWithErrors(t *testing.T) {
	s := NewService(Handlers{})

	if _, dbusErr := s.SelectCandidate(0); dbusErr == nil {
		t.Fatal("SelectCandidate without a handler did not fail")
	}
	if _, dbusErr := s.ChangePage(false); dbusErr == nil {
		t.Fatal("ChangePage without a handler did not fail")
	}
}
