package main

import "path/filepath"

// terminalArgv builds the argv to run "sh runSh" in the given terminal.  It is
// kept free of build tags (unlike its only caller, the Linux openTerminal) so
// the argv construction -- the part most likely to harbor a bug -- is unit
// testable on any platform.
//
// gnome-terminal forks a server unless --wait is given, so the helper would
// otherwise lose its child; --wait keeps it foreground (the editor PID reported
// over the rendezvous, not this child, is the source of truth either way).  A
// non-empty profile selects a named profile where the terminal supports it
// (gnome-terminal, konsole); xterm and most others have no portable profile
// flag, so it is ignored there -- use --launcher for full control.
func terminalArgv(term, runSh, profile string) []string {
	switch filepath.Base(term) {
	case "gnome-terminal":
		argv := []string{term}
		if profile != "" {
			argv = append(argv, "--profile", profile)
		}
		return append(argv, "--wait", "--", "sh", runSh)
	case "konsole":
		argv := []string{term}
		if profile != "" {
			argv = append(argv, "--profile", profile)
		}
		return append(argv, "-e", "sh", runSh)
	default:
		// xterm, x-terminal-emulator and most others accept -e.
		return []string{term, "-e", "sh", runSh}
	}
}
