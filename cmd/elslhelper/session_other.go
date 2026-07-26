//go:build !darwin && !linux && !windows

package main

import (
	"fmt"
	"os/exec"
	"runtime"
)

// openTerminal is unsupported outside macOS and Linux; use --gui with a
// blocking editor, or supply a launcher in the config.
func openTerminal(cfg *Config, runSh, title string) (*exec.Cmd, error) {
	return nil, fmt.Errorf("terminal launching is not supported on %s; use --gui or a launcher", runtime.GOOS)
}

// makeFifo, pidAlive, and killPID back the terminal-mode FIFO rendezvous and
// PID-liveness check, which need POSIX primitives unavailable here.  makeFifo
// fails so startTerminal stops cleanly (use --gui); killPID is a no-op, so GUI
// cleanup falls back to killing the launched child via *exec.Cmd directly.
func makeFifo(path string) error {
	return fmt.Errorf("named pipes are not supported on %s; use --gui or a launcher", runtime.GOOS)
}

func pidAlive(pid int) bool { return false }

func killPID(pid int) {}
