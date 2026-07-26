//go:build windows

// Windows session backend.  UNTESTED: this file compiles and is written to the
// documented Win32 semantics, but it has not been exercised on a real Windows
// machine.  See Documentation/Windows-Port.md.  Only --gui mode is supported;
// terminal-window mode (the POSIX FIFO/sh-wrapper rendezvous) is deliberately
// not ported -- makeFifo and openTerminal fail cleanly and steer the user to
// --gui.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// guiEditorCmd builds the command that launches a blocking GUI editor in --gui
// mode without requiring a POSIX shell.  It runs the editor through
// "cmd /S /c <line>": the /S flag gives cmd.exe deterministic quote handling --
// it strips exactly the first and last quote of the remainder and runs what is
// left verbatim -- so wrapping the whole command in one outer pair of quotes
// preserves any inner quoting (an editor path or the scratch path that itself
// contains spaces).  The line is passed via SysProcAttr.CmdLine so Go's own
// argument quoter does not re-escape it and fight cmd.exe's parser.
func guiEditorCmd(editor, scratch string) *exec.Cmd {
	// Result: cmd /S /c "<editor> "<scratch>""
	line := `cmd /S /c "` + editor + ` "` + scratch + `""`
	cmd := exec.Command("cmd") // resolves cmd.exe; CmdLine overrides the argv
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}
	return cmd
}

// makeFifo has no Windows equivalent for the terminal-mode rendezvous, so it
// fails and thereby makes startTerminal stop cleanly.  The message points at
// the supported path (--gui); terminal-window editing is not ported on Windows.
func makeFifo(path string) error {
	return fmt.Errorf("terminal mode is not supported on Windows; run with --gui and a blocking editor (e.g. --editor \"code -w\")")
}

// openTerminal is unreachable in practice (startTerminal fails earlier at
// makeFifo) but is provided for completeness and to keep the same clear
// guidance if that ordering ever changes.
func openTerminal(cfg *Config, runSh, title string) (*exec.Cmd, error) {
	return nil, fmt.Errorf("terminal mode is not supported on Windows; use --gui")
}

// pidAlive backs the terminal-mode PID-liveness poll, which never runs on
// Windows (makeFifo already blocked terminal mode), so a stub is sufficient.  A
// real implementation would OpenProcess + GetExitCodeProcess via
// golang.org/x/sys/windows; that dependency is intentionally not pulled in for
// code that cannot execute here.  GUI mode does not use pidAlive at all -- it
// waits on the editor process via *exec.Cmd.Wait.
func pidAlive(pid int) bool { return false }

// killPID best-effort terminates the editor during cleanup.  os.FindProcess on
// Windows opens a real process handle, so Kill (TerminateProcess) works without
// pulling in golang.org/x/sys/windows.  GUI cleanup also kills the *exec.Cmd
// child directly, so this is belt-and-suspenders.
func killPID(pid int) {
	if pid <= 0 {
		return
	}
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
}
