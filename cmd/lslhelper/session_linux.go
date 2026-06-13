//go:build linux

package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
)

// openTerminal opens a terminal emulator running "sh <runSh>".  This is the
// only piece of the helper that differs between Linux and macOS.
func openTerminal(cfg *Config, runSh string) (*exec.Cmd, error) {
	term := cfg.Terminal
	if term == "" {
		term = detectTerminal()
	}
	if term == "" {
		return nil, fmt.Errorf("no terminal emulator found; set 'terminal' in the config, use --gui, or provide a launcher")
	}
	argv := terminalArgv(term, runSh)
	cmd := exec.Command(argv[0], argv[1:]...)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

// detectTerminal returns the first known terminal emulator found on PATH.
func detectTerminal() string {
	for _, t := range []string{"x-terminal-emulator", "gnome-terminal", "konsole", "xterm"} {
		if p, err := exec.LookPath(t); err == nil {
			return p
		}
	}
	return ""
}

// terminalArgv builds the argv to run "sh runSh" in the given terminal.
// gnome-terminal forks a server unless --wait is given, so the helper would
// otherwise lose its child; --wait keeps it foreground (the editor PID reported
// over the rendezvous, not this child, is the source of truth either way).
func terminalArgv(term, runSh string) []string {
	switch filepath.Base(term) {
	case "gnome-terminal":
		return []string{term, "--wait", "--", "sh", runSh}
	default:
		// xterm, konsole, x-terminal-emulator and most others accept -e.
		return []string{term, "-e", "sh", runSh}
	}
}
