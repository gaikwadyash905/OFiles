//go:build !windows

package fs

import "os"

func isPlatformSymlink(string) bool { return false }

func createSymlink(target, path string) error {
	return os.Symlink(target, path)
}
