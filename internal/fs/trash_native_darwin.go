//go:build darwin

package fs

import (
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf8"
)

var moveToNativeTrash = nativeTrashItem
var finderTrashDirectory = nativeTrashDirectory

func moveToSystemTrash(path string) (TrashEntry, bool, error) {
	if os.Getenv("OFILES_TRASH_MODE") == "managed" || !nativeTrashEnabled || !utf8.ValidString(path) {
		return TrashEntry{}, false, nil
	}
	root, err := isMountedFilesystemRoot(path)
	if err != nil {
		return TrashEntry{}, true, err
	}
	if root {
		return TrashEntry{}, true, fmt.Errorf("refusing to trash a mounted filesystem root")
	}
	trashedPath, err := moveToNativeTrash(path)
	if err != nil {
		return TrashEntry{}, true, err
	}
	trashedPath, err = filepath.Abs(trashedPath)
	if err != nil {
		return TrashEntry{}, true, fmt.Errorf("native Trash API returned an invalid path: %w", err)
	}
	trashedPath = filepath.Clean(trashedPath)
	if _, err := os.Lstat(trashedPath); err != nil {
		return TrashEntry{}, true, fmt.Errorf("native Trash moved %q but returned an uninspectable path %q: %w", path, trashedPath, err)
	}
	infoPath, err := writeSystemTrashMetadata(path, trashedPath)
	if err != nil {
		rollbackErr := renameFileNoReplace(trashedPath, path)
		if rollbackErr != nil {
			return TrashEntry{}, true, fmt.Errorf("native Trash moved %q to %q but metadata failed (%v) and rollback failed: %w", path, trashedPath, err, rollbackErr)
		}
		return TrashEntry{}, true, fmt.Errorf("write native Trash metadata: %w", err)
	}
	return TrashEntry{OriginalPath: path, TrashedPath: trashedPath, InfoPath: infoPath}, true, nil
}

func systemTrashDirectory() (string, bool, error) {
	return platformTrashDirectoryForPath("")
}

func platformTrashDirectoryForPath(path string) (string, bool, error) {
	if os.Getenv("OFILES_TRASH_MODE") == "managed" || !nativeTrashEnabled {
		return "", false, nil
	}
	trashPath := path
	var err error
	if trashPath == "" {
		trashPath, err = os.UserHomeDir()
		if err != nil {
			return "", true, err
		}
	}
	trashPath, err = filepath.EvalSymlinks(trashPath)
	if err != nil {
		return "", true, fmt.Errorf("resolve current path for Trash: %w", err)
	}
	trashPath, err = finderTrashDirectory(trashPath)
	if err != nil {
		return "", true, err
	}
	trashPath, err = filepath.Abs(trashPath)
	if err != nil {
		return "", true, fmt.Errorf("resolve Finder Trash directory: %w", err)
	}
	trashPath = filepath.Clean(trashPath)
	info, err := os.Lstat(trashPath)
	if err != nil {
		return "", true, fmt.Errorf("inspect Finder Trash directory: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", true, fmt.Errorf("Finder Trash path %q is not a real directory", trashPath)
	}
	return trashPath, true, nil
}
