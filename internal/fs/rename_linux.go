//go:build linux

package fs

import "golang.org/x/sys/unix"

// RENAME_NOREPLACE makes collision detection atomic, including dangling symlinks.
func renameNoReplace(src, dst string) error {
	return unix.Renameat2(unix.AT_FDCWD, src, unix.AT_FDCWD, dst, unix.RENAME_NOREPLACE)
}
