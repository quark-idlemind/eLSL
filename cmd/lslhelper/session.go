package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// rendezvousTimeout bounds how long startTerminal waits for the wrapper to
// report its PID.  The wrapper writes the PID before it even execs the editor,
// so exceeding this means the terminal almost certainly never launched (e.g. a
// misconfigured --terminal or launcher) rather than a slow editor.  It is a var
// only so tests can shorten it.
var rendezvousTimeout = 30 * time.Second

// Session represents one editing session.  It exposes a Done channel that is
// closed when the user has finished editing.  For a blocking GUI editor (e.g.
// "code -w", "subl -w") or a terminal session, that is when the editor process
// exits.
type Session struct {
	done  chan struct{}
	pid   int       // editor PID, watched for liveness (0 only on failure paths)
	runSh string    // generated wrapper script
	cmd   *exec.Cmd // terminal or GUI editor child (best-effort to reap)
}

// Done returns a channel closed when the editing session has ended.
func (s *Session) Done() <-chan struct{} { return s.done }

// cleanup terminates the editor and removes the helper's scratch files.  Killing
// is best effort: on a normal exit the editor is already gone (killPID is then a
// no-op); on a signal-driven shutdown it tears the editor down.
func (s *Session) cleanup(keep bool) {
	killPID(s.pid)
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	if s.runSh != "" && !keep {
		os.Remove(s.runSh)
	}
}

// startSession launches the editor on the scratch file.  In GUI mode a blocking
// editor (e.g. "code -w", "subl -w") must not return until editing ends.  In
// terminal mode a wrapper reports the editor PID over a FIFO rendezvous and
// the helper watches that PID for liveness.  Only how the terminal window is
// opened differs by platform.
func startSession(cfg *Config, scratch, name string) (*Session, error) {
	if cfg.GUI {
		return startGUI(cfg, scratch)
	}
	return startTerminal(cfg, scratch, name)
}

// stripControl removes control bytes (including ESC and BEL) so a value placed
// in an OSC escape cannot break the sequence or inject its own.
func stripControl(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
}

// titleFor renders the terminal-title text by substituting the script name for
// %s in the configured format, or returns "" when titling is disabled (an empty
// format).
func titleFor(format, name string) string {
	if format == "" {
		return ""
	}
	return stripControl(strings.ReplaceAll(format, "%s", name))
}

// oscLine returns a shell line that emits an "OSC <code>;<value> BEL" escape, or
// "" when value is empty.  The value is sanitized and passed as a printf
// argument (not interpolated into the format), so a '%' or quote in it is
// literal and cannot break the sequence.
func oscLine(code int, value string) string {
	value = stripControl(value)
	if value == "" {
		return ""
	}
	return fmt.Sprintf("printf '\\033]%d;%%s\\007' %s\n", code, shQuote(value))
}

// wrapperScript builds the run.sh contents.  It first changes to the working
// directory (so a terminal editor, which runs in a fresh shell that does not
// inherit the helper's cwd, picks up editor config there), then emits OSC
// escapes to set the background (11), foreground (10), and window title (0)
// where configured -- honored by xterm, gnome-terminal, konsole, and iTerm
// (Terminal.app ignores the colors; macOS sets title and theme via AppleScript
// instead, see session_darwin.go).  The script then reports its PID over the
// FIFO and becomes the editor.
func wrapperScript(fifo, editor, scratch, title, bg, fg, workdir string) string {
	s := "#!/bin/sh\n"
	if workdir != "" {
		s += "cd " + shQuote(workdir) + "\n"
	}
	s += oscLine(11, bg) + oscLine(10, fg) + oscLine(0, title)
	s += fmt.Sprintf("echo $$ > %s\nexec %s %s\n", shQuote(fifo), editor, shQuote(scratch))
	return s
}

func startGUI(cfg *Config, scratch string) (*Session, error) {
	// guiEditorCmd is platform-specific: POSIX runs the editor through "sh -c"
	// so a command like "code -w" is word-split by a shell; Windows builds a
	// "cmd /S /c" line instead so no POSIX sh is required (see session_posix.go
	// and session_windows.go).
	cmd := guiEditorCmd(cfg.Editor, scratch)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	s := &Session{done: make(chan struct{}), pid: cmd.Process.Pid, cmd: cmd}
	go func() {
		_ = cmd.Wait()
		close(s.done)
	}()
	return s, nil
}

