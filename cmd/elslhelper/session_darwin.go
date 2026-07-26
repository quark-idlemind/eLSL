//go:build darwin

package main

import (
	"os/exec"
	"strings"
)

// terminalAppleScript opens a Terminal.app window, optionally applies a named
// settings-set and a locked custom title, then runs the wrapper in it.  Dynamic
// values arrive as argv, so they need no AppleScript-literal quoting; the shell
// command uses `quoted form of` (AppleScript's built-in POSIX quoter).  Nothing
// here depends on escaping a path or title.  The empty window is configured
// before the command runs, so the editor starts already themed and titled (no
// settling delay needed), and the title is locked so a full-screen editor like
// vim cannot override it -- the win over the wrapper's OSC title on macOS.
const terminalAppleScript = `on run argv
	set runSh to item 1 of argv
	set theTitle to item 2 of argv
	set theProfile to item 3 of argv
	tell application "Terminal"
		activate
		set w to do script ""
		if theProfile is not "" then
			try
				set current settings of w to settings set theProfile
			end try
		end if
		if theTitle is not "" then
			set title displays custom title of w to true
			set custom title of w to theTitle
		end if
		do script ("exec /bin/sh " & quoted form of runSh) in w
	end tell
end run
`

// openTerminal runs runSh in a new Terminal.app window via AppleScript piped on
// stdin ("osascript -"), passing the wrapper path, title, and profile as argv.
// title is applied here (locked) rather than only via the wrapper's OSC.  This
// is the only piece of the helper that differs between macOS and Linux.
//
// osascript returns immediately; the editor PID from the FIFO rendezvous, not
// this process, signals that editing has ended.  For a different terminal (e.g.
// iTerm) or a GUI editor, supply a launcher in the config or use --gui.
func openTerminal(cfg *Config, runSh, title string) (*exec.Cmd, error) {
	cmd := exec.Command("osascript", "-", runSh, title, cfg.Profile)
	cmd.Stdin = strings.NewReader(terminalAppleScript)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}
