package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Session represents one editing session.  It exposes a Done channel that is
// closed when the user has finished editing (the editor or its terminal
// window has exited).
type Session struct {
	done     chan struct{}
	sentinel string    // file removed by the inner shell when editing ends
	runSh    string    // generated wrapper script
	cmd      *exec.Cmd // terminal or GUI editor child (best-effort to reap)
}

// Done returns a channel closed when the editing session has ended.
func (s *Session) Done() <-chan struct{} { return s.done }

// cleanup reaps the launched process and removes the helper's scratch files.
func (s *Session) cleanup(keep bool) {
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	if s.sentinel != "" {
		os.Remove(s.sentinel)
	}
	if s.runSh != "" && !keep {
		os.Remove(s.runSh)
	}
}

// startSession launches the editor on the scratch file.  In GUI mode the
// editor is run directly as a foreground child (it must block, e.g. "code
// -w"); otherwise a terminal window runs a generated wrapper script whose EXIT
// trap removes a sentinel file -- the uniform, cross-platform completion
// signal.  Only how the terminal window is opened differs by platform.
func startSession(cfg *Config, scratch string) (*Session, error) {
	if cfg.GUI {
		return startGUI(cfg, scratch)
	}
	return startTerminal(cfg, scratch)
}

func startGUI(cfg *Config, scratch string) (*Session, error) {
	cmd := exec.Command("sh", "-c", cfg.Editor+" "+shQuote(scratch))
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	s := &Session{done: make(chan struct{}), cmd: cmd}
	go func() {
		_ = cmd.Wait()
		close(s.done)
	}()
	return s, nil
}

func startTerminal(cfg *Config, scratch string) (*Session, error) {
	sentinel := scratch + ".session"
	if err := os.WriteFile(sentinel, []byte{}, 0644); err != nil {
		return nil, err
	}
	// The EXIT trap fires on a normal editor exit and on SIGHUP/SIGTERM (e.g.
	// the user closing the window), so the sentinel is removed in all but a
	// SIGKILL.  $S holds the (already shell-quoted) sentinel path to avoid
	// nesting quotes inside the trap action.
	runSh := scratch + ".run.sh"
	content := fmt.Sprintf("#!/bin/sh\nS=%s\ntrap 'rm -f \"$S\"' EXIT\n%s %s\n",
		shQuote(sentinel), cfg.Editor, shQuote(scratch))
	if err := os.WriteFile(runSh, []byte(content), 0700); err != nil {
		os.Remove(sentinel)
		return nil, err
	}

	var cmd *exec.Cmd
	var err error
	if cfg.Launcher != "" {
		cmd, err = runLauncher(cfg.Launcher, runSh)
	} else {
		cmd, err = openTerminal(cfg, runSh)
	}
	if err != nil {
		os.Remove(sentinel)
		os.Remove(runSh)
		return nil, err
	}

	s := &Session{done: make(chan struct{}), sentinel: sentinel, runSh: runSh, cmd: cmd}
	go s.watchSentinel(cfg.Poll)
	return s, nil
}

// watchSentinel closes Done once the sentinel file disappears.
func (s *Session) watchSentinel(poll time.Duration) {
	t := time.NewTicker(poll)
	defer t.Stop()
	for range t.C {
		if _, err := os.Stat(s.sentinel); os.IsNotExist(err) {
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
