//go:build darwin

package main

import "os/exec"

// openTerminal opens a Terminal.app window running "sh <runSh>" via
// AppleScript.  This matches the existing macOS environment described in
// Helper.md.  osascript returns immediately; the sentinel removed by the
// wrapper's EXIT trap, not this process, signals that editing has ended.
//
// This is the only piece of the helper that differs between macOS and Linux.
// For a different terminal (e.g. iTerm) or a GUI editor, supply a launcher in
// the config or use --gui.
func openTerminal(cfg *Config, runSh string) (*exec.Cmd, error) {
	shellCmd := "exec /bin/sh " + shQuote(runSh)
	cmd := exec.Command("osascript",
		"-e", `tell application "Terminal"`,
		"-e", "activate",
		"-e", "do script "+appleQuote(shellCmd),
		"-e", "end tell",
	)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}
