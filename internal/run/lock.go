package run

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/mnafies/foundry/internal/storage"
)

// StaleLockAge is how long a lock may go unrefreshed before it is treated as
// abandoned. Generous on purpose: stealing a live lock is far worse than
// waiting for a dead one.
const StaleLockAge = 30 * time.Minute

// Lock records who is performing a run operation.
type Lock struct {
	OperationID string    `yaml:"operation_id" json:"operation_id"`
	PID         int       `yaml:"pid" json:"pid"`
	Host        string    `yaml:"host" json:"host"`
	AcquiredAt  time.Time `yaml:"acquired_at" json:"acquired_at"`
}

// Held describes a lock currently on disk.
type Held struct {
	Lock Lock
	Path string
}

// Release removes the lock. Safe to call more than once.
func (h *Held) Release() {
	if h == nil || h.Path == "" {
		return
	}
	os.Remove(h.Path)
	h.Path = ""
}

// AcquireLock takes a named lock (e.g. "run_<id>" for start/stop/resume/
// cleanup on one run, or "index" for index mutation) under the run store's
// locks directory.
//
// The lock is a file created exclusively: two processes cannot both win. A
// lock whose owning process is gone and whose age is beyond StaleLockAge is
// reclaimed, so a crashed operation does not require manual repair — but a
// lock held by a living process is never taken.
func (r *Repository) AcquireLock(name, operationID string, pid int, host string, now time.Time) (*Held, error) {
	dir := r.layout.LocksPath()
	if err := storage.EnsureDir(dir); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, sanitizeComponent(name)+".lock")

	lock := Lock{OperationID: operationID, PID: pid, Host: host, AcquiredAt: now.UTC()}
	if err := writeLock(path, lock); err == nil {
		return &Held{Path: path, Lock: lock}, nil
	} else if !errors.Is(err, fs.ErrExist) {
		return nil, err
	}

	existing, readErr := readLock(path)
	if readErr != nil {
		return nil, fmt.Errorf("%w: %s exists but could not be read", ErrLocked, filepath.Base(path))
	}
	if !staleLock(existing, now) {
		return nil, fmt.Errorf(
			"%w: %s has been running since %s (pid %d on %s); wait for it to finish",
			ErrLocked, existing.OperationID, existing.AcquiredAt.Format(time.RFC3339), existing.PID, existing.Host)
	}

	if err := os.Remove(path); err != nil {
		return nil, fmt.Errorf("%w: reclaiming a stale lock: %v", ErrLocked, err)
	}
	if err := writeLock(path, lock); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLocked, err)
	}
	return &Held{Path: path, Lock: lock}, nil
}

func staleLock(lock Lock, now time.Time) bool {
	if now.Sub(lock.AcquiredAt) < StaleLockAge {
		return false
	}
	return !processAlive(lock.PID)
}

func writeLock(path string, lock Lock) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, storage.FileMode)
	if err != nil {
		return err
	}
	defer file.Close()
	content := fmt.Sprintf("operation_id: %s\npid: %d\nhost: %s\nacquired_at: %s\n",
		lock.OperationID, lock.PID, lock.Host, lock.AcquiredAt.UTC().Format(time.RFC3339Nano))
	_, err = file.WriteString(content)
	return err
}

func readLock(path string) (Lock, error) {
	var lock Lock
	if err := storage.ReadYAML(path, &lock); err != nil {
		return Lock{}, err
	}
	return lock, nil
}

// processAlive reports whether a PID is still running. An unknown answer is
// treated as alive: the conservative direction, matching orchsync's lock.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return process.Signal(syscall.Signal(0)) == nil
}
