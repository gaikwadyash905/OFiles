package fs

import (
	"fmt"
	"os"
	"path/filepath"
)

// Chmod changes permissions on a single path, refusing to follow symbolic
// links so a permission command cannot silently modify a link target.
func Chmod(path string, mode os.FileMode) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("inspect %q: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to change permissions through symbolic link %q", path)
	}
	if err := os.Chmod(path, mode); err != nil {
		return fmt.Errorf("change permissions for %q: %w", path, err)
	}
	InvalidateDirCache(filepath.Dir(path))
	return nil
}
