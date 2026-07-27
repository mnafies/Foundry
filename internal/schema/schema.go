// Package schema centralises the on-disk schema versions of every structured
// Foundry runtime file.
//
// Foundry never silently migrates data. When it meets a version it does not
// understand it says so and stops, so a newer Foundry cannot quietly rewrite an
// older project — or an older Foundry misread a newer one.
package schema

import "fmt"

// Version is the schema version written by this build.
const Version = 1

// supported lists every version this build can read. Migrations will extend
// this set; they will never be applied implicitly.
var supported = map[int]bool{1: true}

// UnsupportedVersionError reports a runtime file this build cannot read.
type UnsupportedVersionError struct {
	Kind    string
	Version int
}

func (e *UnsupportedVersionError) Error() string {
	if e.Version == 0 {
		return fmt.Sprintf("%s: missing schema version (want %d)", e.Kind, Version)
	}
	return fmt.Sprintf("%s: unsupported schema version %d (this build supports %d)", e.Kind, e.Version, Version)
}

// Supported reports whether this build can read the given version.
func Supported(v int) bool { return supported[v] }

// Check validates a version read from disk. Kind names the file for the error
// message, e.g. "project state".
func Check(kind string, v int) error {
	if !Supported(v) {
		return &UnsupportedVersionError{Kind: kind, Version: v}
	}
	return nil
}
