package fs

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// TrashEntry identifies a file after moving it to Trash. Linux uses the
// freedesktop layout, macOS uses Finder Trash with private restore metadata,
// and Windows currently uses OFiles-managed storage.
type TrashEntry struct {
	OriginalPath string
	TrashedPath  string
	InfoPath     string
}

// Trash moves a path into OFiles Trash.
func Trash(path string) error {
	_, err := TrashWithResult(path)
	return err
}

// TrashWithResult moves a path to Trash and returns the exact entry, including
// the per-volume Trash location selected on platforms that support it.
func TrashWithResult(path string) (TrashEntry, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return TrashEntry{}, err
	}
	path = filepath.Clean(absPath)
	if entry, handled, err := moveToSystemTrash(path); handled {
		if err != nil {
			return TrashEntry{}, err
		}
		InvalidateDirCache(filepath.Dir(path))
		return entry, nil
	}
	trashDir, trashInfo, err := ensureUserTrashDirectories()
	if err != nil {
		return TrashEntry{}, err
	}

	trashedPath, moved, err := moveToTrashDirectories(path, trashDir, trashInfo)
	if err != nil {
		return TrashEntry{}, err
	}
	if moved {
		InvalidateDirCache(filepath.Dir(path))
		return TrashEntry{OriginalPath: path, TrashedPath: trashedPath, InfoPath: filepath.Join(trashInfo, filepath.Base(trashedPath)+".trashinfo")}, nil
	}
	volumeFiles, volumeInfo, err := volumeTrashDirectories(path)
	if err != nil {
		return TrashEntry{}, fmt.Errorf("cannot trash across filesystems and cannot create volume trash: %w", err)
	}
	trashedPath, moved, err = moveToTrashDirectories(path, volumeFiles, volumeInfo)
	if err != nil {
		return TrashEntry{}, err
	}
	if !moved {
		return TrashEntry{}, fmt.Errorf("cannot move %q to its volume trash", path)
	}
	InvalidateDirCache(filepath.Dir(path))
	return TrashEntry{OriginalPath: path, TrashedPath: trashedPath, InfoPath: filepath.Join(volumeInfo, filepath.Base(trashedPath)+".trashinfo")}, nil
}

// EnsureUserTrash returns the active Trash directory, creating the OFiles
// managed directory when the platform provider needs one.
func EnsureUserTrash() (string, error) {
	if path, handled, err := systemTrashDirectory(); handled {
		return path, err
	}
	files, _, err := ensureUserTrashDirectories()
	return files, err
}

// EnsureTrashForPath returns the Trash associated with path when the platform
// exposes per-volume Trash directories. Other platforms use the user's active
// Trash, as returned by EnsureUserTrash.
func EnsureTrashForPath(path string) (string, error) {
	if path != "" {
		absPath, err := filepath.Abs(path)
		if err != nil {
			return "", err
		}
		if trashDir, handled, err := platformTrashDirectoryForPath(filepath.Clean(absPath)); handled {
			return trashDir, err
		}
	}
	return EnsureUserTrash()
}

func ensureUserTrashDirectories() (string, string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}

	trashBase := trashBaseDirectory(runtime.GOOS, home, os.Getenv("XDG_DATA_HOME"), os.Getenv("LOCALAPPDATA"))
	trashDir := filepath.Join(trashBase, "files")
	trashInfo := filepath.Join(trashBase, "info")
	if err := os.MkdirAll(filepath.Dir(trashBase), 0o700); err != nil {
		return "", "", err
	}
	if err := ensureUserTrashDirectory(trashBase); err != nil {
		return "", "", err
	}
	for _, dir := range []string{trashDir, trashInfo} {
		if err := ensureUserTrashDirectory(dir); err != nil {
			return "", "", err
		}
	}
	return trashDir, trashInfo, nil
}

func trashBaseDirectory(goos, home, xdgDataHome, localAppData string) string {
	if filepath.IsAbs(xdgDataHome) {
		return filepath.Join(xdgDataHome, "Trash")
	}
	switch goos {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "OFiles", "Trash")
	case "windows":
		if !filepath.IsAbs(localAppData) {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		return filepath.Join(localAppData, "OFiles", "Trash")
	default:
		return filepath.Join(home, ".local", "share", "Trash")
	}
}

