// Package project resolves where a project lives and describes its identity.
package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrNotARepository reports that no Git repository contains the starting
// directory. Foundry anchors a project to a repository, so this is a typed
// error every caller can react to.
var ErrNotARepository = errors.New("not inside a git repository")

// gitMarker is the name Git uses for both the repository directory and the
// worktree/submodule pointer file.
const gitMarker = ".git"

// Discover walks upward from start until it finds a Git marker and returns the
// absolute path of the repository root.
//
// The marker is a directory in a normal clone and a regular file ("gitdir: …")
// in a linked worktree or submodule; both are accepted. Discovery is done by
// walking the tree rather than shelling out to "git rev-parse", so it works
// with no Git binary installed and cannot be influenced by Git configuration.
func Discover(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", start, err)
	}

	for {
		marker := filepath.Join(dir, gitMarker)
		if info, err := os.Lstat(marker); err == nil {
			if info.IsDir() || info.Mode().IsRegular() {
				return dir, nil
			}
		}

		parent := filepath.Dir(dir)
		if parent == dir { // reached the filesystem root
			return "", fmt.Errorf("%w: searched from %s upwards", ErrNotARepository, start)
		}
		dir = parent
	}
}

// DiscoverFromWD resolves the repository root containing the working directory.
func DiscoverFromWD() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("resolve working directory: %w", err)
	}
	return Discover(wd)
}
