//go:build darwin || linux

package main

import "syscall"

// makeFifo creates the named pipe used as the startup rendezvous between the
// helper and the wrapper script (which writes the editor PID into it).
func makeFifo(path string) error {
	return syscall.Mkfifo(path, 0600)
}

// pidAlive reports whether a process with the given PID exists.  Signal 0 does
// the kernel's permission/existence check without delivering a signal: nil
// means the process exists, EPERM means it exists but we may not signal it, and
// ESRCH means it is gone.
func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// killPID asks the process to terminate (best effort; a no-op for pid <= 0).
func killPID(pid int) {
	if pid > 0 {
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}
}