// RestoreTrashEntry restores an item moved by Trash to its original path.
// The caller supplies the path inside a trash "files" directory.
func RestoreTrashEntry(path string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	path = filepath.Clean(absPath)
	if handled, err := restoreSystemTrashEntry(path); handled {
		return err
	}
	filesDir := filepath.Dir(path)
	if filepath.Base(filesDir) != "files" || filepath.Base(filepath.Dir(filesDir)) == string(filepath.Separator) {
		return fmt.Errorf("%q is not an item inside a trash files directory", path)
	}
	infoPath := filepath.Join(filepath.Dir(filesDir), "info", filepath.Base(path)+".trashinfo")
	info, err := os.Lstat(infoPath)
	if err != nil {
		return fmt.Errorf("read trash metadata for %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("trash metadata %q is not a regular file", infoPath)
	}
	data, err := os.ReadFile(infoPath)
	if err != nil {
		return fmt.Errorf("read trash metadata for %q: %w", path, err)
	}
	if len(data) > 64*1024 {
		return fmt.Errorf("trash metadata %q is too large", infoPath)
	}
	original, err := trashOriginalPath(string(data))
	if err != nil {
		return fmt.Errorf("invalid trash metadata %q: %w", infoPath, err)
	}
	if original == string(filepath.Separator) || original == path {
		return fmt.Errorf("refusing to restore trash item to %q", original)
	}
	if _, err := os.Lstat(path); err != nil {
		return fmt.Errorf("inspect trashed item %q: %w", path, err)
	}
	if err := renameFileNoReplace(path, original); err != nil {
		return fmt.Errorf("restore %q to %q: %w", path, original, err)
	}
	if err := os.Remove(infoPath); err != nil {
		return fmt.Errorf("restored %q but cannot remove trash metadata %q: %w", original, infoPath, err)
	}
	InvalidateDirCache(filesDir, filepath.Dir(original))
	return nil
}

func systemTrashMetadataPath(trashedPath string) (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256([]byte(filepath.Clean(trashedPath)))
	return filepath.Join(configDir, "ofiles", "native-trash", hex.EncodeToString(hash[:])+".trashinfo"), nil
}

func writeSystemTrashMetadata(originalPath, trashedPath string) (string, error) {
	infoPath, err := systemTrashMetadataPath(trashedPath)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(infoPath), 0o700); err != nil {
		return "", fmt.Errorf("create native Trash metadata directory: %w", err)
	}
	if err := os.Chmod(filepath.Dir(infoPath), 0o700); err != nil {
		return "", fmt.Errorf("secure native Trash metadata directory: %w", err)
	}
	data := []byte(fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", (&url.URL{Path: originalPath}).EscapedPath(), time.Now().Format("2006-01-02T15:04:05")))
	temp, err := os.CreateTemp(filepath.Dir(infoPath), ".trashinfo-*.tmp")
	if err != nil {
		return "", fmt.Errorf("create native Trash metadata: %w", err)
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return "", err
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return "", err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return "", err
	}
	if err := temp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tempPath, infoPath); err != nil {
		return "", fmt.Errorf("publish native Trash metadata: %w", err)
	}
	return infoPath, nil
}

func restoreSystemTrashEntry(path string) (bool, error) {
	infoPath, err := systemTrashMetadataPath(path)
	if err != nil {
		return false, err
	}
	info, err := os.Lstat(infoPath)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return true, fmt.Errorf("inspect native Trash metadata %q: %w", infoPath, err)
	}
	if !info.Mode().IsRegular() || info.Size() > 64*1024 {
		return true, fmt.Errorf("native Trash metadata %q is not a valid regular file", infoPath)
	}
	data, err := os.ReadFile(infoPath)
	if err != nil {
		return true, fmt.Errorf("read native Trash metadata %q: %w", infoPath, err)
	}
	original, err := trashOriginalPath(string(data))
	if err != nil {
		return true, fmt.Errorf("invalid native Trash metadata %q: %w", infoPath, err)
	}
	if original == string(filepath.Separator) || original == path {
		return true, fmt.Errorf("refusing to restore native Trash item to %q", original)
	}
	if _, err := os.Lstat(path); err != nil {
		return true, fmt.Errorf("inspect native trashed item %q: %w", path, err)
	}
	if err := renameFileNoReplace(path, original); err != nil {
		return true, fmt.Errorf("restore %q to %q: %w", path, original, err)
	}
	if err := os.Remove(infoPath); err != nil {
		return true, fmt.Errorf("restored %q but cannot remove native Trash metadata %q: %w", original, infoPath, err)
	}
	InvalidateDirCache(filepath.Dir(path), filepath.Dir(original))
	return true, nil
}

func trashOriginalPath(contents string) (string, error) {
	for _, line := range strings.Split(strings.ReplaceAll(contents, "\r\n", "\n"), "\n") {
		if !strings.HasPrefix(line, "Path=") {
			continue
		}
		decoded, err := url.PathUnescape(strings.TrimPrefix(line, "Path="))
		if err != nil {
			return "", err
		}
		if decoded == "" || !filepath.IsAbs(decoded) {
			return "", fmt.Errorf("original path must be absolute")
		}
		return filepath.Clean(decoded), nil
	}
	return "", fmt.Errorf("missing Path field")
}

func moveToTrashDirectories(path, trashDir, trashInfo string) (string, bool, error) {
	filename := filepath.Base(path)
	for attempt := 0; ; attempt++ {
		trashName := filename
		if attempt > 0 {
			trashName = fmt.Sprintf("%s_%d_%d", filename, time.Now().UnixNano(), attempt)
		}
		filePath := filepath.Join(trashDir, trashName)
		infoPath := filepath.Join(trashInfo, trashName+".trashinfo")
		if _, err := os.Lstat(filePath); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", false, err
		}
		infoFile, err := os.OpenFile(infoPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if errors.Is(err, os.ErrExist) {
			continue
		} else if err != nil {
			return "", false, err
		}
		info := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", (&url.URL{Path: path}).EscapedPath(), time.Now().Format("2006-01-02T15:04:05"))
		if _, err := infoFile.WriteString(info); err == nil {
			err = infoFile.Sync()
		}
		if closeErr := infoFile.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return "", false, errors.Join(err, removeTrashInfo(infoPath))
		}

		dst := filepath.Join(trashDir, trashName)
		if err := renameFileNoReplace(path, dst); err != nil {
			cleanupErr := removeTrashInfo(infoPath)
			if cleanupErr != nil {
				return "", false, errors.Join(err, cleanupErr)
			}
			if errors.Is(err, os.ErrExist) {
				continue
			}
			if isCrossDeviceRenameError(err) {
				return "", false, nil
			}
			return "", false, err
		}
		return dst, true, nil
	}
}

func removeTrashInfo(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("cannot remove incomplete trash metadata %q: %w", path, err)
	}
	return nil
}
