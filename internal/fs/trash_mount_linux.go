//go:build linux

package fs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

var trashMountRootFunc = trashMountRoot
var readMountInfo = func() ([]byte, error) { return os.ReadFile("/proc/self/mountinfo") }

func volumeTrashDirectories(path string) (string, string, error) {
	mountRoot, err := trashMountRootFunc(path)
	if err != nil {
		return "", "", err
	}
	if filepath.Clean(path) == mountRoot {
		return "", "", fmt.Errorf("refusing to trash a mounted filesystem root")
	}
	return volumeTrashDirectoriesAtRoot(mountRoot)
}

func volumeTrashDirectoriesAtRoot(mountRoot string) (string, string, error) {
	base := filepath.Join(mountRoot, fmt.Sprintf(".Trash-%d", os.Getuid()))
	if err := ensurePrivateTrashDirectory(base); err != nil {
		return "", "", err
	}
	files, info := filepath.Join(base, "files"), filepath.Join(base, "info")
	if err := ensurePrivateTrashDirectory(files); err != nil {
		return "", "", err
	}
	if err := ensurePrivateTrashDirectory(info); err != nil {
		return "", "", err
	}
	return files, info, nil
}

func platformTrashDirectoryForPath(path string) (string, bool, error) {
	if path == "" {
		return "", false, nil
	}
	userFiles, _, err := ensureUserTrashDirectories()
	if err != nil {
		return "", true, err
	}
	userRoot, err := trashMountRootFunc(userFiles)
	if err != nil {
		return "", true, err
	}
	currentPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", true, fmt.Errorf("resolve current path for Trash: %w", err)
	}
	currentRoot, err := trashMountRootFunc(currentPath)
	if err != nil {
		return "", true, err
	}
	if filepath.Clean(userRoot) == filepath.Clean(currentRoot) {
		return "", false, nil
	}
	files, _, err := volumeTrashDirectoriesAtRoot(currentRoot)
	return files, true, err
}

func isMountedFilesystemRoot(path string) (bool, error) {
	root, err := trashMountRootFunc(path)
	if err != nil {
		return false, err
	}
	return filepath.Clean(path) == filepath.Clean(root), nil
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
	mountInfo, err := readMountInfo()
	if err != nil {
		return false, err
	}
	return containsNestedMountpoint(root, mountInfo), nil
}

func containsNestedMountpoint(root string, mountInfo []byte) bool {
	root = filepath.Clean(root)
	unescape := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	for _, line := range strings.Split(string(mountInfo), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		mountpoint := filepath.Clean(unescape.Replace(fields[4]))
		if mountpoint == root {
			continue
		}
		relative, err := filepath.Rel(root, mountpoint)
		if err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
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

func ensurePrivateTrashDirectory(path string) error {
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
	return ensurePrivateTrashDirectory(path)
}
