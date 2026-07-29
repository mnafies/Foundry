//go:build !windows

package runner

import (
	"os/exec"
	"syscall"
)

// setProcessGroup arranges for the started process to lead its own process
// group, so terminating it can also reach children it spawns (a provider
// CLI wrapping another tool) rather than leaving them orphaned.
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// terminate sends SIGTERM to the process group, giving the provider CLI a
// chance to exit cleanly.
func terminate(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
}

// forceKill sends SIGKILL to the process group.
func forceKill(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

// TerminatePID sends SIGTERM to the process group of a PID recorded on
// disk — used by "run stop", which has no in-memory handle on the process
// that "run start" launched, only its persisted PID.
func TerminatePID(pid int) error {
	if pid <= 0 {
		return nil
	}
	return syscall.Kill(-pid, syscall.SIGTERM)
}

// ForceKillPID sends SIGKILL to the process group of a PID recorded on disk.
func ForceKillPID(pid int) error {
	if pid <= 0 {
		return nil
	}
	return syscall.Kill(-pid, syscall.SIGKILL)
}
