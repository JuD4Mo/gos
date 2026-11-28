package domain

import "testing"

func TestTransitions(t *testing.T) {
	ok := [][2]Status{
		{StatusIdle, StatusCompiling},
		{StatusCompiling, StatusRunning},
		{StatusCompiling, StatusCompilationError},
		{StatusCompiling, StatusCancelled},
		{StatusRunning, StatusSuccess},
		{StatusRunning, StatusRuntimeError},
		{StatusRunning, StatusTimeout},
		{StatusRunning, StatusOutputLimit},
	}
	for _, tr := range ok {
		if !CanTransition(tr[0], tr[1]) {
			t.Errorf("%s -> %s should be allowed", tr[0], tr[1])
		}
	}
	bad := [][2]Status{
		{StatusIdle, StatusRunning},
		{StatusSuccess, StatusRunning},
		{StatusCompiling, StatusSuccess},
		{StatusRunning, StatusCompilationError},
		{StatusCancelled, StatusCompiling},
	}
	for _, tr := range bad {
		if CanTransition(tr[0], tr[1]) {
			t.Errorf("%s -> %s should be rejected", tr[0], tr[1])
		}
	}
}

func TestTerminal(t *testing.T) {
	for _, s := range []Status{StatusSuccess, StatusCompilationError, StatusRuntimeError, StatusCancelled, StatusTimeout, StatusOutputLimit, StatusInternalError} {
		if !s.Terminal() || !s.Valid() {
			t.Errorf("%s should be terminal and valid", s)
		}
	}
	for _, s := range []Status{StatusIdle, StatusCompiling, StatusRunning} {
		if s.Terminal() {
			t.Errorf("%s should not be terminal", s)
		}
	}
	if Status("nope").Valid() {
		t.Error("unknown status valid")
	}
}

func TestLimitsValidate(t *testing.T) {
	if err := DefaultLimits().Validate(); err != nil {
		t.Fatal(err)
	}
	l := DefaultLimits()
	l.RunTimeout = 0
	if l.Validate() == nil {
		t.Fatal("zero timeout accepted")
	}
	l = DefaultLimits()
	l.MaxOutputBytes = 10
	if l.Validate() == nil {
		t.Fatal("tiny output limit accepted")
	}
}
