package orchsync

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

// LockFile is the file that serialises synchronisation.
const LockFile = "sync.lock"

// StaleLockAge is how long a lock may go unrefreshed before it is treated as
// abandoned. It is generous on purpose: stealing a live lock is far worse than
// waiting for a dead one.
const StaleLockAge = 30 * time.Minute

// Lock records who is synchronising.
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

// Release removes the lock. It is safe to call more than once, and is called
// on both the success and the failure path.
func (h *Held) Release() {
	if h == nil || h.Path == "" {
		return
	}
	os.Remove(h.Path)
	h.Path = ""
}

// Acquire takes the synchronisation lock.
//
// The lock is a file created exclusively: two processes cannot both win. A
// lock whose owning process is gone and whose age is beyond StaleLockAge is
// reclaimed, because a machine that crashed mid-sync should not need manual
// repair — but a lock held by a living process is never taken.
func Acquire(dir, operationID string, pid int, host string, now time.Time) (*Held, error) {
	if err := storage.EnsureDir(dir); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, LockFile)

	if err := writeLock(path, Lock{OperationID: operationID, PID: pid, Host: host, AcquiredAt: now.UTC()}); err == nil {
		return &Held{Path: path, Lock: Lock{OperationID: operationID, PID: pid, Host: host, AcquiredAt: now.UTC()}}, nil
	} else if !errors.Is(err, fs.ErrExist) {
		return nil, err
	}

	existing, readErr := readLock(path)
	if readErr != nil {
		// An unreadable lock is still a lock: refuse rather than guess.
		return nil, fmt.Errorf("%w: %s exists but could not be read", ErrLocked, filepath.Base(path))
	}

	if !stale(existing, now) {
		return nil, fmt.Errorf(
			"%w: synchronization %s has been running since %s (pid %d on %s); wait for it to finish, or remove %s if you are certain it is dead",
			ErrLocked, existing.OperationID, existing.AcquiredAt.Format(time.RFC3339), existing.PID, existing.Host, path)
	}

	// The previous holder is gone: take over.
	if err := os.Remove(path); err != nil {
		return nil, fmt.Errorf("%w: reclaiming a stale lock: %v", ErrLocked, err)
	}
	lock := Lock{OperationID: operationID, PID: pid, Host: host, AcquiredAt: now.UTC()}
	if err := writeLock(path, lock); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLocked, err)
	}
	return &Held{Path: path, Lock: lock}, nil
}

// stale reports whether a lock may be reclaimed: its process must be gone and
// it must be old enough that a slow operation is not being interrupted.
func stale(lock Lock, now time.Time) bool {
	if now.Sub(lock.AcquiredAt) < StaleLockAge {
		return false
	}
	return !processAlive(lock.PID)
}

// processAlive reports whether a PID is still running. An unknown answer is
// treated as alive: the conservative direction.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	// On Unix a zero signal tests for existence without disturbing the target.
	return process.Signal(syscall.Signal(0)) == nil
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
