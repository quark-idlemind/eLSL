//go:build !windows

package main

import "os/exec"

// guiEditorCmd builds the command that launches a blocking GUI editor in --gui
// mode.  On POSIX the editor string is handed to "sh -c" so that a command with
// flags (e.g. "code -w") is word-split by the shell exactly as it would be at a
// prompt, and the scratch path is appended safely single-quoted.  The Windows
// build supplies its own guiEditorCmd that does not need a POSIX shell (see
// session_windows.go).
func guiEditorCmd(editor, scratch string) *exec.Cmd {
	return exec.Command("sh", "-c", editor+" "+shQuote(scratch))
}
