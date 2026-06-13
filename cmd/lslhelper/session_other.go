//go:build !darwin && !linux

package main

import (
	"fmt"
	"os/exec"
	"runtime"
)

// openTerminal is unsupported outside macOS and Linux; use --gui with a
// blocking editor, or supply a launcher in the config.
func openTerminal(cfg *Config, runSh string) (*exec.Cmd, error) {
	return nil, fmt.Errorf("terminal launching is not supported on %s; use --gui or a launcher", runtime.GOOS)
}
