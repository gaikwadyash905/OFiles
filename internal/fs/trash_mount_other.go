//go:build !linux && !darwin && !windows

package fs

import (
	"fmt"
	"os"
)

func volumeTrashDirectories(path string) (string, string, error) {
	return "", "", fmt.Errorf("per-volume trash is not supported on this platform")
}

func isMountedFilesystemRoot(path string) (bool, error) {
	return false, nil
}

func containsNestedMountedFilesystem(string) (bool, error) {
	return false, nil
}

func platformTrashDirectoryForPath(string) (string, bool, error) {
	return "", false, nil
}

func ensureUserTrashDirectory(path string) error {
	if err := os.Mkdir(path, 0o700); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("trash path %q is not a real directory", path)
	}
	return os.Chmod(path, 0o700)
}
