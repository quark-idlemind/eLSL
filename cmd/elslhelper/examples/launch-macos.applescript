-- Example macOS launcher for the eLSL editor helper.
--
-- Contract: the helper runs this script via osascript with ONE argument -- the
-- path of a wrapper shell script -- and expects it to be run in a new terminal
-- window.  The wrapper reports the editor's PID back to the helper and then
-- runs the editor; just run "sh <arg>" in a window.
--
-- Point the helper at this file with, in ~/.config/elsl/helper.conf:
--   launcher = ~/.config/elsl/launch.applescript
--
-- Replace the Terminal block to use iTerm, an alternative terminal, or a GUI
-- editor.

on run argv
	set theScript to item 1 of argv
	tell application "Terminal"
		activate
		do script "exec /bin/sh " & quoted form of theScript
	end tell
end run
