package x11

import (
	"encoding/binary"
	"path/filepath"
	"testing"
)

func TestTermuxX11SocketPath(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp/test-termux")

	got, ok := TermuxX11SocketPath(":0.0")
	want := filepath.Join("/tmp/test-termux", ".X11-unix", "X0")
	if !ok || got != want {
		t.Fatalf("got (%q, %v), want (%q, true)", got, ok, want)
	}

	if _, ok := TermuxX11SocketPath("unix:0"); ok {
		t.Fatalf("expected invalid DISPLAY to return false")
	}
}

func TestRectHelpers(t *testing.T) {
	r := rectI{x: 100, y: 80, w: 300, h: 400}
	if !pointIn(100, 80, r) || !pointIn(399, 479, r) {
		t.Fatalf("expected boundary points inside rect")
	}
	if pointIn(400, 480, r) || pointIn(99, 80, r) {
		t.Fatalf("expected outside points not inside rect")
	}
	if !matchesRect(rectI{x: 105, y: 75, w: 310, h: 390}, r, 16) {
		t.Fatalf("expected rect within tolerance to match")
	}
	if matchesRect(rectI{x: 130, y: 80, w: 300, h: 400}, r, 16) {
		t.Fatalf("expected rect outside tolerance not to match")
	}
}

func TestBuildQueryExtensionReq(t *testing.T) {
	pkt := buildQueryExtensionReq("XFIXES")
	if pkt[0] != 98 {
		t.Fatalf("expected opcode 98, got %d", pkt[0])
	}
	if words := binary.LittleEndian.Uint16(pkt[2:4]); words != 4 || len(pkt) != 16 {
		t.Fatalf("expected 4 words (16 bytes), got words=%d len=%d", words, len(pkt))
	}
	if n := binary.LittleEndian.Uint16(pkt[4:6]); n != 6 {
		t.Fatalf("expected name length 6, got %d", n)
	}
	if string(pkt[8:14]) != "XFIXES" {
		t.Fatalf("unexpected extension name %q", string(pkt[8:14]))
	}
}
