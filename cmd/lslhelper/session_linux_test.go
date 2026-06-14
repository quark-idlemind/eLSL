//go:build linux

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestOpenTerminalLinux exercises the real Linux openTerminal path -- terminal
// resolution, terminalArgv, and exec.Command(...).Start() -- which the
// launcher-based rendezvous tests bypass.  It stands in a fake terminal that
// simply runs the wrapper it is handed: for the default template
// "<term> -e sh <runSh>" the wrapper path is the third argument, so the fake
// execs "sh <runSh>".  The wrapper reports its PID over the FIFO and execs the
// trivial editor "true", which exits at once, so watchPID closes Done.
//
// This is build-tagged linux and therefore does not run on a macOS dev host
// (where startSession would drive AppleScript); it provides the coverage on
// Linux/CI.
func TestOpenTerminalLinux(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "faketerm")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nexec \"$2\" \"$3\"\n"), 0700); err != nil {
		t.Fatal(err)
	}

	scratch := filepath.Join(dir, "s.elsl")
	cfg := &Config{Editor: "true", Terminal: fake, Poll: 20 * time.Millisecond}

	sess, err := startSession(cfg, scratch, "Greeter")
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
