package ui

import (
	"errors"
	"testing"
)

func TestTriggerAllowedActions(t *testing.T) {
	actions := []string{
		"toggle-quicksettings",
		"  Toggle-Widgets  ",
		"toggle-notifications",
		"close-all",
	}
	want := []string{
		"toggle-quicksettings",
		"toggle-widgets",
		"toggle-notifications",
		"close-all",
	}

	svc := New()
	var got []string
	svc.SetEmitter(func(sig string, vals ...any) error {
		if sig != "UiAction" {
			t.Fatalf("unexpected signal %q", sig)
		}
		if len(vals) != 1 {
			t.Fatalf("expected 1 arg, got %d", len(vals))
		}
		s, ok := vals[0].(string)
		if !ok {
			t.Fatalf("expected string arg, got %T", vals[0])
		}
		got = append(got, s)
		return nil
	})

	for _, a := range actions {
		if err := svc.Trigger(a); err != nil {
			t.Fatalf("Trigger(%q) returned unexpected error: %v", a, err)
		}
	}

	if len(got) != len(want) {
		t.Fatalf("got %d signals, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("signal[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestTriggerRejectsUnknownAction(t *testing.T) {
	svc := New()
	called := false
	svc.SetEmitter(func(sig string, vals ...any) error {
		called = true
		return nil
	})

	if err := svc.Trigger("bogus-action"); err == nil {
		t.Fatal("expected error for unknown action, got nil")
	}
	if called {
		t.Fatal("emitter should not be called for unknown action")
	}
}

func TestTriggerPropagatesEmitError(t *testing.T) {
	svc := New()
	svc.SetEmitter(func(sig string, vals ...any) error {
		return errors.New("emit failed")
	})

	if err := svc.Trigger("toggle-quicksettings"); err == nil {
		t.Fatal("expected D-Bus error when emit fails, got nil")
	}
}
