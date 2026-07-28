//go:build windows

package runner

import (
	"os"
	"os/exec"
)

// setProcessGroup is a no-op on Windows: os/exec's job-object support would
// be needed for equivalent process-tree control, which this release does not
// implement. A provider CLI that spawns further children may leave them
// running after Stop on Windows — a documented limitation, not a silent gap.
func setProcessGroup(cmd *exec.Cmd) {}

// terminate has no graceful equivalent to SIGTERM on Windows through
// os/exec; this falls back to an immediate, forceful termination. Grace
// periods configured for stop are therefore not honoured on Windows in this
// release.
func terminate(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}

// forceKill terminates the process. Windows has no separate SIGKILL
// semantics; this is the same operation as terminate.
func forceKill(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}

// TerminatePID has no graceful equivalent on Windows; it kills the process
// outright. See terminate's doc comment for why grace periods are not
// honoured on Windows in this release.
func TerminatePID(pid int) error {
	process, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return process.Kill()
}

// ForceKillPID kills the process. Same operation as TerminatePID on Windows.
func ForceKillPID(pid int) error {
	return TerminatePID(pid)
}