func startTerminal(cfg *Config, scratch, name string) (*Session, error) {
	// The wrapper writes its own PID -- which exec(2) turns into the editor's --
	// to this FIFO, then becomes the editor.  Closing the FIFO after the write
	// and exec'ing leaves a single process to watch and no helper running
	// alongside the editor (so nothing depends on what the editor does with
	// inherited file descriptors).
	// The fifo and run.sh carry the helper's PID: concurrent sessions can share
	// one scratch file (same script edited twice), and their launch handshakes
	// must not tread on each other.
	fifo := fmt.Sprintf("%s.%d.fifo", scratch, os.Getpid())
	os.Remove(fifo) // a stale pipe from a crashed run would wedge mkfifo
	if err := makeFifo(fifo); err != nil {
		return nil, err
	}

	runSh := fmt.Sprintf("%s.%d.run.sh", scratch, os.Getpid())
	title := titleFor(cfg.Title, name)
	content := wrapperScript(fifo, cfg.Editor, scratch, title, cfg.Bg, cfg.Fg, cfg.WorkDir)
	if err := os.WriteFile(runSh, []byte(content), 0700); err != nil {
		os.Remove(fifo)
		return nil, err
	}

	// Read the PID in a goroutine: opening a FIFO for reading blocks until a
	// writer (the wrapper) appears, which is exactly the startup handshake.
	pidCh := make(chan int, 1)
	errCh := make(chan error, 1)
	go func() {
		f, err := os.OpenFile(fifo, os.O_RDONLY, 0)
		if err != nil {
			errCh <- err
			return
		}
		defer f.Close()
		var pid int
		if _, err := fmt.Fscan(f, &pid); err != nil {
			errCh <- fmt.Errorf("reading editor pid from rendezvous: %v", err)
			return
		}
		pidCh <- pid
	}()

	var cmd *exec.Cmd
	var err error
	if cfg.Launcher != "" {
		cmd, err = runLauncher(cfg.Launcher, runSh)
	} else {
		cmd, err = openTerminal(cfg, runSh, title)
	}
	if err != nil {
		os.Remove(fifo)
		os.Remove(runSh)
		return nil, err
	}
	// Reap the launched child so it cannot linger as a zombie.  This is not the
	// completion signal (we watch the editor PID for that); it only matters if a
	// launcher makes the wrapper a direct child of the helper -- the normal
	// launchers run the editor inside the terminal's own process tree, which
	// reaps it there.  A zombie would otherwise answer kill(2) as still alive.
	go func() { _ = cmd.Wait() }()

	// Wait for the wrapper to report in, or give up if the terminal never ran.
	// On timeout the reader goroutine stays parked in open(2) -- unlinking the
	// FIFO will not wake it -- but that is harmless because a rendezvous failure
	// is fatal and the process is about to exit.
	abort := func(e error) (*Session, error) {
		if cmd != nil && cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		os.Remove(fifo)
		os.Remove(runSh)
		return nil, e
	}
	var pid int
	select {
	case pid = <-pidCh:
	case err = <-errCh:
		return abort(err)
	case <-time.After(rendezvousTimeout):
		return abort(fmt.Errorf("editor did not start within %v (terminal failed to launch?)", rendezvousTimeout))
	}

	os.Remove(fifo) // handshake complete; the pipe is no longer needed
	s := &Session{done: make(chan struct{}), pid: pid, runSh: runSh, cmd: cmd}
	go s.watchPID(cfg.Poll)
	return s, nil
}

// watchPID closes Done once the editor process exits -- for any reason,
// including a SIGKILL that an EXIT-trap sentinel could not have observed.
func (s *Session) watchPID(poll time.Duration) {
	t := time.NewTicker(poll)
	defer t.Stop()
	for range t.C {
		if !pidAlive(s.pid) {
			close(s.done)
			return
		}
	}
}

// runLauncher invokes a user-supplied launcher.  The launcher receives a
// single argument: the path of a shell script it must run in a new terminal
// window (i.e. "sh <arg>").  A ".scpt"/".applescript" launcher is run via
// osascript; anything else is executed directly.
func runLauncher(launcher, runSh string) (*exec.Cmd, error) {
	var cmd *exec.Cmd
	if strings.HasSuffix(launcher, ".scpt") || strings.HasSuffix(launcher, ".applescript") {
		cmd = exec.Command("osascript", launcher, runSh)
	} else {
		cmd = exec.Command(launcher, runSh)
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}
