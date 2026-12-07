package x11

import (
	"path/filepath"
	"testing"
)

func TestTermuxX11SocketPath(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp/termux-test")
	got, ok := TermuxX11SocketPath(":0.0")
	if !ok {
		t.Fatal("expected valid display to resolve")
	}
	want := filepath.Join("/tmp/termux-test", ".X11-unix", "X0")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	if _, ok := TermuxX11SocketPath("invalid"); ok {
		t.Fatal("expected invalid display to fail")
	}
}
