//go:build darwin

package fs

import "golang.org/x/sys/unix"

// RENAME_EXCL atomically rejects an existing destination, including symlinks.
func renameNoReplace(src, dst string) error {
	return unix.RenamexNp(src, dst, unix.RENAME_EXCL)
}
