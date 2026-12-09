package cmdutil

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestOutputBasic(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	out, err := Output(ctx, "sh", "-c", "printf hello")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(out) != "hello" {
		t.Fatalf("got %q, want %q", string(out), "hello")
	}
}

func TestOutputKillsProcessGroupOnTimeout(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not available")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	// Spawn a background child inside sh and print its PID before waiting.
	// When ctx expires, both sh and its sleep child must be killed.
	out, err := Output(ctx, "sh", "-c", "sleep 30 & echo $!; wait")
	if err == nil {
		t.Fatalf("expected timeout error, got nil (out=%q)", string(out))
	}

	pidStr := strings.TrimSpace(string(out))
	if pidStr == "" {
		return
	}
	childPID, perr := strconv.Atoi(pidStr)
	if perr != nil || childPID <= 1 {
		return
	}

	// Give the kernel a moment to reap the killed child.
	time.Sleep(50 * time.Millisecond)
	if err := syscall.Kill(childPID, 0); err == nil {
		_ = syscall.Kill(childPID, syscall.SIGKILL)
		t.Fatalf("child pid %d survived process-group timeout kill", childPID)
	}
}
