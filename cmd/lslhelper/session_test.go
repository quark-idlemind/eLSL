package main

import (
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// posixOnly skips a test on platforms without the FIFO/kill(2) primitives the
// terminal session relies on.
func posixOnly(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("FIFO rendezvous and PID liveness are POSIX-only")
	}
}

// TestStartTerminalRendezvous drives a real wrapper through the FIFO handshake:
// a "/bin/sh <runSh>" launcher runs the generated script, which reports its PID
// and execs a trivial editor ("true") that exits at once.  The helper should
// read a valid PID and then observe the editor exit via watchPID.
func TestStartTerminalRendezvous(t *testing.T) {
	posixOnly(t)
	scratch := filepath.Join(t.TempDir(), "s.elsl")
	cfg := &Config{Editor: "true", Launcher: "/bin/sh", Poll: 20 * time.Millisecond}

	sess, err := startSession(cfg, scratch)
	if err != nil {
		t.Fatalf("startSession: %v", err)
	}
	defer sess.cleanup(false)

	if sess.pid <= 0 {
		t.Fatalf("editor pid = %d, want > 0", sess.pid)
	}
	select {
	case <-sess.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("Done not closed after the editor exited")
	}
}

// TestStartTerminalTimeout uses a launcher that ignores its argument and never
// runs the wrapper, so no PID is ever reported and startTerminal must fail at
// the rendezvous timeout rather than hang.
func TestStartTerminalTimeout(t *testing.T) {
	posixOnly(t)
	old := rendezvousTimeout
	rendezvousTimeout = 150 * time.Millisecond
	defer func() { rendezvousTimeout = old }()

	scratch := filepath.Join(t.TempDir(), "s.elsl")
	cfg := &Config{Editor: "true", Launcher: "/usr/bin/true", Poll: 20 * time.Millisecond}

	if _, err := startSession(cfg, scratch); err == nil {
		t.Fatal("expected a rendezvous-timeout error, got nil")
	}
}
