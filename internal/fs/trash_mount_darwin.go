//go:build darwin

package fs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

var trashMountRootFunc = trashMountRoot
var mountedVolumePaths = readMountedVolumePaths

func volumeTrashDirectories(path string) (string, string, error) {
	root, err := trashMountRootFunc(path)
	if err != nil {
		return "", "", err
	}
	if filepath.Clean(path) == root {
		return "", "", fmt.Errorf("refusing to trash a mounted filesystem root")
	}
	base := filepath.Join(root, fmt.Sprintf(".OFiles-Trash-%d", os.Getuid()))
	if err := ensurePrivateVolumeTrashDirectory(base); err != nil {
		return "", "", err
	}
	files, info := filepath.Join(base, "files"), filepath.Join(base, "info")
	if err := ensurePrivateVolumeTrashDirectory(files); err != nil {
		return "", "", err
	}
	if err := ensurePrivateVolumeTrashDirectory(info); err != nil {
		return "", "", err
	}
	return files, info, nil
}

func isMountedFilesystemRoot(path string) (bool, error) {
	root, err := trashMountRootFunc(path)
	if err != nil {
		return false, err
	}
	return filepath.Clean(path) == root, nil
}

func containsNestedMountedFilesystem(path string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return false, nil
	}
	root, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false, err
	}
	mounts, err := mountedVolumePaths()
	if err != nil {
		return false, err
	}
	root = filepath.Clean(root)
	for _, mount := range mounts {
		mount = filepath.Clean(mount)
		if mount == root {
			continue
		}
		relative, err := filepath.Rel(root, mount)
		if err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return true, nil
		}
	}
	return false, nil
}

func trashMountRoot(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", fmt.Errorf("cannot determine filesystem for %q", path)
	}
	device := stat.Dev
	current := filepath.Clean(path)
	for {
		parent := filepath.Dir(current)
		if parent == current {
			return current, nil
		}
		parentInfo, err := os.Stat(parent)
		if err != nil {
			return "", err
		}
		parentStat, ok := parentInfo.Sys().(*syscall.Stat_t)
		if !ok {
			return "", fmt.Errorf("cannot determine filesystem for %q", parent)
		}
		if parentStat.Dev != device {
			return current, nil
		}
		current = parent
	}
}

func readMountedVolumePaths() ([]string, error) {
	count, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil {
		return nil, err
	}
	for {
		capacity := count + 16
		if capacity < 16 {
			capacity = 16
		}
		if capacity > 65536 {
			return nil, fmt.Errorf("too many mounted filesystems to inspect safely")
		}
		stats := make([]unix.Statfs_t, capacity)
		count, err = unix.Getfsstat(stats, unix.MNT_NOWAIT)
		if err != nil {
			return nil, err
		}
		if count < len(stats) {
			paths := make([]string, 0, count)
			for _, stat := range stats[:count] {
				paths = append(paths, unix.ByteSliceToString(stat.Mntonname[:]))
			}
			return paths, nil
		}
	}
}

func ensurePrivateVolumeTrashDirectory(path string) error {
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
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) != os.Getuid() {
		return fmt.Errorf("trash directory %q is not owned by the current user", path)
	}
	if err := os.Chmod(path, 0o700); err != nil {
		return err
	}
	return nil
}

func ensureUserTrashDirectory(path string) error {
	return ensurePrivateVolumeTrashDirectory(path)
}
