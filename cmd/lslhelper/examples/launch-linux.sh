#!/bin/sh
# Example Linux launcher for the lslparse editor helper.
#
# Contract: the helper invokes this script with ONE argument -- the path of a
# wrapper shell script -- and expects it to be run in a new terminal window.
# The wrapper reports the editor's PID back to the helper and then runs the
# editor; do not modify it, just run "sh <arg>" inside a terminal.
#
# Point the helper at this file with, in ~/.config/lslparse/helper.conf:
#   launcher = ~/.config/lslparse/launch.sh
#
# Edit the terminal command below to taste.

exec xterm -e sh "$1"

# Alternatives:
#   exec gnome-terminal --wait -- sh "$1"
#   exec konsole -e sh "$1"
#   exec x-terminal-emulator -e sh "$1"
