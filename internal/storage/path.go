package storage

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// ErrUnsafePath reports a configured path that would escape its base
// directory, or is otherwise not a plain relative path.
var ErrUnsafePath = errors.New("unsafe path")

// SafeJoin resolves rel against base, refusing anything that escapes base.
//
// Configured paths in config.yaml are attacker-influenced input as soon as a
// project is cloned from elsewhere: "../../.ssh/id_rsa" must never resolve.
// Absolute paths are refused too — runtime paths are relative to .foundry so a
// project stays portable between machines.
func SafeJoin(base, rel string) (string, error) {
	if rel == "" {
		return "", fmt.Errorf("%w: empty path", ErrUnsafePath)
	}
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "~") {
		return "", fmt.Errorf("%w: %q must be relative to the runtime directory", ErrUnsafePath, rel)
	}
	if strings.ContainsRune(rel, 0) {
		return "", fmt.Errorf("%w: %q contains a null byte", ErrUnsafePath, rel)
	}

	cleanBase := filepath.Clean(base)
	joined := filepath.Clean(filepath.Join(cleanBase, rel))

	if joined != cleanBase && !strings.HasPrefix(joined, cleanBase+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: %q escapes %s", ErrUnsafePath, rel, cleanBase)
	}
	if joined == cleanBase {
		return "", fmt.Errorf("%w: %q resolves to the runtime directory itself", ErrUnsafePath, rel)
	}
	return joined, nil
}
