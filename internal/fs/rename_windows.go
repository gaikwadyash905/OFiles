//go:build windows

package fs

import "golang.org/x/sys/windows"

// MoveFileW rejects an existing destination. os.Rename replaces existing
// files on Windows, which is unsafe for Trash restores and collision checks.
func renameNoReplace(src, dst string) error {
	source, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	destination, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	return windows.MoveFile(source, destination)
}
