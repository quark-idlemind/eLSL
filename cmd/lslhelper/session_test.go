package main

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestTitleFor(t *testing.T) {
	for _, tt := range []struct {
		format, name, want string
	}{
		{"%s", "Greeter", "Greeter"},           // default: bare name
		{"lsl: %s", "Greeter", "lsl: Greeter"}, // prefixed
		{"", "Greeter", ""},                    // disabled
		{"%s", "a/b Greeter", "a/b Greeter"},   // slashes and spaces are fine
		{"%s", "Gr\x07ee\x1bter", "Greeter"},   // control chars stripped (no injection)
		// SL names keep apostrophes and spaces (it strips * and "); both must
		// pass through untouched -- the wrapper quoting makes them shell-safe.
		{"%s", `This isn't a very nice name`, `This isn't a very nice name`},
		{"lsl: %s", `O'Brien`, `lsl: O'Brien`},
	} {
		if got := titleFor(tt.format, tt.name); got != tt.want {
			t.Errorf("titleFor(%q, %q) = %q, want %q", tt.format, tt.name, got, tt.want)
		}
	}
}

// TestTerminalArgv covers the Linux terminal argv templates -- including the
// --term-profile insertion and the gnome-terminal "--" separator -- which the
// live launch tests cannot reach without a real terminal on a Linux display.
// terminalArgv is build-tag-free precisely so this runs everywhere.
func TestTerminalArgv(t *testing.T) {
	for _, tt := range []struct {
		name          string
		term, profile string
		want          []string
	}{
		{"xterm", "/usr/bin/xterm", "", []string{"/usr/bin/xterm", "-e", "sh", "/r.sh"}},
		{"xterm ignores profile", "xterm", "LSL", []string{"xterm", "-e", "sh", "/r.sh"}},
		{"x-terminal-emulator", "x-terminal-emulator", "", []string{"x-terminal-emulator", "-e", "sh", "/r.sh"}},
		{"gnome-terminal", "/usr/bin/gnome-terminal", "", []string{"/usr/bin/gnome-terminal", "--wait", "--", "sh", "/r.sh"}},
		{"gnome-terminal profile", "gnome-terminal", "LSL", []string{"gnome-terminal", "--profile", "LSL", "--wait", "--", "sh", "/r.sh"}},
		{"konsole", "konsole", "", []string{"konsole", "-e", "sh", "/r.sh"}},
		{"konsole profile", "/usr/bin/konsole", "LSL", []string{"/usr/bin/konsole", "--profile", "LSL", "-e", "sh", "/r.sh"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := terminalArgv(tt.term, "/r.sh", tt.profile)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("terminalArgv(%q, _, %q) = %v, want %v", tt.term, tt.profile, got, tt.want)
			}
		})
	}
}

func TestWrapperScript(t *testing.T) {
	with := wrapperScript("/t/x.fifo", "vi", "/t/x.elsl", "Greeter", "#002b36", "grey", "/work dir")
	for _, want := range []string{
		`cd '/work dir'`,                    // working directory
		`printf '\033]11;%s\007' '#002b36'`, // background (OSC 11)
		`printf '\033]10;%s\007' 'grey'`,    // foreground (OSC 10)
		`printf '\033]0;%s\007' 'Greeter'`,  // title (OSC 0)
		`echo $$ > '/t/x.fifo'`,
		`exec vi '/t/x.elsl'`,
	} {
		if !strings.Contains(with, want) {
			t.Errorf("wrapper missing %q:\n%s", want, with)
		}
	}

	// Empty title/bg/fg/workdir omit their lines entirely.
	without := wrapperScript("/t/x.fifo", "vi", "/t/x.elsl", "", "", "", "")
	if strings.Contains(without, "printf") || strings.Contains(without, "cd ") {
		t.Errorf("wrapper should have no OSC/cd lines when all disabled:\n%s", without)
	}
}

// TestWrapperScriptShellSafe runs a generated wrapper through a real /bin/sh
// with a title that contains an apostrophe (a name shape Second Life actually
// produces, e.g. "This isn't a very nice name").  A quoting bug would either
// make the script fail to parse or mangle the emitted title; we assert it runs
// and the OSC sequence carries the name verbatim.  The editor is "true" and the
// FIFO path is a plain temp file, so "echo $$ >" just writes to it and exits.
func TestWrapperScriptShellSafe(t *testing.T) {
	posixOnly(t)
	dir := t.TempDir()
	name := `This isn't a "nice" name`
	script := wrapperScript(filepath.Join(dir, "x.fifo"), "true", filepath.Join(dir, "x.elsl"), titleFor("%s", name), "", "", "")

	out, err := exec.Command("sh", "-c", script).CombinedOutput()
	if err != nil {
		t.Fatalf("wrapper failed to run (quoting bug?): %v\nscript:\n%s\noutput: %q", err, script, out)
	}
	if want := "\033]0;" + name + "\a"; !strings.Contains(string(out), want) {
		t.Errorf("title not emitted intact:\n got %q\nwant substring %q", out, want)
	}
}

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

	if _, err := startSession(cfg, scratch, "Greeter"); err == nil {
		t.Fatal("expected a rendezvous-timeout error, got nil")
	}
}
