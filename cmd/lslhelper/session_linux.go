//go:build linux

package main

import (
	"fmt"
	"os/exec"
)

// openTerminal opens a terminal emulator running "sh <runSh>".  This is the
// only piece of the helper that differs between Linux and macOS.  title is
// unused here -- on Linux the wrapper sets it via OSC (session.go) -- while the
// theme comes from --term-profile where the terminal supports it.
func openTerminal(cfg *Config, runSh, title string) (*exec.Cmd, error) {
	term := cfg.Terminal
	if term == "" {
		term = detectTerminal()
	}
	if term == "" {
		return nil, fmt.Errorf("no terminal emulator found; set 'terminal' in the config, use --gui, or provide a launcher")
	}
	argv := terminalArgv(term, runSh, cfg.Profile)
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
