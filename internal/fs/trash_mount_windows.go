//go:build windows

package fs

import (
	"errors"
	"fmt"
	iofs "io/fs"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var volumePathForFunc = volumePathFor
var isVolumeMountPointFunc = isVolumeMountPoint
var walkVolumeTree = filepath.WalkDir

func volumeTrashDirectories(path string) (string, string, error) {
	root, err := volumePathForFunc(path)
	if err != nil {
		return "", "", err
	}
	if strings.EqualFold(filepath.Clean(path), filepath.Clean(root)) {
		return "", "", fmt.Errorf("refusing to trash a mounted filesystem root")
	}
	return volumeTrashDirectoriesAtRoot(root)
}

func volumeTrashDirectoriesAtRoot(root string) (string, string, error) {
	tokenUser, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", "", err
	}
	base := filepath.Join(root, ".OFiles-Trash-"+tokenUser.User.Sid.String())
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

func platformTrashDirectoryForPath(path string) (string, bool, error) {
	if path == "" {
		return "", false, nil
	}
	userFiles, _, err := ensureUserTrashDirectories()
	if err != nil {
		return "", true, err
	}
	userVolume, err := volumePathForFunc(userFiles)
	if err != nil {
		return "", true, err
	}
	currentPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", true, fmt.Errorf("resolve current path for Trash: %w", err)
	}
	currentVolume, err := volumePathForFunc(currentPath)
	if err != nil {
		return "", true, err
	}
	if strings.EqualFold(filepath.Clean(userVolume), filepath.Clean(currentVolume)) {
		return "", false, nil
	}
	files, _, err := volumeTrashDirectoriesAtRoot(currentVolume)
	return files, true, err
}

func isMountedFilesystemRoot(path string) (bool, error) {
	root, err := volumePathForFunc(path)
	if err != nil {
		return false, err
	}
	return strings.EqualFold(filepath.Clean(path), filepath.Clean(root)), nil
}

func containsNestedMountedFilesystem(path string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, iofs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() || info.Mode()&iofs.ModeSymlink != 0 {
		return false, nil
	}
	root, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	root = filepath.Clean(root)
	rootVolume, err := volumePathForFunc(root)
	if err != nil {
		return false, err
	}
	rootVolume = filepath.Clean(rootVolume)
	contains := false
	err = walkVolumeTree(root, func(current string, entry iofs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if current == root {
			return nil
		}
		isLink := entry.Type()&iofs.ModeSymlink != 0
		if !isLink && entry.Type()&iofs.ModeIrregular != 0 {
			isLink = isPlatformSymlink(current)
		}
		if isLink {
			mountPoint, err := isVolumeMountPointFunc(current)
			if err != nil {
				return err
			}
			if mountPoint {
				currentVolume, err := volumePathForFunc(current)
				if err != nil {
					return err
				}
				if !strings.EqualFold(filepath.Clean(currentVolume), rootVolume) {
					contains = true
					return iofs.SkipAll
				}
			}
		}
		return nil
	})
	return contains, err
}

func isVolumeMountPoint(path string) (bool, error) {
	pathUTF16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false, err
	}
	handle, err := windows.CreateFile(pathUTF16, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(handle)
	var tag struct {
		Attributes uint32
		ReparseTag uint32
	}
	if err := windows.GetFileInformationByHandleEx(handle, windows.FileAttributeTagInfo,
		(*byte)(unsafe.Pointer(&tag)), uint32(unsafe.Sizeof(tag))); err != nil {
		return false, err
	}
	return tag.ReparseTag == windows.IO_REPARSE_TAG_MOUNT_POINT, nil
}

func ensurePrivateVolumeTrashDirectory(path string) error {
	if err := os.Mkdir(path, 0o700); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&iofs.ModeSymlink != 0 {
		return fmt.Errorf("trash path %q is not a real directory", path)
	}
	tokenUser, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.GENERIC_ALL,
		AccessMode:        windows.SET_ACCESS,
		Inheritance:       windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(tokenUser.User.Sid),
		},
	}}, nil)
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, acl, nil)
}

func ensureUserTrashDirectory(path string) error {
	return ensurePrivateVolumeTrashDirectory(path)
}

func volumePathFor(path string) (string, error) {
	pathUTF16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	buffer := make([]uint16, 32768)
	if err := windows.GetVolumePathName(pathUTF16, &buffer[0], uint32(len(buffer))); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buffer), nil
}
